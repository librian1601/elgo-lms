package installer

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	defaultPostgresPort = 5432
	defaultSSLMode      = installapi.Prefer
	defaultLocalDir     = "./data/uploads"

	maxHostLen          = 253
	maxRedisAddrLen     = 260
	maxIdentifierLen    = 63
	maxBucketLen        = 63
	maxRegionLen        = 64
	maxAccessKeyLen     = 256
	maxSecretLen        = 1024
	maxLocalDirLen      = 1024
	maxRedisDB          = 255
	minAdminPasswordLen = 10
	maxAdminPasswordLen = 128
	maxTrustedProxies   = 64
	maxDrainDelaySec    = 60
	defaultClusterDrain = 5
	defaultK8sNamespace = "elgo-lms"

	codeEnvMissing           = "env_missing"
	codeInvalidSettings      = "invalid_settings"
	codeS3RequiredForCluster = "s3_required_for_cluster"
)

// hostPattern accepts host names and IPv4 or IPv6 addresses, nothing that could
// change the meaning of the connection URL.
var (
	hostPattern      = regexp.MustCompile(`^[A-Za-z0-9._:-]+$`)
	bucketPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	regionPattern    = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
	dns1123LabelExpr = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
)

// invalidSettings are the problems of the settings of one component.
type invalidSettings struct {
	code   string
	fields map[string]string
}

func invalid(code, field, reason string) *invalidSettings {
	return &invalidSettings{code: code, fields: map[string]string{field: reason}}
}

func (v *invalidSettings) check() installapi.InstallCheck {
	keys := make([]string, 0, len(v.fields))
	for key := range v.fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	parts := make([]string, len(keys))
	for i, key := range keys {
		parts[i] = key + " " + v.fields[key]
	}
	return installapi.InstallCheck{Status: installapi.Error, Code: v.code, Message: strings.Join(parts, "; ")}
}

type databaseTarget struct {
	url     string
	fromEnv bool
}

type redisTarget struct {
	config.Redis
	fromEnv bool
}

type storageTarget struct {
	driver   string
	localDir string
	s3       storage.S3Options
}

// installPlan is a validated installation request.
type installPlan struct {
	locale              string
	deploymentProfile   string
	trustedProxies      []string
	drainDelaySeconds   int
	kubernetesNamespace string
	database            databaseTarget
	redis               redisTarget
	storage             storageTarget
	institutionName     string
	presetID            string
	appURL              string
	appOrigin           string
	admin               AdminSeed
	logo                []byte
}

func isClusterProfile(profile string) bool {
	return profile == config.ProfileLoadBalancer || profile == config.ProfileKubernetes
}

func resolveDeploymentProfile(in *installapi.DeploymentProfile) (string, *invalidSettings) {
	if in == nil || strings.TrimSpace(string(*in)) == "" {
		return config.ProfileStandalone, nil
	}
	profile := strings.TrimSpace(string(*in))
	switch profile {
	case config.ProfileStandalone, config.ProfileLoadBalancer, config.ProfileKubernetes:
		return profile, nil
	default:
		return "", invalid(codeInvalidSettings, "deployment_profile", "must be standalone, load_balancer or kubernetes")
	}
}

func resolveTrustedProxies(in *[]string, required bool) ([]string, *invalidSettings) {
	var rawEntries []string
	if in != nil {
		for _, item := range *in {
			trimmed := strings.TrimSpace(item)
			if trimmed != "" {
				rawEntries = append(rawEntries, trimmed)
			}
		}
	}
	if len(rawEntries) == 0 {
		if required {
			return nil, invalid(codeInvalidSettings, "trusted_proxies", "at least one trusted proxy IP or CIDR is required for cluster deployments")
		}
		return nil, nil
	}
	if len(rawEntries) > maxTrustedProxies {
		return nil, invalid(codeInvalidSettings, "trusted_proxies", "must contain at most 64 IP/CIDR entries")
	}
	prefixes, err := config.ParseTrustedProxies(strings.Join(rawEntries, ","))
	if err != nil {
		return nil, invalid(codeInvalidSettings, "trusted_proxies", err.Error())
	}
	normalized := make([]string, 0, len(prefixes))
	seen := make(map[string]struct{}, len(prefixes))
	for _, p := range prefixes {
		s := p.String()
		if _, dup := seen[s]; !dup {
			seen[s] = struct{}{}
			normalized = append(normalized, s)
		}
	}
	return normalized, nil
}

func resolveDrainDelaySeconds(in *int, profile string) (int, *invalidSettings) {
	if in == nil {
		if isClusterProfile(profile) {
			return defaultClusterDrain, nil
		}
		return 0, nil
	}
	if *in < 0 || *in > maxDrainDelaySec {
		return 0, invalid(codeInvalidSettings, "drain_delay_seconds", "must be between 0 and 60")
	}
	return *in, nil
}

func resolveKubernetesNamespace(in *string, profile string) (string, *invalidSettings) {
	raw := strings.TrimSpace(deref(in))
	if profile != config.ProfileKubernetes {
		return "", nil
	}
	if raw == "" {
		return defaultK8sNamespace, nil
	}
	if !dns1123LabelExpr.MatchString(raw) {
		return "", invalid(codeInvalidSettings, "kubernetes_namespace", "must be a valid DNS-1123 label (lowercase letters, digits, hyphens, 1-63 chars)")
	}
	return raw, nil
}

func resolveStorageForProfile(in installapi.InstallStorageSettings, profile string) (storageTarget, *invalidSettings) {
	if isClusterProfile(profile) && in.Driver != installapi.S3 {
		return storageTarget{}, invalid(
			codeS3RequiredForCluster,
			"driver",
			codeS3RequiredForCluster+": shared S3-compatible object storage is required for "+profile+" deployments",
		)
	}
	return resolveStorage(in)
}

// plan validates the whole request before anything is touched, reporting every
// problem at once under the field names of InstallCompletePayload.
func (s *Service) plan(p installapi.InstallCompletePayload, logo []byte) (installPlan, error) {
	fields := map[string]string{}
	merge := func(prefix string, v *invalidSettings) {
		if v == nil {
			return
		}
		for key, reason := range v.fields {
			if prefix == "" {
				fields[key] = reason
			} else {
				fields[prefix+"."+key] = reason
			}
		}
	}

	plan := installPlan{locale: string(p.Locale), logo: logo}
	if locales := s.modules.SupportedLocales(); !slices.Contains(locales, plan.locale) {
		fields["locale"] = "must be one of: " + strings.Join(locales, ", ")
	}

	var v *invalidSettings
	plan.deploymentProfile, v = resolveDeploymentProfile(p.DeploymentProfile)
	merge("", v)
	clusterRequired := isClusterProfile(plan.deploymentProfile)
	plan.trustedProxies, v = resolveTrustedProxies(p.TrustedProxies, clusterRequired)
	merge("", v)
	plan.drainDelaySeconds, v = resolveDrainDelaySeconds(p.DrainDelaySeconds, plan.deploymentProfile)
	merge("", v)
	plan.kubernetesNamespace, v = resolveKubernetesNamespace(p.KubernetesNamespace, plan.deploymentProfile)
	merge("", v)

	plan.database, v = s.resolveDatabase(p.Database)
	merge("database", v)
	plan.redis, v = s.resolveRedis(p.Redis)
	merge("redis", v)
	plan.storage, v = resolveStorageForProfile(p.Storage, plan.deploymentProfile)
	merge("storage", v)

	plan.institutionName = strings.TrimSpace(p.Institution.Name)
	plan.presetID = string(p.Institution.PresetId)
	if err := s.modules.CheckInstitution(plan.institutionName, plan.presetID); err != nil {
		if !mergeValidation(fields, "institution.", err) {
			return installPlan{}, err
		}
	}
	if raw := strings.TrimSpace(deref(p.Institution.AppUrl)); raw != "" {
		origin, ok := config.OriginOf(raw)
		if ok {
			plan.appURL, plan.appOrigin = raw, origin
		} else {
			fields["institution.app_url"] = "must be an http or https address"
		}
	}

	plan.admin = AdminSeed{
		FullName: strings.TrimSpace(p.Admin.FullName),
		Email:    strings.TrimSpace(string(p.Admin.Email)),
		Password: deref(p.Admin.Password),
	}
	if err := s.modules.CheckAdmin(plan.admin); err != nil {
		if !mergeValidation(fields, "admin.", err) {
			return installPlan{}, err
		}
	}
	// Stricter than an ordinary account: this one can do everything.
	if reason := checkAdminPassword(plan.admin.Password); reason != "" {
		fields["admin.password"] = reason
	}

	if logo != nil {
		if err := s.modules.ValidateLogo(logo); err != nil {
			var invalidLogo *apperr.ValidationError
			if !errors.As(err, &invalidLogo) {
				return installPlan{}, err
			}
			for _, reason := range invalidLogo.Fields {
				fields["logo"] = reason
			}
		}
	}

	if len(fields) > 0 {
		return installPlan{}, &apperr.ValidationError{Fields: fields}
	}
	return plan, nil
}

// mergeValidation copies the fields of a validation error under prefix. It
// reports false for any other error.
func mergeValidation(fields map[string]string, prefix string, err error) bool {
	var invalidErr *apperr.ValidationError
	if !errors.As(err, &invalidErr) {
		return false
	}
	for key, reason := range invalidErr.Fields {
		fields[prefix+key] = reason
	}
	return true
}

// checkAdminPassword requires 10-128 characters with a letter and a digit or
// symbol.
func checkAdminPassword(password string) string {
	const reason = "must be 10-128 characters with a letter and a digit or symbol"
	if n := utf8.RuneCountInString(password); n < minAdminPasswordLen || n > maxAdminPasswordLen {
		return reason
	}
	hasLetter, hasOther := false, false
	for _, r := range password {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case unicode.IsDigit(r) || unicode.IsPunct(r) || unicode.IsSymbol(r):
			hasOther = true
		}
	}
	if !hasLetter || !hasOther {
		return reason
	}
	return ""
}

// resolveDatabase turns the settings into a connection URL. Errors never contain
// the password.
func (s *Service) resolveDatabase(in installapi.InstallDatabaseSettings) (databaseTarget, *invalidSettings) {
	if deref(in.UseEnv) {
		databaseURL, ok := s.env.EnvDatabaseURL()
		if !ok {
			return databaseTarget{}, invalid(codeEnvMissing, "use_env", "needs DATABASE_URL on the server")
		}
		return databaseTarget{url: databaseURL, fromEnv: true}, nil
	}

	fields := map[string]string{}
	host := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(deref(in.Host)), "["), "]")
	switch {
	case host == "":
		fields["host"] = "is required"
	case len(host) > maxHostLen || !hostPattern.MatchString(host):
		fields["host"] = "must be a host name or IP address"
	}
	port := defaultPostgresPort
	if in.Port != nil {
		port = *in.Port
		if port < 1 || port > 65535 {
			fields["port"] = "must be between 1 and 65535"
		}
	}
	name := strings.TrimSpace(deref(in.Database))
	if reason := checkIdentifier(name); reason != "" {
		fields["database"] = reason
	}
	user := strings.TrimSpace(deref(in.User))
	if reason := checkIdentifier(user); reason != "" {
		fields["user"] = reason
	}
	password := deref(in.Password)
	if len(password) > maxSecretLen || strings.ContainsRune(password, 0) {
		fields["password"] = "must be at most 1024 characters"
	}
	sslMode := defaultSSLMode
	if in.SslMode != nil {
		sslMode = *in.SslMode
		if !sslMode.Valid() {
			fields["ssl_mode"] = "is not a PostgreSQL sslmode"
		}
	}
	if len(fields) > 0 {
		return databaseTarget{}, &invalidSettings{code: codeInvalidSettings, fields: fields}
	}

	u := url.URL{
		Scheme:   "postgres",
		User:     url.User(user),
		Host:     net.JoinHostPort(host, strconv.Itoa(port)),
		Path:     "/" + name,
		RawQuery: url.Values{"sslmode": {string(sslMode)}}.Encode(),
	}
	if password != "" {
		u.User = url.UserPassword(user, password)
	}
	return databaseTarget{url: u.String()}, nil
}

func checkIdentifier(s string) string {
	switch {
	case s == "":
		return "is required"
	case len(s) > maxIdentifierLen || !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl):
		return "must be at most 63 characters without control characters"
	}
	return ""
}

// resolveRedis checks the Redis settings.
func (s *Service) resolveRedis(in installapi.InstallRedisSettings) (redisTarget, *invalidSettings) {
	if deref(in.UseEnv) {
		redis, set, err := s.env.EnvRedis()
		switch {
		case !set:
			return redisTarget{}, invalid(codeEnvMissing, "use_env", "needs REDIS_URL or REDIS_ADDR on the server")
		case err != nil:
			return redisTarget{}, invalid(codeInvalidSettings, "use_env", "found an invalid REDIS_URL on the server")
		}
		return redisTarget{Redis: redis, fromEnv: true}, nil
	}

	fields := map[string]string{}
	addr := strings.TrimSpace(deref(in.Addr))
	host, port, err := net.SplitHostPort(addr)
	portNumber, portErr := strconv.Atoi(port)
	switch {
	case addr == "":
		fields["addr"] = "is required"
	case len(addr) > maxRedisAddrLen || err != nil || host == "" || !hostPattern.MatchString(host) ||
		portErr != nil || portNumber < 1 || portNumber > 65535:
		fields["addr"] = "must be host:port, such as 127.0.0.1:6379"
	}
	redisDB := 0
	if in.Db != nil {
		redisDB = *in.Db
		if redisDB < 0 || redisDB > maxRedisDB {
			fields["db"] = "must be between 0 and 255"
		}
	}
	password := deref(in.Password)
	if len(password) > maxSecretLen || strings.ContainsRune(password, 0) {
		fields["password"] = "must be at most 1024 characters"
	}
	if len(fields) > 0 {
		return redisTarget{}, &invalidSettings{code: codeInvalidSettings, fields: fields}
	}
	return redisTarget{Redis: config.Redis{Addr: addr, Password: password, DB: redisDB}}, nil
}

// resolveStorage checks the storage settings for local disk or S3-compatible stores.
func resolveStorage(in installapi.InstallStorageSettings) (storageTarget, *invalidSettings) {
	switch in.Driver {
	case installapi.Local:
		dir := strings.TrimSpace(deref(in.LocalDir))
		if dir == "" {
			dir = defaultLocalDir
		}
		if len(dir) > maxLocalDirLen || !utf8.ValidString(dir) || strings.ContainsFunc(dir, unicode.IsControl) {
			return storageTarget{}, invalid(codeInvalidSettings, "local_dir", "must be a directory path of at most 1024 characters")
		}
		return storageTarget{driver: storage.DriverLocal, localDir: dir}, nil
	case installapi.S3:
		return resolveS3Storage(in.S3)
	default:
		return storageTarget{}, invalid(codeInvalidSettings, "driver", "must be local or s3")
	}
}

func resolveS3Storage(in *installapi.InstallS3Settings) (storageTarget, *invalidSettings) {
	if in == nil {
		return storageTarget{}, invalid(codeInvalidSettings, "s3", "is required when driver is s3")
	}
	fields := map[string]string{}

	endpoint, err := storage.ValidateS3Endpoint(deref(in.Endpoint))
	if err != nil {
		fields["s3.endpoint"] = "must be an http or https URL without credentials or query parameters"
	}

	region := strings.TrimSpace(deref(in.Region))
	if region == "" {
		region = storage.DefaultS3Region
	}
	if len(region) > maxRegionLen || !regionPattern.MatchString(region) {
		fields["s3.region"] = "must be 1-64 letters, digits, or hyphens"
	}

	bucket := strings.TrimSpace(in.Bucket)
	if bucket == "" {
		fields["s3.bucket"] = "is required"
	} else if len(bucket) > maxBucketLen || !bucketPattern.MatchString(bucket) || strings.Contains(bucket, "..") {
		fields["s3.bucket"] = "must be 1-63 valid bucket characters"
	}

	accessKeyID := strings.TrimSpace(deref(in.AccessKeyId))
	if accessKeyID == "" {
		fields["s3.access_key_id"] = "is required"
	} else if len(accessKeyID) > maxAccessKeyLen || !utf8.ValidString(accessKeyID) || strings.ContainsFunc(accessKeyID, unicode.IsControl) {
		fields["s3.access_key_id"] = "must be at most 256 characters without control characters"
	}

	secretAccessKey := deref(in.SecretAccessKey)
	if secretAccessKey == "" {
		fields["s3.secret_access_key"] = "is required"
	} else if len(secretAccessKey) > maxSecretLen || strings.ContainsRune(secretAccessKey, 0) {
		fields["s3.secret_access_key"] = "must be at most 1024 characters"
	}

	prefix, prefixErr := storage.NormalizePrefix(deref(in.Prefix))
	if prefixErr != nil {
		fields["s3.prefix"] = "must contain slash-separated segments without traversal"
	}

	if len(fields) > 0 {
		return storageTarget{}, &invalidSettings{code: codeInvalidSettings, fields: fields}
	}

	return storageTarget{
		driver: storage.DriverS3,
		s3: storage.S3Options{
			Endpoint:        endpoint,
			Region:          region,
			Bucket:          bucket,
			AccessKeyID:     accessKeyID,
			SecretAccessKey: secretAccessKey,
			Prefix:          prefix,
			ForcePathStyle:  deref(in.ForcePathStyle),
		},
	}, nil
}

func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// databaseCheck widens a component check to the database report.
func databaseCheck(c installapi.InstallCheck) installapi.InstallDatabaseCheck {
	return installapi.InstallDatabaseCheck{Status: c.Status, Code: c.Code, Message: c.Message}
}
