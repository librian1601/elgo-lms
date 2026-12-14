package installer

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
)

const (
	yamlMediaType = "application/yaml"

	k8sConfigMapName = "elgo-lms-config"
	k8sSecretName    = "elgo-lms-secrets" // #nosec G101 -- Kubernetes resource name, not a credential

	k8sConfigMapHeader = "# Generated once by the elgo-lms web installer.\n" +
		"# Apply with: kubectl apply -f configmap.yaml\n"
	k8sSecretHeader = "# Generated once by the elgo-lms web installer.\n" +
		"# SENSITIVE: contains database, Redis, S3, and signing secrets.\n" +
		"# Store securely (do not commit to Git) and apply with: kubectl apply -f secret.yaml\n"
)

type k8sMetadata struct {
	Name      string            `yaml:"name"`
	Namespace string            `yaml:"namespace"`
	Labels    map[string]string `yaml:"labels"`
}

type k8sConfigMap struct {
	APIVersion string            `yaml:"apiVersion"`
	Kind       string            `yaml:"kind"`
	Metadata   k8sMetadata       `yaml:"metadata"`
	Data       map[string]string `yaml:"data"`
}

type k8sSecret struct {
	APIVersion string            `yaml:"apiVersion"`
	Kind       string            `yaml:"kind"`
	Metadata   k8sMetadata       `yaml:"metadata"`
	Type       string            `yaml:"type"`
	StringData map[string]string `yaml:"stringData"`
}

// buildDeploymentArtifacts encodes one-time deployment configuration files for
// multi-node profiles using go.yaml.in/yaml/v3 so arbitrary special characters
// in passwords or secrets can never break YAML structure or inject keys.
// Returns nil for standalone installations.
func buildDeploymentArtifacts(
	plan installPlan,
	file config.File,
	configWritten bool,
) (*installapi.InstallDeploymentArtifacts, error) {
	switch plan.deploymentProfile {
	case config.ProfileStandalone:
		return nil, nil

	case config.ProfileLoadBalancer:
		raw, err := config.EncodeFile(file)
		if err != nil {
			return nil, fmt.Errorf("installer: encode load balancer elgo.yaml: %w", err)
		}
		return &installapi.InstallDeploymentArtifacts{
			Profile:       installapi.DeploymentProfileLoadBalancer,
			ConfigWritten: configWritten,
			Files: []installapi.InstallArtifact{
				{
					Filename:        "elgo.yaml",
					MediaType:       yamlMediaType,
					ContainsSecrets: true,
					Content:         string(raw),
				},
			},
		}, nil

	case config.ProfileKubernetes:
		cmBytes, err := encodeKubernetesConfigMap(plan, file)
		if err != nil {
			return nil, fmt.Errorf("installer: encode kubernetes configmap: %w", err)
		}
		secBytes, err := encodeKubernetesSecret(plan, file)
		if err != nil {
			return nil, fmt.Errorf("installer: encode kubernetes secret: %w", err)
		}
		return &installapi.InstallDeploymentArtifacts{
			Profile:       installapi.DeploymentProfileKubernetes,
			ConfigWritten: configWritten,
			Files: []installapi.InstallArtifact{
				{
					Filename:        "configmap.yaml",
					MediaType:       yamlMediaType,
					ContainsSecrets: false,
					Content:         string(cmBytes),
				},
				{
					Filename:        "secret.yaml",
					MediaType:       yamlMediaType,
					ContainsSecrets: true,
					Content:         string(secBytes),
				},
			},
		}, nil

	default:
		return nil, nil
	}
}

func encodeKubernetesConfigMap(plan installPlan, file config.File) ([]byte, error) {
	data := map[string]string{
		"APP_ENV":                 file.App.Env,
		"APP_PORT":                strconv.Itoa(file.App.Port),
		"FRONTEND_ORIGIN":         file.App.FrontendOrigin,
		"DEPLOYMENT_PROFILE":      config.ProfileKubernetes,
		"TRUSTED_PROXIES":         strings.Join(plan.trustedProxies, ","),
		"DRAIN_DELAY":             fmt.Sprintf("%ds", plan.drainDelaySeconds),
		"AUTO_MIGRATE":            "false",
		"STORAGE_DRIVER":          file.Storage.Driver,
		"S3_REGION":               plan.storage.s3.Region,
		"S3_BUCKET":               plan.storage.s3.Bucket,
		"S3_FORCE_PATH_STYLE":     strconv.FormatBool(plan.storage.s3.ForcePathStyle),
		"WORKER_ENABLED":          "true",
		"WORKER_CONCURRENCY":      "4",
		"ORPHAN_CLEANUP_GRACE":    "24h",
		"ORPHAN_CLEANUP_INTERVAL": "1h",
		"METRICS_ENABLED":         "true",
	}
	if file.App.URL != "" {
		data["APP_URL"] = file.App.URL
	}
	if plan.storage.s3.Endpoint != "" {
		data["S3_ENDPOINT"] = plan.storage.s3.Endpoint
	}
	if plan.storage.s3.Prefix != "" {
		data["S3_PREFIX"] = plan.storage.s3.Prefix
	}

	doc := k8sConfigMap{
		APIVersion: "v1",
		Kind:       "ConfigMap",
		Metadata: k8sMetadata{
			Name:      k8sConfigMapName,
			Namespace: plan.kubernetesNamespace,
			Labels:    map[string]string{"app.kubernetes.io/name": "elgo-lms"},
		},
		Data: data,
	}
	body, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(k8sConfigMapHeader), body...), nil
}

func encodeKubernetesSecret(plan installPlan, file config.File) ([]byte, error) {
	stringData := map[string]string{
		"DATABASE_URL":           plan.database.url,
		"REDIS_URL":              formatRedisURL(plan.redis.Redis),
		"JWT_SECRET":             file.JWT.Secret,
		"STORAGE_SIGNING_SECRET": file.Storage.SigningSecret,
		"S3_ACCESS_KEY_ID":       plan.storage.s3.AccessKeyID,
		"S3_SECRET_ACCESS_KEY":   plan.storage.s3.SecretAccessKey,
	}

	doc := k8sSecret{
		APIVersion: "v1",
		Kind:       "Secret",
		Metadata: k8sMetadata{
			Name:      k8sSecretName,
			Namespace: plan.kubernetesNamespace,
			Labels:    map[string]string{"app.kubernetes.io/name": "elgo-lms"},
		},
		Type:       "Opaque",
		StringData: stringData,
	}
	body, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(k8sSecretHeader), body...), nil
}

// formatRedisURL encodes config.Redis into a redis:// URL that round-trips
// cleanly through config.ParseRedisURL even when the password contains special
// characters (:, #, ", ', @, newlines).
func formatRedisURL(r config.Redis) string {
	u := url.URL{
		Scheme: "redis",
		Host:   r.Addr,
		Path:   "/" + strconv.Itoa(r.DB),
	}
	if r.Password != "" {
		u.User = url.UserPassword("", r.Password)
	}
	return u.String()
}
