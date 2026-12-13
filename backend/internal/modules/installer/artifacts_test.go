package installer

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"
	"go.yaml.in/yaml/v3"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

func strPtr(v string) *string                                                 { return &v }
func intPtr(v int) *int                                                       { return &v }
func boolPtr(v bool) *bool                                                    { return &v }
func profilePtr(v installapi.DeploymentProfile) *installapi.DeploymentProfile { return &v }

func baseS3Payload(profile installapi.DeploymentProfile) installapi.InstallCompletePayload {
	proxies := []string{"10.0.0.0/8", "172.16.0.1"}
	return installapi.InstallCompletePayload{
		Locale:            installapi.Id,
		DeploymentProfile: profilePtr(profile),
		TrustedProxies:    &proxies,
		DrainDelaySeconds: intPtr(5),
		Database: installapi.InstallDatabaseSettings{
			Host:     strPtr("db.internal"),
			Port:     intPtr(5432),
			Database: strPtr("elgo_lms"),
			User:     strPtr("elgo"),
			Password: strPtr("p@ss:word#1\"'\\\nline2"),
		},
		Redis: installapi.InstallRedisSettings{
			Addr:     strPtr("redis.internal:6379"),
			Password: strPtr("r#dis:pass\"'\nline2"),
			Db:       intPtr(2),
		},
		Storage: installapi.InstallStorageSettings{
			Driver: installapi.S3,
			S3: &installapi.InstallS3Settings{
				Endpoint:        strPtr("https://s3.internal.edu"),
				Region:          strPtr("us-east-1"),
				Bucket:          "elgo-uploads",
				AccessKeyId:     strPtr("AKIA:SPECIAL#KEY"),
				SecretAccessKey: strPtr("sec:ret#\"'\nline2"),
				Prefix:          strPtr("prod"),
				ForcePathStyle:  boolPtr(true),
			},
		},
		Institution: installapi.InstallInstitution{
			Name:     "SMA Nusantara",
			PresetId: installapi.PaperInk,
			AppUrl:   strPtr("https://lms.example.edu"),
		},
		Admin: installapi.InstallAdmin{
			FullName: "Admin Utama",
			Email:    openapi_types.Email("admin@example.edu"),
			Password: strPtr("Str0ngAdminPass!"),
		},
	}
}

func TestDeploymentProfileValidation(t *testing.T) {
	t.Parallel()

	svc := newTestService(t, nil)

	t.Run("standalone allows local storage and empty trusted_proxies", func(t *testing.T) {
		t.Parallel()
		p := baseS3Payload(installapi.DeploymentProfileStandalone)
		p.TrustedProxies = nil
		p.DrainDelaySeconds = nil
		p.Storage = installapi.InstallStorageSettings{Driver: installapi.Local}

		plan, err := svc.plan(p, nil)
		if err != nil {
			t.Fatalf("plan(standalone) unexpected error: %v", err)
		}
		if plan.deploymentProfile != config.ProfileStandalone || plan.drainDelaySeconds != 0 || len(plan.trustedProxies) != 0 {
			t.Errorf("plan = %+v", plan)
		}
	})

	for _, profile := range []installapi.DeploymentProfile{installapi.DeploymentProfileLoadBalancer, installapi.DeploymentProfileKubernetes} {
		t.Run(string(profile)+" rejects local storage and missing trusted_proxies", func(t *testing.T) {
			t.Parallel()
			p := baseS3Payload(profile)
			p.Storage = installapi.InstallStorageSettings{Driver: installapi.Local}
			p.TrustedProxies = nil

			_, err := svc.plan(p, nil)
			var valErr *apperr.ValidationError
			if !errors.As(err, &valErr) {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			if !strings.Contains(valErr.Fields["storage.driver"], codeS3RequiredForCluster) {
				t.Errorf("storage.driver error = %q, want %s", valErr.Fields["storage.driver"], codeS3RequiredForCluster)
			}
			if valErr.Fields["trusted_proxies"] == "" {
				t.Errorf("expected trusted_proxies error, got fields = %v", valErr.Fields)
			}
		})

		t.Run(string(profile)+" TestConnections rejects local storage with s3_required_for_cluster", func(t *testing.T) {
			t.Parallel()
			report := svc.TestConnections(t.Context(), installapi.InstallConnectionsRequest{
				DeploymentProfile: profilePtr(profile),
				Database:          installapi.InstallDatabaseSettings{Host: strPtr("127.0.0.1"), Database: strPtr("x"), User: strPtr("x")},
				Redis:             installapi.InstallRedisSettings{Addr: strPtr("127.0.0.1:6379")},
				Storage:           installapi.InstallStorageSettings{Driver: installapi.Local},
			})
			if report.Ready || report.Storage.Status != installapi.Error || report.Storage.Code != codeS3RequiredForCluster {
				t.Errorf("TestConnections storage = %+v, want error %s", report.Storage, codeS3RequiredForCluster)
			}
		})
	}

	t.Run("rejects invalid trusted proxy CIDR, drain delay, and kubernetes namespace", func(t *testing.T) {
		t.Parallel()
		p := baseS3Payload(installapi.DeploymentProfileKubernetes)
		badProxies := []string{"not-an-ip", "999.999.999.999/32"}
		p.TrustedProxies = &badProxies
		p.DrainDelaySeconds = intPtr(120)
		p.KubernetesNamespace = strPtr("Invalid_Namespace!")

		_, err := svc.plan(p, nil)
		var valErr *apperr.ValidationError
		if !errors.As(err, &valErr) {
			t.Fatalf("expected ValidationError, got %v", err)
		}
		for _, field := range []string{"trusted_proxies", "drain_delay_seconds", "kubernetes_namespace"} {
			if valErr.Fields[field] == "" {
				t.Errorf("expected validation error for %s; got %v", field, valErr.Fields)
			}
		}
	})
}

func TestStructuredYAMLArtifactGeneratorSafeEncoding(t *testing.T) {
	t.Parallel()

	var logBuf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	svc := NewService(Dependencies{
		Server:  config.Server{AppEnv: config.EnvProduction, AppPort: 8080, FrontendOrigin: "https://lms.example.edu"},
		Modules: fakeModules{},
		Logger:  logger,
	})

	jwtSecret := "jwt:secret#with\"quotes'\nand_newline_padding_1234567890"
	signingSecret := "sign:secret#with\"quotes'\nand_newline_padding_1234567890"

	t.Run("standalone emits no deployment artifacts", func(t *testing.T) {
		t.Parallel()
		p := baseS3Payload(installapi.DeploymentProfileStandalone)
		plan, err := svc.plan(p, nil)
		if err != nil {
			t.Fatalf("plan: %v", err)
		}
		file := svc.configFile(plan, jwtSecret, signingSecret)
		artifacts, err := buildDeploymentArtifacts(plan, file, true)
		if err != nil || artifacts != nil {
			t.Fatalf("standalone artifacts = (%+v, %v), want (nil, nil)", artifacts, err)
		}
	})

	t.Run("load_balancer elgo.yaml parses cleanly under strict KnownFields with hostile secrets", func(t *testing.T) {
		t.Parallel()
		p := baseS3Payload(installapi.DeploymentProfileLoadBalancer)
		plan, err := svc.plan(p, nil)
		if err != nil {
			t.Fatalf("plan: %v", err)
		}
		file := svc.configFile(plan, jwtSecret, signingSecret)
		artifacts, err := buildDeploymentArtifacts(plan, file, true)
		if err != nil {
			t.Fatalf("buildDeploymentArtifacts: %v", err)
		}
		if artifacts == nil || artifacts.Profile != installapi.DeploymentProfileLoadBalancer || !artifacts.ConfigWritten || len(artifacts.Files) != 1 {
			t.Fatalf("load_balancer artifacts = %+v", artifacts)
		}
		art := artifacts.Files[0]
		if art.Filename != "elgo.yaml" || !art.ContainsSecrets {
			t.Fatalf("artifact metadata = %+v", art)
		}

		// Write generated elgo.yaml to disk and verify config.ReadFile (KnownFields=true) round-trips every secret & cluster field.
		tmpPath := filepath.Join(t.TempDir(), "elgo.yaml")
		if err = os.WriteFile(tmpPath, []byte(art.Content), 0o600); err != nil {
			t.Fatalf("write temp elgo.yaml: %v", err)
		}
		parsed, found, err := config.ReadFile(tmpPath)
		if err != nil || !found {
			t.Fatalf("config.ReadFile generated elgo.yaml: found=%v err=%v", found, err)
		}
		if parsed.App.DeploymentProfile != config.ProfileLoadBalancer || parsed.App.DrainDelay != "5s" ||
			string(parsed.App.TrustedProxies) != "10.0.0.0/8,172.16.0.1/32" {
			t.Errorf("parsed App = %+v", parsed.App)
		}
		if parsed.JWT.Secret != jwtSecret || parsed.Storage.SigningSecret != signingSecret ||
			parsed.Storage.S3.SecretAccessKey != *p.Storage.S3.SecretAccessKey ||
			parsed.Redis.Password != *p.Redis.Password {
			t.Errorf("secrets did not survive YAML round-trip cleanly")
		}
	})

	t.Run("kubernetes ConfigMap and Secret parse cleanly and match deployment.yaml env keys", func(t *testing.T) {
		t.Parallel()
		p := baseS3Payload(installapi.DeploymentProfileKubernetes)
		p.KubernetesNamespace = strPtr("campus-lms")
		plan, err := svc.plan(p, nil)
		if err != nil {
			t.Fatalf("plan: %v", err)
		}
		file := svc.configFile(plan, jwtSecret, signingSecret)
		artifacts, err := buildDeploymentArtifacts(plan, file, false)
		if err != nil {
			t.Fatalf("buildDeploymentArtifacts: %v", err)
		}
		if artifacts == nil || artifacts.Profile != installapi.DeploymentProfileKubernetes || artifacts.ConfigWritten || len(artifacts.Files) != 2 {
			t.Fatalf("kubernetes artifacts = %+v", artifacts)
		}
		if artifacts.Files[0].Filename != "configmap.yaml" || artifacts.Files[0].ContainsSecrets ||
			artifacts.Files[1].Filename != "secret.yaml" || !artifacts.Files[1].ContainsSecrets {
			t.Fatalf("artifact metadata mismatch: %+v", artifacts.Files)
		}

		// Parse ConfigMap YAML strictly.
		var cm k8sConfigMap
		if err = yaml.Unmarshal([]byte(artifacts.Files[0].Content), &cm); err != nil {
			t.Fatalf("parse configmap.yaml: %v", err)
		}
		if cm.Kind != "ConfigMap" || cm.Metadata.Name != "elgo-lms-config" || cm.Metadata.Namespace != "campus-lms" {
			t.Errorf("configmap metadata = %+v", cm.Metadata)
		}
		if cm.Data["AUTO_MIGRATE"] != "false" || cm.Data["STORAGE_DRIVER"] != storage.DriverS3 ||
			cm.Data["DRAIN_DELAY"] != "5s" || cm.Data["TRUSTED_PROXIES"] != "10.0.0.0/8,172.16.0.1/32" {
			t.Errorf("configmap data = %+v", cm.Data)
		}
		// Ensure NO secrets ever appear inside configmap.yaml.
		for _, leaked := range []string{jwtSecret, signingSecret, *p.Storage.S3.SecretAccessKey, *p.Redis.Password} {
			if strings.Contains(artifacts.Files[0].Content, leaked) {
				t.Errorf("configmap.yaml leaked secret %q", leaked)
			}
		}

		// Parse Secret YAML strictly and verify every secret round-trips through config.ParseRedisURL too.
		var sec k8sSecret
		if err = yaml.Unmarshal([]byte(artifacts.Files[1].Content), &sec); err != nil {
			t.Fatalf("parse secret.yaml: %v", err)
		}
		if sec.Kind != "Secret" || sec.Metadata.Name != "elgo-lms-secrets" || sec.Metadata.Namespace != "campus-lms" {
			t.Errorf("secret metadata = %+v", sec.Metadata)
		}
		if sec.StringData["JWT_SECRET"] != jwtSecret ||
			sec.StringData["STORAGE_SIGNING_SECRET"] != signingSecret ||
			sec.StringData["S3_ACCESS_KEY_ID"] != *p.Storage.S3.AccessKeyId ||
			sec.StringData["S3_SECRET_ACCESS_KEY"] != *p.Storage.S3.SecretAccessKey {
			t.Errorf("secret stringData mismatch")
		}
		parsedRedis, err := config.ParseRedisURL(sec.StringData["REDIS_URL"])
		if err != nil {
			t.Fatalf("ParseRedisURL(%q): %v", sec.StringData["REDIS_URL"], err)
		}
		if parsedRedis.Addr != "redis.internal:6379" || parsedRedis.DB != 2 || parsedRedis.Password != *p.Redis.Password {
			t.Errorf("parsed Redis URL = %+v", parsedRedis)
		}
	})

	// Zero secret leakage into slog output.
	if logText := logBuf.String(); strings.Contains(logText, jwtSecret) || strings.Contains(logText, signingSecret) {
		t.Errorf("installer logger leaked generated secret: %s", logText)
	}
}

func TestInstallerNoStoreHeaders(t *testing.T) {
	t.Parallel()
	token, err := NewToken("ELGO-TEST-0000-0001")
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	router := NewRouter(RouterOptions{
		Service:        newTestService(t, nil),
		Token:          token,
		Limiter:        NewFailureLimiter(MaxTokenFailures, FailureWindow),
		FrontendOrigin: "http://localhost:5173",
		Logger:         slog.New(slog.DiscardHandler),
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, statusPath, nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("status headers = code:%d Cache-Control:%q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}
