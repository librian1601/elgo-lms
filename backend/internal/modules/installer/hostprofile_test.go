package installer

import (
	"encoding/json"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
)

func TestDetectHostProfileLiveHost(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	profile := detectHostProfile(filepath.Join(tmpDir, "missing-subdir", "elgo.yaml"))

	if profile.CpuCores < 1 {
		t.Errorf("CpuCores = %d, want >= 1", profile.CpuCores)
	}
	if profile.Os != runtime.GOOS {
		t.Errorf("Os = %q, want %q", profile.Os, runtime.GOOS)
	}
	if profile.Arch != runtime.GOARCH {
		t.Errorf("Arch = %q, want %q", profile.Arch, runtime.GOARCH)
	}
	if !profile.Runtime.Valid() {
		t.Errorf("Runtime = %q is not a valid ClusterRuntime", profile.Runtime)
	}
	if (runtime.GOOS == "darwin" || runtime.GOOS == "linux") && profile.MemoryBytes <= 0 {
		t.Errorf("MemoryBytes = %d, want > 0 on %s", profile.MemoryBytes, runtime.GOOS)
	}
	if (runtime.GOOS == "darwin" || runtime.GOOS == "linux") && profile.DiskFreeBytes <= 0 {
		t.Errorf("DiskFreeBytes = %d, want > 0 on %s", profile.DiskFreeBytes, runtime.GOOS)
	}
}

func TestDetectHostRuntime(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		env   map[string]string
		files map[string]bool
		want  installapi.ClusterRuntime
	}{
		{
			name: "kubernetes env takes precedence",
			env:  map[string]string{"KUBERNETES_SERVICE_HOST": "10.96.0.1"},
			want: installapi.ClusterRuntimeKubernetes,
		},
		{
			name: "explicit ELGO_RUNTIME container",
			env:  map[string]string{"ELGO_RUNTIME": "Container"},
			want: installapi.ClusterRuntimeContainer,
		},
		{
			name:  "dockerenv marker file",
			files: map[string]bool{"/.dockerenv": true},
			want:  installapi.ClusterRuntimeContainer,
		},
		{
			name:  "podman containerenv marker file",
			files: map[string]bool{"/run/.containerenv": true},
			want:  installapi.ClusterRuntimeContainer,
		},
		{
			name: "plain host defaults to bare_metal",
			want: installapi.ClusterRuntimeBareMetal,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := detectHostRuntime(
				func(key string) string { return tc.env[key] },
				func(path string) (os.FileInfo, error) {
					if tc.files[path] {
						return nil, nil
					}
					return nil, fs.ErrNotExist
				},
			)
			if got != tc.want {
				t.Errorf("detectHostRuntime() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHostProfileParsers(t *testing.T) {
	t.Parallel()

	t.Run("parseMemInfoBytes", func(t *testing.T) {
		t.Parallel()
		sample := "MemTotal:       16384000 kB\nMemFree:         2000000 kB\n"
		if got, want := parseMemInfoBytes(sample), int64(16384000)*1024; got != want {
			t.Errorf("parseMemInfoBytes() = %d, want %d", got, want)
		}
		if got := parseMemInfoBytes("MemFree: 1000 kB\n"); got != 0 {
			t.Errorf("missing MemTotal = %d, want 0", got)
		}
		if got := parseMemInfoBytes("MemTotal: bogus kB\n"); got != 0 {
			t.Errorf("invalid MemTotal = %d, want 0", got)
		}
	})

	t.Run("parseCgroupV2CPUMax", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			raw  string
			want int
		}{
			{"200000 100000\n", 2},
			{"150000 100000\n", 2},
			{"50000 100000\n", 1},
			{"max 100000\n", 0},
			{"", 0},
		}
		for _, tc := range cases {
			if got := parseCgroupV2CPUMax(tc.raw); got != tc.want {
				t.Errorf("parseCgroupV2CPUMax(%q) = %d, want %d", tc.raw, got, tc.want)
			}
		}
	})

	t.Run("parseCgroupV1CPU", func(t *testing.T) {
		t.Parallel()
		if got := parseCgroupV1CPU("400000\n", "100000\n"); got != 4 {
			t.Errorf("parseCgroupV1CPU(400000,100000) = %d, want 4", got)
		}
		if got := parseCgroupV1CPU("-1\n", "100000\n"); got != 0 {
			t.Errorf("parseCgroupV1CPU(-1,100000) = %d, want 0", got)
		}
	})

	t.Run("parseCgroupMemoryLimit", func(t *testing.T) {
		t.Parallel()
		if got := parseCgroupMemoryLimit("max\n"); got != 0 {
			t.Errorf("max = %d, want 0", got)
		}
		if got := parseCgroupMemoryLimit("9223372036854771712\n"); got != 0 {
			t.Errorf("unlimited sentinel = %d, want 0", got)
		}
		if got := parseCgroupMemoryLimit("4294967296\n"); got != 4294967296 {
			t.Errorf("4 GiB = %d, want 4294967296", got)
		}
	})

	t.Run("resolveEffectiveLimitsAndSafeProduct", func(t *testing.T) {
		t.Parallel()
		if got := resolveEffectiveCPUs(8, 2); got != 2 {
			t.Errorf("resolveEffectiveCPUs(8,2) = %d, want 2", got)
		}
		if got := resolveEffectiveCPUs(4, 16); got != 4 {
			t.Errorf("resolveEffectiveCPUs(4,16) = %d, want 4", got)
		}
		if got := resolveEffectiveMemory(16<<30, 4<<30); got != 4<<30 {
			t.Errorf("resolveEffectiveMemory(16GiB,4GiB) = %d, want 4GiB", got)
		}
		if got := resolveEffectiveMemory(4<<30, 16<<30); got != 4<<30 {
			t.Errorf("resolveEffectiveMemory(4GiB,16GiB) = %d, want 4GiB", got)
		}
		if got := safeUint64ProductToInt64(math.MaxUint64, 4096); got != math.MaxInt64 {
			t.Errorf("overflow product = %d, want MaxInt64", got)
		}
	})
}

func TestRouterHostProfileProtectionAndHeaders(t *testing.T) {
	t.Parallel()

	const rawToken = "ELGO-HOST-TEST-0001"
	token, err := NewToken(rawToken)
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	svc := newTestService(t, nil)
	svc.hostProfile = func() installapi.InstallHostProfile {
		return installapi.InstallHostProfile{
			CpuCores:      4,
			MemoryBytes:   8 << 30,
			DiskFreeBytes: 50 << 30,
			Runtime:       installapi.ClusterRuntimeBareMetal,
			Os:            "linux",
			Arch:          "amd64",
		}
	}
	handler := NewRouter(RouterOptions{
		Service: svc,
		Token:   token,
		Limiter: NewFailureLimiter(MaxTokenFailures, FailureWindow),
		Logger:  slog.New(slog.DiscardHandler),
	})

	t.Run("missing setup token is rejected with 401", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/install/host-profile", http.NoBody)
		req.RemoteAddr = "203.0.113.10:1234"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401 (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("wrong setup token is rejected with 401", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/install/host-profile", http.NoBody)
		req.RemoteAddr = "203.0.113.11:1234"
		req.Header.Set(TokenHeader, "ELGO-WRNG-WRNG-WRNG")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401 (%s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("valid setup token returns host profile with no-store headers", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/install/host-profile", http.NoBody)
		req.RemoteAddr = "203.0.113.12:1234"
		req.Header.Set(TokenHeader, rawToken)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", cc)
		}
		var got installapi.InstallHostProfile
		if unmarshalErr := json.Unmarshal(rec.Body.Bytes(), &got); unmarshalErr != nil {
			t.Fatalf("unmarshal response: %v", unmarshalErr)
		}
		if got.CpuCores != 4 || got.MemoryBytes != 8<<30 || got.DiskFreeBytes != 50<<30 ||
			got.Runtime != installapi.ClusterRuntimeBareMetal || got.Os != "linux" || got.Arch != "amd64" {
			t.Errorf("host profile = %+v", got)
		}
	})
}
