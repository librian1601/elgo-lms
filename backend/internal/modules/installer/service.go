package installer

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	// probeTimeout bounds each connection test.
	probeTimeout = 5 * time.Second
	// installTimeout bounds a whole installation, migrations included.
	installTimeout = 2 * time.Minute
	// cleanupTimeout bounds the undoing of a failed installation.
	cleanupTimeout = 10 * time.Second
	// secretBytes of randomness make each generated secret (hex encoded, 64
	// characters).
	secretBytes = 32
)

// Modules is what the installer needs from the domain modules; cmd/server
// wires it to iam, site and theme.
type Modules interface {
	// SupportedLocales lists the UI locales in display order.
	SupportedLocales() []string
	// CheckAdmin validates the first administrator's account. Field names of
	// a validation error are those of InstallAdmin.
	CheckAdmin(admin AdminSeed) error
	// CheckInstitution validates the institution name and theme preset. Field
	// names of a validation error are those of InstallInstitution.
	CheckInstitution(name, presetID string) error
	// ValidateLogo checks that raw is a PNG, JPEG or WebP logo of at most 2 MiB.
	ValidateLogo(raw []byte) error
	// SaveLogo stores a logo and returns its URL.
	SaveLogo(ctx context.Context, files storage.Store, raw []byte) (string, error)
	// DeleteLogo removes a logo saved by SaveLogo.
	DeleteLogo(ctx context.Context, files storage.Store, logoURL string) error
	// SystemAdminExists reports whether the database is already installed. A
	// database without tables is not.
	SystemAdminExists(ctx context.Context, pool *pgxpool.Pool) (bool, error)
	// Seed creates the first administrator, the site settings and the theme
	// inside tx. It fails with the conflict already_installed when the
	// database already has a system administrator.
	Seed(ctx context.Context, tx pgx.Tx, seed Seed) (Admin, error)
	// ForgetCached removes settings that an earlier installation may have
	// cached in the same Redis database.
	ForgetCached(ctx context.Context, client *redis.Client) error
}

// AdminSeed is the first administrator.
type AdminSeed struct {
	FullName string
	Email    string
	Password string
}

// InstitutionSeed is the branding of the institution.
type InstitutionSeed struct {
	Name     string
	PresetID string
	LogoURL  string
}

// Seed is what an installation writes to the database.
type Seed struct {
	Admin       AdminSeed
	Locale      string
	Institution InstitutionSeed
}

// Admin is the created administrator.
type Admin struct {
	ID       uuid.UUID
	Email    string
	Username string
}

// CompleteResult is returned once by Complete when installation succeeds.
type CompleteResult struct {
	Admin               Admin
	DeploymentArtifacts *installapi.InstallDeploymentArtifacts
}

// Activator starts the application of Live Mode.
type Activator interface {
	// Prepare builds the application on cfg without serving it yet.
	Prepare(ctx context.Context, cfg config.Config) (Activation, error)
}

// Activation is a prepared application.
type Activation interface {
	// Activate starts serving it. It fails while the server shuts down.
	Activate() error
	// Abort releases an application that will not be served.
	Abort(ctx context.Context) error
}

// Dependencies wires a Service.
type Dependencies struct {
	Env       config.Environment
	Server    config.Server
	Modules   Modules
	Activator Activator
	Logger    *slog.Logger
}

// Service runs installations. Only one runs at a time, and none after one
// succeeded.
type Service struct {
	env         config.Environment
	server      config.Server
	modules     Modules
	activator   Activator
	logger      *slog.Logger
	random      io.Reader
	timeout     time.Duration
	migrate     func(ctx context.Context, pool *pgxpool.Pool) error
	hostProfile func() installapi.InstallHostProfile

	installing sync.Mutex
	installed  atomic.Bool
}

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}
	s := &Service{
		env: deps.Env, server: deps.Server, modules: deps.Modules, activator: deps.Activator,
		logger: logger, random: rand.Reader, timeout: probeTimeout,
	}
	s.migrate = func(ctx context.Context, pool *pgxpool.Pool) error { return Migrate(ctx, pool, s.logger) }
	s.hostProfile = func() installapi.InstallHostProfile { return detectHostProfile(s.env.ConfigPath()) }
	return s
}

// Status reports what the installer form needs to know.
func (s *Service) Status() installapi.InstallStatus {
	locales := s.modules.SupportedLocales()
	supported := make([]installapi.SiteLocale, len(locales))
	for i, l := range locales {
		supported[i] = installapi.SiteLocale(l)
	}
	return installapi.InstallStatus{
		Installed:        s.installed.Load(),
		SupportedLocales: supported,
		EnvHints: installapi.InstallEnvHints{
			HasDatabaseUrl: s.env.EnvSet("DATABASE_URL"),
			HasRedisUrl:    s.env.EnvRedisSet(),
		},
	}
}

// HostProfile reports read-only hardware and execution environment details of
// this server to help the operator pick a suitable deployment profile.
func (s *Service) HostProfile() installapi.InstallHostProfile {
	return s.hostProfile()
}

// TestConnections tries the settings without saving anything.
func (s *Service) TestConnections(ctx context.Context, in installapi.InstallConnectionsRequest) installapi.InstallConnectionsReport {
	report := installapi.InstallConnectionsReport{}

	var wg sync.WaitGroup
	wg.Go(func() {
		target, invalid := s.resolveDatabase(in.Database)
		if invalid != nil {
			report.Database = databaseCheck(invalid.check())
			return
		}
		probe := s.probeDatabase(ctx, target.url)
		probe.close()
		report.Database = probe.report
	})
	wg.Go(func() {
		target, invalid := s.resolveRedis(in.Redis)
		if invalid != nil {
			report.Redis = invalid.check()
			return
		}
		probe := s.probeRedis(ctx, target)
		probe.close(s.logger)
		report.Redis = probe.report
	})
	profile, profileInvalid := resolveDeploymentProfile(in.DeploymentProfile)
	wg.Go(func() {
		if profileInvalid != nil {
			report.Storage = profileInvalid.check()
			return
		}
		target, invalid := resolveStorageForProfile(in.Storage, profile)
		if invalid != nil {
			report.Storage = invalid.check()
			return
		}
		report.Storage = s.probeStorage(ctx, target)
	})
	wg.Wait()

	report.Ready = report.Database.Status == installapi.Ok && report.Redis.Status == installapi.Ok &&
		report.Storage.Status == installapi.Ok
	return report
}

// Complete installs the application and switches the server to Live Mode.
func (s *Service) Complete(ctx context.Context, payload installapi.InstallCompletePayload, logo []byte) (CompleteResult, error) {
	if !s.installing.TryLock() {
		return CompleteResult{}, apperr.Conflict("install_in_progress", "another installation is running")
	}
	defer s.installing.Unlock()
	if s.installed.Load() {
		return CompleteResult{}, alreadyInstalled()
	}

	plan, err := s.plan(payload, logo)
	if err != nil {
		return CompleteResult{}, err
	}
	// A browser that goes away must not stop the installation halfway.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), installTimeout)
	defer cancel()
	return s.install(ctx, plan)
}

func alreadyInstalled() error {
	return apperr.Conflict("already_installed", "the database already has a system administrator")
}

// install runs the steps in an order that leaves nothing behind when one of
// them fails: everything that can fail happens before the single transaction
// that writes the installation, and elgo.yaml is staged before and moved into
// place right after it.
func (s *Service) install(ctx context.Context, plan installPlan) (CompleteResult, error) {
	// 1. Test the connections again.
	database := s.probeDatabase(ctx, plan.database.url)
	defer database.close()
	cache := s.probeRedis(ctx, plan.redis)
	defer cache.close(s.logger)
	storageReport := s.probeStorage(ctx, plan.storage)
	if failed := failedChecks(database.report, cache.report, storageReport); failed != nil {
		if database.report.AlreadyInstalled {
			return CompleteResult{}, alreadyInstalled()
		}
		return CompleteResult{}, failed
	}

	// 2. Apply the embedded migrations.
	if err := s.migrate(ctx, database.pool); err != nil {
		return CompleteResult{}, err
	}
	// 3. Never take over an installation (CreateFirstAdmin checks again
	// under a lock).
	exists, err := s.modules.SystemAdminExists(ctx, database.pool)
	if err != nil {
		return CompleteResult{}, fmt.Errorf("installer: %w", err)
	}
	if exists {
		return CompleteResult{}, alreadyInstalled()
	}

	// 4. Secrets, the logo and the configuration of Live Mode.
	jwtSecret, err := s.secret()
	if err != nil {
		return CompleteResult{}, err
	}
	signingSecret, err := s.secret()
	if err != nil {
		return CompleteResult{}, err
	}
	files, err := storage.New(storage.Options{
		Driver:        plan.storage.driver,
		LocalDir:      plan.storage.localDir,
		SigningSecret: signingSecret,
		S3:            plan.storage.s3,
	})
	if err != nil {
		return CompleteResult{}, fmt.Errorf("installer: open storage: %w", err)
	}
	if closer, ok := files.(io.Closer); ok {
		defer func() {
			if closeErr := closer.Close(); closeErr != nil {
				s.logger.WarnContext(ctx, "close installer storage", slog.Any("error", closeErr))
			}
		}()
	}
	logoURL := ""
	if plan.logo != nil {
		if logoURL, err = s.modules.SaveLogo(ctx, files, plan.logo); err != nil {
			return CompleteResult{}, err
		}
	}
	committed := false
	defer func() {
		if !committed && logoURL != "" {
			s.deleteLogo(ctx, files, logoURL)
		}
	}()

	file := s.configFile(plan, jwtSecret, signingSecret)
	cfg, err := s.env.WithFile(file).Config()
	if err != nil {
		return CompleteResult{}, fmt.Errorf("installer: configuration of Live Mode: %w", err)
	}

	// For standalone and load_balancer, writing elgo.yaml is mandatory. For
	// kubernetes, the container root filesystem may be read-only, so staging is
	// best-effort and generated ConfigMap/Secret manifests carry the configuration.
	var staged *config.StagedFile
	staged, stageErr := config.StageFile(s.env.ConfigPath(), file)
	if stageErr != nil {
		if plan.deploymentProfile != config.ProfileKubernetes {
			return CompleteResult{}, stageErr
		}
		s.logger.WarnContext(ctx, "kubernetes profile: local config directory is not writable; proceeding with in-memory activation and manifest artifacts",
			slog.String("path", s.env.ConfigPath()))
	} else {
		defer func() {
			if discardErr := staged.Discard(); discardErr != nil {
				s.logger.WarnContext(ctx, "remove staged config", slog.Any("error", discardErr))
			}
		}()
	}

	// 5. Build the application, so that it cannot fail once the
	// installation is saved.
	activation, err := s.activator.Prepare(ctx, cfg)
	if err != nil {
		return CompleteResult{}, fmt.Errorf("installer: prepare Live Mode: %w", err)
	}
	activated := false
	defer func() {
		if !activated {
			s.abort(ctx, activation)
		}
	}()

	// 6. The first administrator, the locale and the theme, all or nothing.
	var admin Admin
	err = db.WithTx(ctx, database.pool, func(tx pgx.Tx) error {
		var seedErr error
		admin, seedErr = s.modules.Seed(ctx, tx, Seed{
			Admin:  plan.admin,
			Locale: plan.locale,
			Institution: InstitutionSeed{
				Name: plan.institutionName, PresetID: plan.presetID, LogoURL: logoURL,
			},
		})
		return seedErr
	})
	if err != nil {
		return CompleteResult{}, err
	}
	committed = true

	// 7. elgo.yaml, mode 0600 (best-effort on read-only Kubernetes filesystems).
	configWritten := false
	if staged != nil {
		if err = staged.Commit(); err != nil {
			if plan.deploymentProfile != config.ProfileKubernetes {
				s.logger.ErrorContext(ctx, "the installation is saved in the database, but elgo.yaml could not be written",
					slog.String("path", s.env.ConfigPath()), slog.Any("error", err))
				return CompleteResult{}, fmt.Errorf("installer: write %s: %w", s.env.ConfigPath(), err)
			}
			s.logger.WarnContext(ctx, "kubernetes profile: elgo.yaml commit skipped; use generated ConfigMap and Secret artifacts",
				slog.String("path", s.env.ConfigPath()))
		} else {
			configWritten = true
		}
	}

	// 8. Encode one-time deployment artifacts for cluster profiles (never logged).
	artifacts, err := buildDeploymentArtifacts(plan, file, configWritten)
	if err != nil {
		return CompleteResult{}, err
	}

	// 9. Live Mode, without a restart.
	if err = s.modules.ForgetCached(ctx, cache.client); err != nil {
		s.logger.WarnContext(ctx, "clear cached settings", slog.Any("error", err))
	}
	s.installed.Store(true)
	if err = activation.Activate(); err != nil {
		return CompleteResult{}, fmt.Errorf("installer: start Live Mode: %w", err)
	}
	activated = true
	s.logger.InfoContext(ctx, "installation complete: serving Live Mode",
		slog.String("profile", plan.deploymentProfile),
		slog.Bool("config_written", configWritten),
		slog.String("admin_id", admin.ID.String()))
	return CompleteResult{Admin: admin, DeploymentArtifacts: artifacts}, nil
}

// secret returns 32 random bytes, hex encoded.
func (s *Service) secret() (string, error) {
	raw := make([]byte, secretBytes)
	if _, err := io.ReadFull(s.random, raw); err != nil {
		return "", fmt.Errorf("installer: generate secret: %w", err)
	}
	return hex.EncodeToString(raw), nil
}

// configFile is the elgo.yaml of the installation. Settings taken from the
// environment stay there and are not copied into the file.
func (s *Service) configFile(plan installPlan, jwtSecret, signingSecret string) config.File {
	storageFile := config.StorageFile{
		Driver:        plan.storage.driver,
		SigningSecret: signingSecret,
	}
	if plan.storage.driver == storage.DriverS3 {
		forcePathStyle := plan.storage.s3.ForcePathStyle
		storageFile.S3 = config.S3File{
			Endpoint:        plan.storage.s3.Endpoint,
			Region:          plan.storage.s3.Region,
			Bucket:          plan.storage.s3.Bucket,
			AccessKeyID:     plan.storage.s3.AccessKeyID,
			SecretAccessKey: plan.storage.s3.SecretAccessKey,
			Prefix:          plan.storage.s3.Prefix,
			ForcePathStyle:  &forcePathStyle,
		}
	} else {
		storageFile.LocalDir = plan.storage.localDir
	}

	file := config.File{
		App: config.AppFile{
			Env:               s.server.AppEnv,
			Port:              s.server.AppPort,
			FrontendOrigin:    s.server.FrontendOrigin,
			DeploymentProfile: plan.deploymentProfile,
		},
		JWT:     config.JWTFile{Secret: jwtSecret},
		Storage: storageFile,
	}
	if len(plan.trustedProxies) > 0 {
		file.App.TrustedProxies = config.StringList(strings.Join(plan.trustedProxies, ","))
	}
	if plan.drainDelaySeconds > 0 {
		file.App.DrainDelay = fmt.Sprintf("%ds", plan.drainDelaySeconds)
	}
	if plan.deploymentProfile == config.ProfileKubernetes {
		autoMigrate := false
		file.App.AutoMigrate = &autoMigrate
	}
	if plan.appURL != "" {
		file.App.URL = plan.appURL
		file.App.FrontendOrigin = plan.appOrigin
	}
	if !plan.database.fromEnv || isClusterProfile(plan.deploymentProfile) {
		file.Database.URL = plan.database.url
	}
	if !plan.redis.fromEnv || isClusterProfile(plan.deploymentProfile) {
		redisDB := plan.redis.DB
		file.Redis = config.RedisFile{Addr: plan.redis.Addr, Password: plan.redis.Password, DB: &redisDB}
	}
	return file
}

func (s *Service) deleteLogo(ctx context.Context, files storage.Store, logoURL string) {
	cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := s.modules.DeleteLogo(cleanCtx, files, logoURL); err != nil {
		s.logger.WarnContext(ctx, "remove the logo of a failed installation", slog.Any("error", err))
	}
}

func (s *Service) abort(ctx context.Context, activation Activation) {
	cleanCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := activation.Abort(cleanCtx); err != nil {
		s.logger.WarnContext(ctx, "release the prepared application", slog.Any("error", err))
	}
}

// ConnectionError reports components that could not be used; Details holds a
// safe reason per component.
type ConnectionError struct {
	Details map[string]string
}

func (e *ConnectionError) Error() string {
	return fmt.Sprintf("installer: connections failed: %v", e.Details)
}

// failedChecks returns a ConnectionError for the checks that did not pass.
func failedChecks(database installapi.InstallDatabaseCheck, cache, files installapi.InstallCheck) error {
	details := map[string]string{}
	if database.Status != installapi.Ok {
		details["database"] = database.Message
	}
	if cache.Status != installapi.Ok {
		details["redis"] = cache.Message
	}
	if files.Status != installapi.Ok {
		details["storage"] = files.Message
	}
	if len(details) == 0 {
		return nil
	}
	return &ConnectionError{Details: details}
}

// isConnectionError reports whether err is a ConnectionError.
func isConnectionError(err error) (*ConnectionError, bool) {
	var connErr *ConnectionError
	ok := errors.As(err, &connErr)
	return connErr, ok
}
