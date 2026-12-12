package installer

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	// minPostgresVersion is PostgreSQL 16, as server_version_num counts.
	minPostgresVersion = 160000
	storageDirPerm     = 0o750

	codeOK                 = "ok"
	codeUnreachable        = "unreachable"
	codeTimeout            = "timeout"
	codeAuthFailed         = "auth_failed"
	codeDatabaseMissing    = "database_missing"
	codeBucketMissing      = "bucket_missing"
	codeUnsupportedVersion = "unsupported_version"
	codeAlreadyInstalled   = "already_installed"
	codeNotWritable        = "not_writable"
	codeFailed             = "failed"
)

func passed(message string) installapi.InstallCheck {
	return installapi.InstallCheck{Status: installapi.Ok, Code: codeOK, Message: message}
}

func failed(code, message string) installapi.InstallCheck {
	return installapi.InstallCheck{Status: installapi.Error, Code: code, Message: message}
}

// databaseProbe is the result of trying a database. pool is open when the
// connection worked; close releases it.
type databaseProbe struct {
	report installapi.InstallDatabaseCheck
	pool   *pgxpool.Pool
}

func (p databaseProbe) close() {
	if p.pool != nil {
		p.pool.Close()
	}
}

// probeDatabase connects, checks the server version and whether the database is
// already installed. Reports never contain the connection settings.
func (s *Service) probeDatabase(ctx context.Context, databaseURL string) databaseProbe {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	pool, err := db.Open(ctx, databaseURL)
	if err != nil {
		return databaseProbe{report: databaseCheck(failed(codeInvalidSettings, "the connection settings are not valid"))}
	}
	fail := func(code, message string, cause error) databaseProbe {
		pool.Close()
		s.logger.InfoContext(ctx, "installer: database check failed", slog.String("code", code), slog.Any("error", cause))
		return databaseProbe{report: databaseCheck(failed(code, message))}
	}

	if err = pool.Ping(ctx); err != nil {
		code, message := classifyDatabaseError(err)
		return fail(code, message, err)
	}
	version, err := sqlcdb.New(pool).ServerVersion(ctx)
	if err != nil {
		code, message := classifyDatabaseError(err)
		return fail(code, message, err)
	}
	if version.VersionNum < minPostgresVersion {
		return fail(codeUnsupportedVersion, "PostgreSQL 16 or newer is required", nil)
	}
	installed, err := s.modules.SystemAdminExists(ctx, pool)
	if err != nil {
		code, message := classifyDatabaseError(err)
		return fail(code, message, err)
	}

	report := installapi.InstallDatabaseCheck{
		Status: installapi.Ok, Code: codeOK, Message: "connected",
		ServerVersion: &version.Version, AlreadyInstalled: installed,
	}
	if installed {
		report.Status, report.Code = installapi.Warning, codeAlreadyInstalled
		report.Message = "this database already holds an elgo-lms installation; choose an empty database"
	}
	return databaseProbe{report: report, pool: pool}
}

func classifyDatabaseError(err error) (code, message string) {
	if errors.Is(err, context.DeadlineExceeded) || pgconn.Timeout(err) {
		return codeTimeout, "PostgreSQL did not answer within 5 seconds"
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "28P01", "28000":
			return codeAuthFailed, "PostgreSQL rejected the user name or password"
		case "3D000":
			return codeDatabaseMissing, "the database does not exist; create it first"
		}
		return codeFailed, "PostgreSQL refused the connection (SQLSTATE " + pgErr.Code + ")"
	}
	text := strings.ToLower(err.Error())
	if strings.Contains(text, "tls") || strings.Contains(text, "ssl") {
		return codeFailed, "the ssl_mode does not match the PostgreSQL server"
	}
	return codeUnreachable, "PostgreSQL is not reachable at this host and port"
}

// redisProbe is the result of trying a Redis server. client is open when the
// connection worked; close releases it.
type redisProbe struct {
	report installapi.InstallCheck
	client *redis.Client
}

func (p redisProbe) close(logger *slog.Logger) {
	if p.client == nil {
		return
	}
	if err := p.client.Close(); err != nil {
		logger.Warn("installer: close redis", slog.Any("error", err))
	}
}

func (s *Service) probeRedis(ctx context.Context, target redisTarget) redisProbe {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	client := redis.New(redis.Options{Addr: target.Addr, Password: target.Password, DB: target.DB})
	if err := client.HealthCheck(ctx); err != nil {
		code, message := classifyRedisError(err)
		s.logger.InfoContext(ctx, "installer: redis check failed", slog.String("code", code), slog.Any("error", err))
		if closeErr := client.Close(); closeErr != nil {
			s.logger.WarnContext(ctx, "installer: close redis", slog.Any("error", closeErr))
		}
		return redisProbe{report: failed(code, message)}
	}
	return redisProbe{report: passed("connected"), client: client}
}

func classifyRedisError(err error) (code, message string) {
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return codeTimeout, "Redis did not answer within 5 seconds"
	}
	text := strings.ToUpper(err.Error())
	switch {
	case strings.Contains(text, "NOAUTH"), strings.Contains(text, "WRONGPASS"), strings.Contains(text, "INVALID PASSWORD"):
		return codeAuthFailed, "Redis rejected the password"
	case strings.Contains(text, "DB INDEX"):
		return codeInvalidSettings, "this Redis server has no database with that number"
	}
	return codeUnreachable, "Redis is not reachable at this address"
}

// probeStorage checks that the configured storage backend (local directory or
// S3-compatible bucket) is reachable and writable.
func (s *Service) probeStorage(ctx context.Context, target storageTarget) installapi.InstallCheck {
	if target.driver == storage.DriverS3 {
		return s.probeS3Storage(ctx, target.s3)
	}
	if err := os.MkdirAll(target.localDir, storageDirPerm); err != nil {
		return failed(codeNotWritable, "the storage directory cannot be created by the server")
	}
	f, err := os.CreateTemp(target.localDir, ".elgo-install-check-*")
	if err != nil {
		return failed(codeNotWritable, "the storage directory is not writable by the server")
	}
	_, writeErr := f.WriteString("ok")
	closeErr := f.Close()
	removeErr := os.Remove(f.Name())
	if writeErr != nil || closeErr != nil || removeErr != nil {
		return failed(codeNotWritable, "the storage directory is not writable by the server")
	}
	return passed("writable")
}

func (s *Service) probeS3Storage(ctx context.Context, opts storage.S3Options) installapi.InstallCheck {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	store, err := storage.NewS3(opts)
	if err != nil {
		return failed(codeInvalidSettings, "the S3 storage settings are not valid")
	}
	if err = store.Probe(ctx); err != nil {
		code, message := classifyS3Error(err)
		s.logger.InfoContext(ctx, "installer: s3 storage check failed", slog.String("code", code))
		return failed(code, message)
	}
	return passed("connected and writable")
}

func classifyS3Error(err error) (code, message string) {
	var probeErr *storage.S3ProbeError
	if errors.As(err, &probeErr) {
		switch probeErr.Kind {
		case storage.S3ErrorTimeout:
			return codeTimeout, probeErr.Message
		case storage.S3ErrorAuthFailed:
			return codeAuthFailed, probeErr.Message
		case storage.S3ErrorBucketMissing:
			return codeBucketMissing, probeErr.Message
		case storage.S3ErrorNotWritable:
			return codeNotWritable, probeErr.Message
		case storage.S3ErrorUnreachable:
			return codeUnreachable, probeErr.Message
		default:
			return codeFailed, probeErr.Message
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return codeTimeout, "S3 did not answer within 5 seconds"
	}
	return codeFailed, "S3 storage check failed"
}
