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

func (m *memoryStore) MarkCompleted(_ context.Context, id uuid.UUID, result json.RawMessage) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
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

func (m *memoryStore) MarkRetry(_ context.Context, id uuid.UUID, errMsg string) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
		return Job{}, apperr.ErrNotFound
	}
	now := time.Now().UTC()
	job.Status = StatusQueued
	job.ErrorMessage = &errMsg
	job.UpdatedAt = now
	m.jobs[id] = job
	return job, nil
}

func (m *memoryStore) MarkFailed(_ context.Context, id uuid.UUID, errMsg string) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok {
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

func waitJobStatus(t *testing.T, store Store, jobID uuid.UUID, want string, timeout time.Duration) Job {
	t.Helper()
	deadline := time.Now().Add(timeout)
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
	doneFlaky := waitJobStatus(t, store, flakyJob.ID, StatusCompleted, 5*time.Second)
	if doneFlaky.Attempts != 3 {
		t.Fatalf("flaky attempts = %d, want 3", doneFlaky.Attempts)
	}

	deadJob, err := eng.Enqueue(t.Context(), EnqueueOptions{JobType: "always.fail", MaxAttempts: 2})
	if err != nil {
		t.Fatalf("Enqueue dead: %v", err)
	}
	doneDead := waitJobStatus(t, store, deadJob.ID, StatusFailed, 5*time.Second)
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

	done := waitJobStatus(t, store, job.ID, StatusCompleted, 5*time.Second)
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
