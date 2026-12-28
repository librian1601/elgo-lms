package main

import (
	"strings"
	"testing"
)

func TestCheckTargetSafety(t *testing.T) {
	t.Parallel()
	protected := []string{
		"postgres://postgres@127.0.0.1:5432/elgo_lms_dev?sslmode=disable",
		"postgres://postgres@127.0.0.1:5432/elgo_lms_test?sslmode=disable",
	}

	cases := []struct {
		name      string
		dbName    string
		redisDB   int
		devRedis  int
		protected []string
		wantErr   string
	}{
		{
			name:      "valid isolated e2e target",
			dbName:    "elgo_lms_e2e",
			redisDB:   14,
			devRedis:  0,
			protected: protected,
		},
		{
			name:      "refuses elgo_lms_dev",
			dbName:    "elgo_lms_dev",
			redisDB:   14,
			devRedis:  0,
			protected: protected,
			wantErr:   "_e2e",
		},
		{
			name:      "refuses elgo_lms_test",
			dbName:    "elgo_lms_test",
			redisDB:   14,
			devRedis:  0,
			protected: protected,
			wantErr:   "_e2e",
		},
		{
			name:      "refuses database matching protected url even with _e2e suffix",
			dbName:    "custom_e2e",
			redisDB:   14,
			devRedis:  0,
			protected: []string{"postgres://postgres@127.0.0.1:5432/custom_e2e?sslmode=disable"},
			wantErr:   "matches DATABASE_URL",
		},
		{
			name:      "refuses redis db 0",
			dbName:    "elgo_lms_e2e",
			redisDB:   0,
			devRedis:  0,
			protected: protected,
			wantErr:   "between 1 and 15",
		},
		{
			name:      "refuses redis db colliding with dev",
			dbName:    "elgo_lms_e2e",
			redisDB:   5,
			devRedis:  5,
			protected: protected,
			wantErr:   "development REDIS_DB",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := checkTarget(tc.dbName, tc.redisDB, tc.protected, tc.devRedis)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("checkTarget() unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("checkTarget() error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestBuildTargetURLPrefersExplicitOrRewritesTestURL(t *testing.T) {
	t.Parallel()
	got, name, err := buildTargetURL(
		"",
		"postgres://postgres:secret@127.0.0.1:5432/elgo_lms_test?sslmode=disable",
		"postgres://postgres@127.0.0.1:5432/elgo_lms_dev?sslmode=disable",
		"elgo_lms_e2e",
	)
	if err != nil {
		t.Fatalf("buildTargetURL: %v", err)
	}
	if name != "elgo_lms_e2e" {
		t.Errorf("name = %q, want elgo_lms_e2e", name)
	}
	want := "postgres://postgres:secret@127.0.0.1:5432/elgo_lms_e2e?sslmode=disable"
	if got != want {
		t.Errorf("url = %q, want %q", got, want)
	}
}
