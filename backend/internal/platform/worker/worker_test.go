package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

type memoryStore struct {
	mu   sync.Mutex
	jobs map[uuid.UUID]Job
}

func newMemoryStore() *memoryStore {
	return &memoryStore{jobs: make(map[uuid.UUID]Job)}
}

func (m *memoryStore) CreateJob(_ context.Context, job Job) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	job.CreatedAt = now
	job.UpdatedAt = now
	m.jobs[job.ID] = job
	return job, nil
}

func (m *memoryStore) GetJob(_ context.Context, id uuid.UUID) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return Job{}, apperr.ErrNotFound
	}
	return job, nil
}

func (m *memoryStore) MarkRunning(_ context.Context, id uuid.UUID) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok || (job.Status != StatusQueued && job.Status != StatusRunning) {
		return Job{}, apperr.ErrNotFound
	}
	now := time.Now().UTC()
	job.Status = StatusRunning
	job.Attempts++
	job.StartedAt = &now
	job.UpdatedAt = now
	m.jobs[id] = job
	return job, nil
}

func (m *memoryStore) MarkCompleted(_ context.Context, id uuid.UUID, attempt int32, result json.RawMessage) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok || job.Status != StatusRunning || job.Attempts != attempt {
		return Job{}, apperr.ErrNotFound
	}
	now := time.Now().UTC()
	job.Status = StatusCompleted
	job.Result = result
	job.ErrorMessage = nil
	job.FinishedAt = &now
	job.UpdatedAt = now
	m.jobs[id] = job
	return job, nil
}

func (m *memoryStore) MarkRetry(_ context.Context, id uuid.UUID, attempt int32, errMsg string) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok || job.Status != StatusRunning || job.Attempts != attempt {
		return Job{}, apperr.ErrNotFound
	}
	now := time.Now().UTC()
	job.Status = StatusQueued
	job.ErrorMessage = &errMsg
	job.UpdatedAt = now
	m.jobs[id] = job
	return job, nil
}

func (m *memoryStore) MarkFailed(_ context.Context, id uuid.UUID, attempt int32, errMsg string) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok || job.Attempts != attempt {
		return Job{}, apperr.ErrNotFound
	}
	if (attempt == 0 && job.Status != StatusQueued) || (attempt > 0 && job.Status != StatusRunning) {
		return Job{}, apperr.ErrNotFound
	}
	now := time.Now().UTC()
	job.Status = StatusFailed
	job.ErrorMessage = &errMsg
	job.FinishedAt = &now
	job.UpdatedAt = now
	m.jobs[id] = job
	return job, nil
}

func (m *memoryStore) ListJobs(_ context.Context, _, _ string, limit, offset int32) (JobList, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]Job, 0, len(m.jobs))
	var counts StatusCounts
	for _, j := range m.jobs {
		items = append(items, j)
		switch j.Status {
		case StatusQueued:
			counts.Queued++
		case StatusRunning:
			counts.Running++
		case StatusCompleted:
			counts.Completed++
		case StatusFailed:
			counts.Failed++
		}
	}
	return JobList{Items: items, Total: int64(len(items)), Limit: limit, Offset: offset, Counts: counts}, nil
}

func testRedisClient(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	dbNum := 1
	if raw := os.Getenv("TEST_REDIS_DB"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			dbNum = parsed
		}
	}
	client := redis.New(redis.Options{Addr: addr, Password: os.Getenv("REDIS_PASSWORD"), DB: dbNum})
	if err := client.HealthCheck(t.Context()); err != nil {
		if closeErr := client.Close(); closeErr != nil {
			t.Logf("close redis after healthcheck error: %v", closeErr)
		}
		t.Skipf("redis unreachable at %s: %v", addr, err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Errorf("close redis: %v", err)
		}
	})
	return client
}

func waitJobStatus(t *testing.T, store Store, jobID uuid.UUID, want string) Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		job, err := store.GetJob(t.Context(), jobID)
		if err == nil && job.Status == want {
			return job
		}
		time.Sleep(15 * time.Millisecond)
	}
	job, getErr := store.GetJob(t.Context(), jobID)
	t.Fatalf("timed out waiting for job %s to reach %q (current=%q attempts=%d err=%v getErr=%v)",
		jobID, want, job.Status, job.Attempts, job.ErrorMessage, getErr)
	return Job{}
}

func TestWorkerRetryBackoffAndDLQ(t *testing.T) {
	t.Parallel()
	client := testRedisClient(t)
	store := newMemoryStore()

	suffix := uuid.NewString()
	streamKey := "elgo:unit:jobs:" + suffix
	dlqKey := "elgo:unit:dlq:" + suffix
	t.Cleanup(func() {
		if err := client.Del(context.Background(), streamKey, dlqKey).Err(); err != nil {
			t.Errorf("cleanup test streams: %v", err)
		}
	})

	eng := New(store, client, slog.New(slog.DiscardHandler), Options{
		StreamKey:     streamKey,
		DLQStreamKey:  dlqKey,
		GroupName:     "g-" + suffix,
		Concurrency:   2,
		BaseBackoff:   15 * time.Millisecond,
		MaxBackoff:    60 * time.Millisecond,
		ReadBlock:     30 * time.Millisecond,
		ClaimIdle:     time.Second,
		ClaimInterval: 500 * time.Millisecond,
		Enabled:       true,
	})

	var retryAttempts atomic.Int32
	eng.Register("flaky.job", func(_ context.Context, _ Job) (json.RawMessage, error) {
		if retryAttempts.Add(1) < 3 {
			return nil, errors.New("temporary failure")
		}
		return json.RawMessage(`{"ok":true}`), nil
	})
	eng.Register("always.fail", func(_ context.Context, _ Job) (json.RawMessage, error) {
		return nil, errors.New("permanent failure")
	})

	if err := eng.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := eng.Stop(ctx); err != nil {
			t.Errorf("Stop: %v", err)
		}
	})

	flakyJob, err := eng.Enqueue(t.Context(), EnqueueOptions{JobType: "flaky.job", MaxAttempts: 3})
	if err != nil {
		t.Fatalf("Enqueue flaky: %v", err)
	}
	doneFlaky := waitJobStatus(t, store, flakyJob.ID, StatusCompleted)
	if doneFlaky.Attempts != 3 {
		t.Fatalf("flaky attempts = %d, want 3", doneFlaky.Attempts)
	}

	deadJob, err := eng.Enqueue(t.Context(), EnqueueOptions{JobType: "always.fail", MaxAttempts: 2})
	if err != nil {
		t.Fatalf("Enqueue dead: %v", err)
	}
	doneDead := waitJobStatus(t, store, deadJob.ID, StatusFailed)
	if doneDead.Attempts != 2 || doneDead.ErrorMessage == nil {
		t.Fatalf("dead job = %+v, want failed after 2 attempts", doneDead)
	}
	dlqLen, err := client.XLen(t.Context(), dlqKey).Result()
	if err != nil {
		t.Fatalf("XLen DLQ: %v", err)
	}
	if dlqLen != 1 {
		t.Fatalf("DLQ length = %d, want 1", dlqLen)
	}
}

func TestWorkerGracefulShutdownWaitsForInFlightJob(t *testing.T) {
	t.Parallel()
	client := testRedisClient(t)
	store := newMemoryStore()

	suffix := uuid.NewString()
	streamKey := "elgo:unit:shutdown:" + suffix
	dlqKey := "elgo:unit:shutdown:dlq:" + suffix
	t.Cleanup(func() {
		if err := client.Del(context.Background(), streamKey, dlqKey).Err(); err != nil {
			t.Errorf("cleanup test streams: %v", err)
		}
	})

	eng := New(store, client, slog.New(slog.DiscardHandler), Options{
		StreamKey:     streamKey,
		DLQStreamKey:  dlqKey,
		GroupName:     "g-" + suffix,
		Concurrency:   1,
		BaseBackoff:   10 * time.Millisecond,
		ReadBlock:     30 * time.Millisecond,
		ClaimIdle:     time.Second,
		ClaimInterval: 500 * time.Millisecond,
		Enabled:       true,
	})

	started := make(chan struct{})
	release := make(chan struct{})
	var finished atomic.Bool
	eng.Register("slow.job", func(_ context.Context, _ Job) (json.RawMessage, error) {
		close(started)
		<-release
		finished.Store(true)
		return json.RawMessage(`{"drained":true}`), nil
	})

	if err := eng.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	job, err := eng.Enqueue(t.Context(), EnqueueOptions{JobType: "slow.job", MaxAttempts: 1})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("slow job never started")
	}

	stopDone := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		stopDone <- eng.Stop(ctx)
	}()

	select {
	case err = <-stopDone:
		t.Fatalf("Stop returned prematurely while job was still in-flight: %v", err)
	case <-time.After(60 * time.Millisecond):
	}

	close(release)
	select {
	case err = <-stopDone:
		if err != nil {
			t.Fatalf("Stop returned error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Stop did not return after in-flight job completed")
	}

	if !finished.Load() {
		t.Fatal("in-flight job did not finish before Stop returned")
	}
	got, err := store.GetJob(t.Context(), job.ID)
	if err != nil || got.Status != StatusCompleted {
		t.Fatalf("final job = %+v (%v), want completed", got, err)
	}
}

func TestWorkerCrashRedeliveryViaXAutoClaim(t *testing.T) {
	t.Parallel()
	client := testRedisClient(t)
	store := newMemoryStore()

	suffix := uuid.NewString()
	streamKey := "elgo:unit:crash:" + suffix
	dlqKey := "elgo:unit:crash:dlq:" + suffix
	groupName := "g-" + suffix
	t.Cleanup(func() {
		if err := client.Del(context.Background(), streamKey, dlqKey).Err(); err != nil {
			t.Errorf("cleanup crash test streams: %v", err)
		}
	})

	// Seed a queued job and simulate a crashed consumer that read the message
	// from the consumer group without ever calling XACK.
	crashed := New(store, client, slog.New(slog.DiscardHandler), Options{
		StreamKey:    streamKey,
		DLQStreamKey: dlqKey,
		GroupName:    groupName,
		ConsumerName: "dead-pod",
		Enabled:      false,
	})
	if err := crashed.ensureGroup(t.Context()); err != nil {
		t.Fatalf("ensureGroup: %v", err)
	}
	job, err := crashed.Enqueue(t.Context(), EnqueueOptions{JobType: "reclaim.job", MaxAttempts: 3})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	// Simulate dead-pod claiming the entry and dying before XACK.
	streams, err := client.XReadGroup(t.Context(), &goredis.XReadGroupArgs{
		Group:    groupName,
		Consumer: "dead-pod",
		Streams:  []string{streamKey, ">"},
		Count:    1,
		Block:    time.Second,
	}).Result()
	if err != nil || len(streams) == 0 || len(streams[0].Messages) != 1 {
		t.Fatalf("simulate dead-pod XReadGroup = (%d, %v), want 1 message", len(streams), err)
	}

	// Start a healthy replacement worker with a short ClaimIdle; it must reclaim
	// the orphaned PEL entry via XAUTOCLAIM and complete the job.
	var reclaimed atomic.Bool
	healthy := New(store, client, slog.New(slog.DiscardHandler), Options{
		StreamKey:     streamKey,
		DLQStreamKey:  dlqKey,
		GroupName:     groupName,
		ConsumerName:  "healthy-pod",
		Concurrency:   1,
		BaseBackoff:   10 * time.Millisecond,
		ReadBlock:     30 * time.Millisecond,
		ClaimIdle:     40 * time.Millisecond,
		ClaimInterval: 30 * time.Millisecond,
		Enabled:       true,
	})
	healthy.Register("reclaim.job", func(_ context.Context, _ Job) (json.RawMessage, error) {
		reclaimed.Store(true)
		return json.RawMessage(`{"recovered":true}`), nil
	})
	if err = healthy.Start(t.Context()); err != nil {
		t.Fatalf("healthy.Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if stopErr := healthy.Stop(ctx); stopErr != nil {
			t.Errorf("healthy.Stop: %v", stopErr)
		}
	})

	done := waitJobStatus(t, store, job.ID, StatusCompleted)
	if !reclaimed.Load() || done.Status != StatusCompleted {
		t.Fatalf("reclaimed=%v job=%+v, want recovered & completed", reclaimed.Load(), done)
	}
}

func TestDistributedLockMutualExclusion(t *testing.T) {
	t.Parallel()
	client := testRedisClient(t)
	lockKey := "elgo:unit:lock:" + uuid.NewString()
	t.Cleanup(func() {
		if err := client.Del(context.Background(), lockKey).Err(); err != nil {
			t.Errorf("cleanup lock key: %v", err)
		}
	})

	lock1, ok, err := AcquireLock(t.Context(), client, lockKey, 2*time.Second)
	if err != nil || !ok {
		t.Fatalf("first AcquireLock = (%v, %v), want true", ok, err)
	}
	if _, ok2, err2 := AcquireLock(t.Context(), client, lockKey, 2*time.Second); err2 != nil || ok2 {
		t.Fatalf("second AcquireLock while held = (%v, %v), want false", ok2, err2)
	}
	if err = lock1.Release(t.Context()); err != nil {
		t.Fatalf("Release lock1: %v", err)
	}

	lock2, ok, err := AcquireLock(t.Context(), client, lockKey, 2*time.Second)
	if err != nil || !ok {
		t.Fatalf("AcquireLock after release = (%v, %v), want true", ok, err)
	}
	// Stale release of lock1 must NOT steal lock2's lock.
	if err = lock1.Release(t.Context()); err != nil {
		t.Fatalf("stale Release lock1: %v", err)
	}
	if _, ok3, err3 := AcquireLock(t.Context(), client, lockKey, 2*time.Second); err3 != nil || ok3 {
		t.Fatalf("stale lock1 released lock2! AcquireLock = (%v, %v)", ok3, err3)
	}
	if err = lock2.Release(t.Context()); err != nil {
		t.Fatalf("Release lock2: %v", err)
	}
}

type fakeObjectStore struct {
	mu      sync.Mutex
	objects map[string]storage.ListedObject
	deleted []string
}

func (f *fakeObjectStore) Put(_ context.Context, key string, r io.Reader, size int64, _ string) (storage.ObjectInfo, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.objects == nil {
		f.objects = make(map[string]storage.ListedObject)
	}
	f.objects[key] = storage.ListedObject{Key: key, Size: int64(len(data)), ModifiedAt: time.Now().UTC()}
	return storage.ObjectInfo{Key: key, Size: size}, nil
}

func (f *fakeObjectStore) Open(_ context.Context, key string) (io.ReadCloser, storage.ObjectInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	obj, ok := f.objects[key]
	if !ok {
		return nil, storage.ObjectInfo{}, apperr.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(nil)), storage.ObjectInfo{Key: obj.Key, Size: obj.Size}, nil
}

func (f *fakeObjectStore) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.objects, key)
	f.deleted = append(f.deleted, key)
	return nil
}

func (f *fakeObjectStore) SignDownloadURL(string, string, time.Duration) (string, error) {
	return "", nil
}

func (f *fakeObjectStore) ListObjects(_ context.Context) ([]storage.ListedObject, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]storage.ListedObject, 0, len(f.objects))
	for _, obj := range f.objects {
		out = append(out, obj)
	}
	return out, nil
}

func TestOrphanCleanerRespectsReferencesGracePeriodAndReporterErrors(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	store := &fakeObjectStore{
		objects: map[string]storage.ListedObject{
			"avatars/live-old.png":      {Key: "avatars/live-old.png", Size: 100, ModifiedAt: now.Add(-48 * time.Hour)},
			"course-media/recent.png":   {Key: "course-media/recent.png", Size: 200, ModifiedAt: now.Add(-2 * time.Hour)},
			"submissions/orphan-old.pd": {Key: "submissions/orphan-old.pd", Size: 300, ModifiedAt: now.Add(-36 * time.Hour)},
		},
	}

	// Failing reporter must abort without deleting ANY object.
	failingCleaner := NewOrphanCleaner(store, store, []KeyReporter{
		KeyReporterFunc(func(context.Context) ([]string, error) { return []string{"avatars/live-old.png"}, nil }),
		KeyReporterFunc(func(context.Context) ([]string, error) { return nil, fmt.Errorf("db timeout") }),
	}, 24*time.Hour, slog.New(slog.DiscardHandler))
	failingCleaner.SetClock(func() time.Time { return now })
	if _, err := failingCleaner.Run(t.Context()); err == nil {
		t.Fatal("expected error when a reporter fails")
	}
	if len(store.deleted) != 0 {
		t.Fatalf("deleted objects despite reporter failure: %v", store.deleted)
	}

	// Healthy sweep deletes ONLY the old unreferenced object.
	cleaner := NewOrphanCleaner(store, store, []KeyReporter{
		KeyReporterFunc(func(context.Context) ([]string, error) { return []string{"avatars/live-old.png"}, nil }),
	}, 24*time.Hour, slog.New(slog.DiscardHandler))
	cleaner.SetClock(func() time.Time { return now })

	res, err := cleaner.Run(t.Context())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.ScannedCount != 3 || res.ReferencedCount != 1 || res.SkippedRecentCount != 1 || res.DeletedCount != 1 || res.FailedDeleteCount != 0 {
		t.Fatalf("unexpected cleanup result: %+v", res)
	}
	if len(store.deleted) != 1 || store.deleted[0] != "submissions/orphan-old.pd" {
		t.Fatalf("deleted keys = %v, want [submissions/orphan-old.pd]", store.deleted)
	}
	if _, ok := store.objects["avatars/live-old.png"]; !ok {
		t.Fatal("live referenced object was deleted")
	}
	if _, ok := store.objects["course-media/recent.png"]; !ok {
		t.Fatal("recent object within grace period was deleted")
	}
}

func TestWorkerLeaseRenewalPreventsDuplicateExecution(t *testing.T) {
	t.Parallel()
	client := testRedisClient(t)
	store := newMemoryStore()

	suffix := uuid.NewString()
	streamKey := "elgo:unit:lease-renew:" + suffix
	dlqKey := "elgo:unit:lease-renew:dlq:" + suffix
	groupName := "g-" + suffix
	t.Cleanup(func() {
		if err := client.Del(context.Background(), streamKey, dlqKey).Err(); err != nil {
			t.Errorf("cleanup lease-renew streams: %v", err)
		}
	})

	// Run two competing worker engines in the same consumer group with a short
	// 240ms lease and aggressive 50ms reclaim polling while executing an 800ms
	// job. Automatic heartbeat renewal must keep the lease and PEL idle timer
	// fresh so the job executes strictly once.
	const leaseTTL = 240 * time.Millisecond
	const jobDuration = 800 * time.Millisecond

	var executions atomic.Int32
	handler := func(ctx context.Context, _ Job) (json.RawMessage, error) {
		n := executions.Add(1)
		timer := time.NewTimer(jobDuration)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		case <-timer.C:
		}
		return json.RawMessage(fmt.Sprintf(`{"execution":%d}`, n)), nil
	}

	makeEngine := func(consumer string) *Engine {
		eng := New(store, client, slog.New(slog.DiscardHandler), Options{
			StreamKey:     streamKey,
			DLQStreamKey:  dlqKey,
			GroupName:     groupName,
			ConsumerName:  consumer,
			Concurrency:   2,
			BaseBackoff:   10 * time.Millisecond,
			ReadBlock:     30 * time.Millisecond,
			ClaimIdle:     leaseTTL,
			ClaimInterval: 50 * time.Millisecond,
			Enabled:       true,
		})
		eng.Register("long.job", handler)
		return eng
	}

	workerA := makeEngine("worker-a")
	workerB := makeEngine("worker-b")
	for _, eng := range []*Engine{workerA, workerB} {
		if err := eng.Start(t.Context()); err != nil {
			t.Fatalf("Start: %v", err)
		}
		t.Cleanup(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if stopErr := eng.Stop(ctx); stopErr != nil {
				t.Errorf("Stop: %v", stopErr)
			}
		})
	}

	job, err := workerA.Enqueue(t.Context(), EnqueueOptions{JobType: "long.job", MaxAttempts: 1})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	done := waitJobStatus(t, store, job.ID, StatusCompleted)
	// Wait briefly past one more reclaim tick to ensure no delayed duplicate fires.
	time.Sleep(150 * time.Millisecond)

	if got := executions.Load(); got != 1 {
		t.Fatalf("long job executed %d times, want 1 (lease renewal failed to prevent reclaim)", got)
	}
	if done.Attempts != 1 {
		t.Fatalf("job attempts = %d, want 1", done.Attempts)
	}
	if string(done.Result) != `{"execution":1}` {
		t.Fatalf("job result = %s, want {\"execution\":1}", string(done.Result))
	}

	pending, err := client.XPending(t.Context(), streamKey, groupName).Result()
	if err != nil {
		t.Fatalf("XPending: %v", err)
	}
	if pending.Count != 0 {
		t.Fatalf("pending PEL count = %d, want 0 after fenced ack", pending.Count)
	}
	exists, err := client.Exists(t.Context(), workerA.leaseKey(job.ID)).Result()
	if err != nil {
		t.Fatalf("Exists lease key: %v", err)
	}
	if exists != 0 {
		t.Fatalf("lease key still exists after completion")
	}
}

func TestWorkerCrashWithoutRenewalReclaimsAfterLeaseExpiry(t *testing.T) {
	t.Parallel()
	client := testRedisClient(t)
	store := newMemoryStore()

	suffix := uuid.NewString()
	streamKey := "elgo:unit:lease-crash:" + suffix
	dlqKey := "elgo:unit:lease-crash:dlq:" + suffix
	groupName := "g-" + suffix
	t.Cleanup(func() {
		if err := client.Del(context.Background(), streamKey, dlqKey).Err(); err != nil {
			t.Errorf("cleanup lease-crash streams: %v", err)
		}
	})

	const leaseTTL = 220 * time.Millisecond

	crashed := New(store, client, slog.New(slog.DiscardHandler), Options{
		StreamKey:    streamKey,
		DLQStreamKey: dlqKey,
		GroupName:    groupName,
		ConsumerName: "crashed-worker",
		ClaimIdle:    leaseTTL,
		Enabled:      false,
	})
	if err := crashed.ensureGroup(t.Context()); err != nil {
		t.Fatalf("ensureGroup: %v", err)
	}
	job, err := crashed.Enqueue(t.Context(), EnqueueOptions{JobType: "crash.reclaim", MaxAttempts: 2})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	// Simulate crashed-worker claiming the message, acquiring its Redis lease,
	// marking the job running (attempt 1), and then crashing before renewing or
	// acknowledging.
	streams, err := client.XReadGroup(t.Context(), &goredis.XReadGroupArgs{
		Group:    groupName,
		Consumer: "crashed-worker",
		Streams:  []string{streamKey, ">"},
		Count:    1,
		Block:    time.Second,
	}).Result()
	if err != nil || len(streams) == 0 || len(streams[0].Messages) != 1 {
		t.Fatalf("simulate crashed XReadGroup = (%d, %v), want 1 message", len(streams), err)
	}
	msgID := streams[0].Messages[0].ID
	if _, acquired, leaseErr := crashed.acquireJobLease(t.Context(), job.ID, msgID); leaseErr != nil || !acquired {
		t.Fatalf("acquireJobLease = (%v, %v), want true", acquired, leaseErr)
	}
	if _, runErr := store.MarkRunning(t.Context(), job.ID); runErr != nil {
		t.Fatalf("MarkRunning crashed attempt: %v", runErr)
	}
	crashedAt := time.Now()

	var recoveredAt time.Time
	var mu sync.Mutex
	var executions atomic.Int32

	replacement := New(store, client, slog.New(slog.DiscardHandler), Options{
		StreamKey:     streamKey,
		DLQStreamKey:  dlqKey,
		GroupName:     groupName,
		ConsumerName:  "replacement-worker",
		Concurrency:   1,
		BaseBackoff:   10 * time.Millisecond,
		ReadBlock:     30 * time.Millisecond,
		ClaimIdle:     leaseTTL,
		ClaimInterval: 40 * time.Millisecond,
		Enabled:       true,
	})
	replacement.Register("crash.reclaim", func(_ context.Context, got Job) (json.RawMessage, error) {
		mu.Lock()
		recoveredAt = time.Now()
		mu.Unlock()
		executions.Add(1)
		return json.RawMessage(fmt.Sprintf(`{"recovered_attempt":%d}`, got.Attempts)), nil
	})
	if err = replacement.Start(t.Context()); err != nil {
		t.Fatalf("replacement.Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if stopErr := replacement.Stop(ctx); stopErr != nil {
			t.Errorf("replacement.Stop: %v", stopErr)
		}
	})

	done := waitJobStatus(t, store, job.ID, StatusCompleted)
	if got := executions.Load(); got != 1 {
		t.Fatalf("replacement executions = %d, want 1", got)
	}
	if done.Attempts != 2 {
		t.Fatalf("final attempts = %d, want 2 (1 crashed + 1 recovered)", done.Attempts)
	}
	mu.Lock()
	elapsed := recoveredAt.Sub(crashedAt)
	mu.Unlock()
	if elapsed < leaseTTL-25*time.Millisecond {
		t.Fatalf("replacement ran after %v, before leaseTTL (%v) expired", elapsed, leaseTTL)
	}
	pending, err := client.XPending(t.Context(), streamKey, groupName).Result()
	if err != nil {
		t.Fatalf("XPending: %v", err)
	}
	if pending.Count != 0 {
		t.Fatalf("pending PEL count = %d, want 0", pending.Count)
	}
}

func TestWorkerLostLeaseCancelsContextAndFencesStaleWorker(t *testing.T) {
	t.Parallel()
	client := testRedisClient(t)
	store := newMemoryStore()

	suffix := uuid.NewString()
	streamKey := "elgo:unit:lease-fence:" + suffix
	dlqKey := "elgo:unit:lease-fence:dlq:" + suffix
	groupName := "g-" + suffix
	t.Cleanup(func() {
		if err := client.Del(context.Background(), streamKey, dlqKey).Err(); err != nil {
			t.Errorf("cleanup lease-fence streams: %v", err)
		}
	})

	eng := New(store, client, slog.New(slog.DiscardHandler), Options{
		StreamKey:          streamKey,
		DLQStreamKey:       dlqKey,
		GroupName:          groupName,
		ConsumerName:       "stale-worker",
		Concurrency:        1,
		BaseBackoff:        10 * time.Millisecond,
		ReadBlock:          30 * time.Millisecond,
		ClaimIdle:          300 * time.Millisecond,
		ClaimInterval:      5 * time.Second,
		LeaseRenewInterval: 50 * time.Millisecond,
		Enabled:            true,
	})

	started := make(chan uuid.UUID, 1)
	causeCh := make(chan error, 1)
	handlerDone := make(chan struct{})

	// Handler intentionally ignores ctx.Done() after observing cancellation and
	// tries to return a stale success result, proving both cancellation AND
	// post-handler fencing protect the replacement worker's ownership.
	eng.Register("fenced.job", func(ctx context.Context, job Job) (json.RawMessage, error) {
		defer close(handlerDone)
		started <- job.ID
		select {
		case <-ctx.Done():
			causeCh <- context.Cause(ctx)
		case <-time.After(3 * time.Second):
			causeCh <- errors.New("timed out waiting for lease-loss cancellation")
		}
		return json.RawMessage(`{"stale":true}`), nil
	})

	if err := eng.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if stopErr := eng.Stop(ctx); stopErr != nil {
			t.Errorf("Stop: %v", stopErr)
		}
	})

	job, err := eng.Enqueue(t.Context(), EnqueueOptions{JobType: "fenced.job", MaxAttempts: 1})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("handler never started")
	}

	// Simulate a replacement worker taking ownership of both the Redis lease
	// key and the DB attempt counter (as happens after a pause > ClaimIdle).
	const replacementToken = "replacement-worker-token"
	leaseKey := eng.leaseKey(job.ID)
	t.Cleanup(func() {
		if delErr := client.Del(context.Background(), leaseKey).Err(); delErr != nil {
			t.Errorf("cleanup lease key: %v", delErr)
		}
	})
	if err = client.Set(t.Context(), leaseKey, replacementToken, 10*time.Second).Err(); err != nil {
		t.Fatalf("overwrite lease key: %v", err)
	}
	if _, err = store.MarkRunning(t.Context(), job.ID); err != nil {
		t.Fatalf("simulate replacement MarkRunning: %v", err)
	}

	select {
	case cause := <-causeCh:
		if !errors.Is(cause, ErrLeaseLost) {
			t.Fatalf("context cause = %v, want ErrLeaseLost", cause)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("handler context was not cancelled after lease loss")
	}

	// Stop the stale engine so its goroutine fully exits before assertions.
	stopCtx, stopCancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer stopCancel()
	if err = eng.Stop(stopCtx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	<-handlerDone

	// Replacement worker's lease key must remain intact.
	gotToken, err := client.Get(t.Context(), leaseKey).Result()
	if err != nil || gotToken != replacementToken {
		t.Fatalf("lease key = (%q, %v), want %q preserved", gotToken, err, replacementToken)
	}
	// Stream message must STILL be pending (stale worker must NOT have XACKed it).
	pending, err := client.XPending(t.Context(), streamKey, groupName).Result()
	if err != nil {
		t.Fatalf("XPending: %v", err)
	}
	if pending.Count != 1 {
		t.Fatalf("pending PEL count = %d, want 1 (stale worker acked replacement's message!)", pending.Count)
	}
	// Job row in Store must still be running on attempt 2 (not overwritten by stale result).
	gotJob, err := store.GetJob(t.Context(), job.ID)
	if err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if gotJob.Status != StatusRunning || gotJob.Attempts != 2 || len(gotJob.Result) != 0 {
		t.Fatalf("job state corrupted by stale worker: %+v", gotJob)
	}
	dlqLen, err := client.XLen(t.Context(), dlqKey).Result()
	if err != nil {
		t.Fatalf("XLen DLQ: %v", err)
	}
	if dlqLen != 0 {
		t.Fatalf("DLQ length = %d, want 0", dlqLen)
	}
}

func TestJobLeaseLuaFencingScriptsRejectStaleToken(t *testing.T) {
	t.Parallel()
	client := testRedisClient(t)
	store := newMemoryStore()

	suffix := uuid.NewString()
	streamKey := "elgo:unit:lua-fence:" + suffix
	dlqKey := "elgo:unit:lua-fence:dlq:" + suffix
	groupName := "g-" + suffix
	t.Cleanup(func() {
		if err := client.Del(context.Background(), streamKey, dlqKey).Err(); err != nil {
			t.Errorf("cleanup lua-fence streams: %v", err)
		}
	})

	eng := New(store, client, slog.New(slog.DiscardHandler), Options{
		StreamKey:    streamKey,
		DLQStreamKey: dlqKey,
		GroupName:    groupName,
		ConsumerName: "worker-1",
		ClaimIdle:    2 * time.Second,
		Enabled:      false,
	})
	if err := eng.ensureGroup(t.Context()); err != nil {
		t.Fatalf("ensureGroup: %v", err)
	}
	job, err := eng.Enqueue(t.Context(), EnqueueOptions{JobType: "lua.job", MaxAttempts: 2})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	streams, err := client.XReadGroup(t.Context(), &goredis.XReadGroupArgs{
		Group:    groupName,
		Consumer: "worker-1",
		Streams:  []string{streamKey, ">"},
		Count:    1,
		Block:    time.Second,
	}).Result()
	if err != nil || len(streams) == 0 || len(streams[0].Messages) != 1 {
		t.Fatalf("XReadGroup: %v", err)
	}
	msgID := streams[0].Messages[0].ID

	lease1, ok, err := eng.acquireJobLease(t.Context(), job.ID, msgID)
	if err != nil || !ok {
		t.Fatalf("acquireJobLease = (%v, %v), want true", ok, err)
	}
	// Second concurrent acquire while lease1 is held must return false.
	if _, ok2, err2 := eng.acquireJobLease(t.Context(), job.ID, msgID); err2 != nil || ok2 {
		t.Fatalf("duplicate acquireJobLease = (%v, %v), want false", ok2, err2)
	}

	// Simulate lease takeover by worker-2.
	const owner2 = "worker-2-token"
	t.Cleanup(func() {
		if delErr := client.Del(context.Background(), lease1.key).Err(); delErr != nil {
			t.Errorf("cleanup lease key: %v", delErr)
		}
	})
	if err = client.Set(t.Context(), lease1.key, owner2, 5*time.Second).Err(); err != nil {
		t.Fatalf("set owner2 token: %v", err)
	}

	if renewed, renewErr := lease1.Renew(t.Context()); renewErr != nil || renewed {
		t.Fatalf("stale Renew = (%v, %v), want (false, nil)", renewed, renewErr)
	}
	if acked, ackErr := lease1.Ack(t.Context()); ackErr != nil || acked {
		t.Fatalf("stale Ack = (%v, %v), want (false, nil)", acked, ackErr)
	}
	if reqd, reqErr := lease1.RequeueAndAck(t.Context()); reqErr != nil || reqd {
		t.Fatalf("stale RequeueAndAck = (%v, %v), want (false, nil)", reqd, reqErr)
	}
	if failed, failErr := lease1.FailToDLQ(t.Context(), "lua.job", "boom"); failErr != nil || failed {
		t.Fatalf("stale FailToDLQ = (%v, %v), want (false, nil)", failed, failErr)
	}
	if released, relErr := lease1.Release(t.Context()); relErr != nil || released {
		t.Fatalf("stale Release = (%v, %v), want (false, nil)", released, relErr)
	}

	// Verify zero side effects on owner2's lease, PEL, stream, or DLQ.
	if tok, getErr := client.Get(t.Context(), lease1.key).Result(); getErr != nil || tok != owner2 {
		t.Fatalf("lease token = (%q, %v), want %q", tok, getErr, owner2)
	}
	if pending, pErr := client.XPending(t.Context(), streamKey, groupName).Result(); pErr != nil || pending.Count != 1 {
		t.Fatalf("pending = (%+v, %v), want count 1", pending, pErr)
	}
	if sLen, sErr := client.XLen(t.Context(), streamKey).Result(); sErr != nil || sLen != 1 {
		t.Fatalf("stream len = (%d, %v), want 1 (stale worker must not requeue)", sLen, sErr)
	}
	if dLen, dErr := client.XLen(t.Context(), dlqKey).Result(); dErr != nil || dLen != 0 {
		t.Fatalf("dlq len = (%d, %v), want 0 (stale worker must not DLQ)", dLen, dErr)
	}
}

func TestWorkerLeaseDeadlineCancelsWhenRedisUnreachable(t *testing.T) {
	t.Parallel()
	// Point a dedicated client at an unused local port so renewal hits a
	// transport error rather than a key-mismatch response.
	deadClient := redis.New(redis.Options{Addr: "127.0.0.1:1"})
	t.Cleanup(func() {
		if err := deadClient.Close(); err != nil {
			t.Errorf("close dead redis client: %v", err)
		}
	})

	eng := New(newMemoryStore(), deadClient, slog.New(slog.DiscardHandler), Options{
		StreamKey:          "elgo:unit:unreachable",
		GroupName:          "g-unreachable",
		ClaimIdle:          180 * time.Millisecond,
		LeaseRenewInterval: 50 * time.Millisecond,
	})
	lease := &jobLease{
		engine:     eng,
		key:        eng.leaseKey(uuid.New()),
		token:      "tok",
		msgID:      "1-0",
		jobID:      uuid.New(),
		ttl:        180 * time.Millisecond,
		interval:   50 * time.Millisecond,
		acquiredAt: time.Now(),
	}

	jobCtx, stop := lease.startHeartbeat(t.Context())
	defer stop()

	select {
	case <-jobCtx.Done():
		if !errors.Is(context.Cause(jobCtx), ErrLeaseLost) {
			t.Fatalf("cause = %v, want ErrLeaseLost", context.Cause(jobCtx))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("jobCtx was not cancelled after lease TTL expired while Redis was unreachable")
	}
	if !lease.Lost() {
		t.Fatal("lease.Lost() = false, want true")
	}
}

func TestWorkerLostLeaseFencesStaleFailureAndRetry(t *testing.T) {
	t.Parallel()
	client := testRedisClient(t)
	store := newMemoryStore()

	suffix := uuid.NewString()
	streamKey := "elgo:unit:lease-fence-fail:" + suffix
	dlqKey := "elgo:unit:lease-fence-fail:dlq:" + suffix
	groupName := "g-" + suffix
	t.Cleanup(func() {
		if err := client.Del(context.Background(), streamKey, dlqKey).Err(); err != nil {
			t.Errorf("cleanup lease-fence-fail streams: %v", err)
		}
	})

	eng := New(store, client, slog.New(slog.DiscardHandler), Options{
		StreamKey:          streamKey,
		DLQStreamKey:       dlqKey,
		GroupName:          groupName,
		ConsumerName:       "stale-fail-worker",
		Concurrency:        1,
		BaseBackoff:        10 * time.Millisecond,
		ReadBlock:          30 * time.Millisecond,
		ClaimIdle:          300 * time.Millisecond,
		ClaimInterval:      5 * time.Second,
		LeaseRenewInterval: 50 * time.Millisecond,
		Enabled:            true,
	})

	started := make(chan uuid.UUID, 1)
	eng.Register("fenced.fail", func(ctx context.Context, job Job) (json.RawMessage, error) {
		started <- job.ID
		<-ctx.Done()
		return nil, errors.New("stale failure after losing lease")
	})

	if err := eng.Start(t.Context()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if stopErr := eng.Stop(ctx); stopErr != nil {
			t.Errorf("Stop: %v", stopErr)
		}
	})

	job, err := eng.Enqueue(t.Context(), EnqueueOptions{JobType: "fenced.fail", MaxAttempts: 1})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("handler never started")
	}

	const replacementToken = "replacement-fail-token"
	leaseKey := eng.leaseKey(job.ID)
	t.Cleanup(func() {
		if delErr := client.Del(context.Background(), leaseKey).Err(); delErr != nil {
			t.Errorf("cleanup lease key: %v", delErr)
		}
	})
	if err = client.Set(t.Context(), leaseKey, replacementToken, 10*time.Second).Err(); err != nil {
		t.Fatalf("overwrite lease key: %v", err)
	}
	if _, err = store.MarkRunning(t.Context(), job.ID); err != nil {
		t.Fatalf("simulate replacement MarkRunning: %v", err)
	}

	stopCtx, stopCancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer stopCancel()
	if err = eng.Stop(stopCtx); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	// Replacement's lease, PEL entry, and DB running state must be untouched;
	// stale worker must NOT mark failed or publish to DLQ.
	if tok, getErr := client.Get(t.Context(), leaseKey).Result(); getErr != nil || tok != replacementToken {
		t.Fatalf("lease key = (%q, %v), want %q", tok, getErr, replacementToken)
	}
	if pending, pErr := client.XPending(t.Context(), streamKey, groupName).Result(); pErr != nil || pending.Count != 1 {
		t.Fatalf("pending = (%+v, %v), want count 1", pending, pErr)
	}
	gotJob, err := store.GetJob(t.Context(), job.ID)
	if err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if gotJob.Status != StatusRunning || gotJob.Attempts != 2 || gotJob.ErrorMessage != nil {
		t.Fatalf("job state corrupted by stale failing worker: %+v", gotJob)
	}
	if dlqLen, dErr := client.XLen(t.Context(), dlqKey).Result(); dErr != nil || dlqLen != 0 {
		t.Fatalf("dlq len = (%d, %v), want 0", dlqLen, dErr)
	}
}
