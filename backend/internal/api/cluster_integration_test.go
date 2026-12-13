package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/system"
)

func TestIntegrationClusterStatusRBACAndProbes(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	// Probes are public and return 200 OK.
	healthz := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: system.HealthzPath})
	if !strings.Contains(string(healthz.body), `"status":"alive"`) {
		t.Errorf("/healthz = %s", healthz.body)
	}
	readyz := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: system.ReadyzPath})
	if !strings.Contains(string(readyz.body), `"status":"ready"`) {
		t.Errorf("/readyz = %s", readyz.body)
	}

	// Non-admins (student, teacher) are denied 403 on GET /api/v1/admin/cluster.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: "/api/v1/admin/cluster", token: c.student.token,
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: "/api/v1/admin/cluster", token: c.teacher.token,
	})

	// System admin receives live cluster topology & HA readiness checklist.
	cluster := decode[generated.ClusterStatusResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/admin/cluster", token: c.admin.token,
	}))
	if cluster.ServingNodeId == "" || len(cluster.Nodes) != 1 || cluster.Nodes[0].NodeId != cluster.ServingNodeId {
		t.Errorf("cluster nodes = %+v (serving=%q)", cluster.Nodes, cluster.ServingNodeId)
	}
	if len(cluster.HaChecks) != 5 {
		t.Errorf("ha_checks count = %d, want 5: %+v", len(cluster.HaChecks), cluster.HaChecks)
	}
	// Verify storage_driver warns on local disk and config_source passes on env-only.
	checks := map[generated.ClusterHACheckKey]generated.ClusterCheckStatus{}
	for _, chk := range cluster.HaChecks {
		checks[chk.Key] = chk.Status
	}
	if checks[generated.StorageDriver] != generated.Warn {
		t.Errorf("storage_driver = %s, want warn for local disk", checks[generated.StorageDriver])
	}
	if checks[generated.ConfigSource] != generated.Pass {
		t.Errorf("config_source = %s, want pass for env-only", checks[generated.ConfigSource])
	}
	if checks[generated.RedisPubsub] != generated.Pass {
		t.Errorf("redis_pubsub = %s, want pass", checks[generated.RedisPubsub])
	}
}
