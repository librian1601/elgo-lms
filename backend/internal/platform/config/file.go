package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// fileMode keeps elgo.yaml, which holds the secrets, private to the server's
// user.
const fileMode fs.FileMode = 0o600

// ErrConfigExists is returned instead of replacing an existing elgo.yaml.
var ErrConfigExists = errors.New("config: elgo.yaml already exists")

// File is the schema of elgo.yaml. Every field is optional and every one can be
// overridden by its environment variable, named in the comments.
type File struct {
	App      AppFile      `yaml:"app,omitempty"`
	Database DatabaseFile `yaml:"database,omitempty"`
	Redis    RedisFile    `yaml:"redis,omitempty"`
	JWT      JWTFile      `yaml:"jwt,omitempty"`
	Storage  StorageFile  `yaml:"storage,omitempty"`
}

// StringList holds a comma-separated setting in elgo.yaml while also accepting
// a YAML list of strings (such as ["127.0.0.1/32", "::1/128"]).
type StringList string

// UnmarshalYAML implements yaml.Unmarshaler.
func (s *StringList) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		var raw string
		if err := value.Decode(&raw); err != nil {
			return err
		}
		*s = StringList(raw)
		return nil
	case yaml.SequenceNode:
		var items []string
		if err := value.Decode(&items); err != nil {
			return err
		}
		*s = StringList(strings.Join(items, ","))
		return nil
	default:
		return errors.New("must be a comma-separated string or a YAML list of strings")
	}
}

// AppFile holds the server settings.
type AppFile struct {
	Env               string     `yaml:"env,omitempty"`                // APP_ENV
	Port              int        `yaml:"port,omitempty"`               // APP_PORT
	URL               string     `yaml:"url,omitempty"`                // APP_URL
	FrontendOrigin    string     `yaml:"frontend_origin,omitempty"`    // FRONTEND_ORIGIN
	APIOrigin         string     `yaml:"api_origin,omitempty"`         // API_ORIGIN
	DeploymentProfile string     `yaml:"deployment_profile,omitempty"` // DEPLOYMENT_PROFILE
	TrustedProxies    StringList `yaml:"trusted_proxies,omitempty"`    // TRUSTED_PROXIES
	DrainDelay        string     `yaml:"drain_delay,omitempty"`        // DRAIN_DELAY
	AutoMigrate       *bool      `yaml:"auto_migrate,omitempty"`       // AUTO_MIGRATE
}

// DatabaseFile holds the PostgreSQL connection.
type DatabaseFile struct {
	URL string `yaml:"url,omitempty"` // DATABASE_URL
}

// RedisFile holds the Redis connection.
type RedisFile struct {
	Addr     string `yaml:"addr,omitempty"`     // REDIS_ADDR
	Password string `yaml:"password,omitempty"` // REDIS_PASSWORD
	DB       *int   `yaml:"db,omitempty"`       // REDIS_DB
}

// JWTFile holds the token settings.
type JWTFile struct {
	Secret     string `yaml:"secret,omitempty"`      // JWT_SECRET
	AccessTTL  string `yaml:"access_ttl,omitempty"`  // JWT_ACCESS_TTL
	RefreshTTL string `yaml:"refresh_ttl,omitempty"` // JWT_REFRESH_TTL
}

// StorageFile holds the file storage settings.
type StorageFile struct {
	Driver        string `yaml:"driver,omitempty"`         // STORAGE_DRIVER
	LocalDir      string `yaml:"local_dir,omitempty"`      // STORAGE_LOCAL_DIR
	SigningSecret string `yaml:"signing_secret,omitempty"` // STORAGE_SIGNING_SECRET
	S3            S3File `yaml:"s3,omitempty"`
}

// S3File holds S3-compatible object storage settings.
type S3File struct {
	Endpoint        string `yaml:"endpoint,omitempty"`          // S3_ENDPOINT
	Region          string `yaml:"region,omitempty"`            // S3_REGION
	Bucket          string `yaml:"bucket,omitempty"`            // S3_BUCKET
	AccessKeyID     string `yaml:"access_key_id,omitempty"`     // S3_ACCESS_KEY_ID
	SecretAccessKey string `yaml:"secret_access_key,omitempty"` // S3_SECRET_ACCESS_KEY
	Prefix          string `yaml:"prefix,omitempty"`            // S3_PREFIX
	ForcePathStyle  *bool  `yaml:"force_path_style,omitempty"`  // S3_FORCE_PATH_STYLE
}

// fileKeys are the environment variables that values can stand in for, and
// REDIS_URL, which replaces the three of Redis.
var fileKeys = []string{
	"APP_ENV", "APP_PORT", "APP_URL", "FRONTEND_ORIGIN", "API_ORIGIN", "DEPLOYMENT_PROFILE", "TRUSTED_PROXIES",
	"DRAIN_DELAY", "AUTO_MIGRATE", "DATABASE_URL", "REDIS_URL", "REDIS_ADDR", "REDIS_PASSWORD", "REDIS_DB",
	"JWT_SECRET", "JWT_ACCESS_TTL", "JWT_REFRESH_TTL", "STORAGE_DRIVER", "STORAGE_LOCAL_DIR", "STORAGE_SIGNING_SECRET",
	"S3_ENDPOINT", "S3_REGION", "S3_BUCKET", "S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY", "S3_PREFIX", "S3_FORCE_PATH_STYLE",
}

// values maps the file onto the environment variables it stands in for.
func (f File) values() map[string]string {
	values := map[string]string{}
	set := func(key, value string) {
		if value != "" {
			values[key] = value
		}
	}
	set("APP_ENV", f.App.Env)
	if f.App.Port != 0 {
		set("APP_PORT", strconv.Itoa(f.App.Port))
	}
	set("APP_URL", f.App.URL)
	set("FRONTEND_ORIGIN", f.App.FrontendOrigin)
	set("API_ORIGIN", f.App.APIOrigin)
	set("DEPLOYMENT_PROFILE", f.App.DeploymentProfile)
	set("TRUSTED_PROXIES", string(f.App.TrustedProxies))
	set("DRAIN_DELAY", f.App.DrainDelay)
	if f.App.AutoMigrate != nil {
		set("AUTO_MIGRATE", strconv.FormatBool(*f.App.AutoMigrate))
	}
	set("DATABASE_URL", f.Database.URL)
	set("REDIS_ADDR", f.Redis.Addr)
	set("REDIS_PASSWORD", f.Redis.Password)
	if f.Redis.DB != nil {
		set("REDIS_DB", strconv.Itoa(*f.Redis.DB))
	}
	set("JWT_SECRET", f.JWT.Secret)
	set("JWT_ACCESS_TTL", f.JWT.AccessTTL)
	set("JWT_REFRESH_TTL", f.JWT.RefreshTTL)
	set("STORAGE_DRIVER", f.Storage.Driver)
	set("STORAGE_LOCAL_DIR", f.Storage.LocalDir)
	set("STORAGE_SIGNING_SECRET", f.Storage.SigningSecret)
	set("S3_ENDPOINT", f.Storage.S3.Endpoint)
	set("S3_REGION", f.Storage.S3.Region)
	set("S3_BUCKET", f.Storage.S3.Bucket)
	set("S3_ACCESS_KEY_ID", f.Storage.S3.AccessKeyID)
	set("S3_SECRET_ACCESS_KEY", f.Storage.S3.SecretAccessKey)
	set("S3_PREFIX", f.Storage.S3.Prefix)
	if f.Storage.S3.ForcePathStyle != nil {
		set("S3_FORCE_PATH_STYLE", strconv.FormatBool(*f.Storage.S3.ForcePathStyle))
	}
	return values
}

// ReadFile reads elgo.yaml. found is false when it does not exist. Unknown keys
// are an error, so that a typo cannot silently fall back to a default.
func ReadFile(path string) (file File, found bool, err error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- the operator chooses the path
	if errors.Is(err, fs.ErrNotExist) {
		return File{}, false, nil
	}
	if err != nil {
		return File{}, false, fmt.Errorf("config: read %s: %w", path, err)
	}
	if file, err = ParseFile(raw); err != nil {
		return File{}, false, fmt.Errorf("config: parse %s: %w", path, err)
	}
	return file, true, nil
}

// ParseFile reads the content of an elgo.yaml as strictly as ReadFile.
func ParseFile(raw []byte) (file File, err error) {
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	if err = decoder.Decode(&file); err != nil && !errors.Is(err, io.EOF) {
		return File{}, err
	}
	return file, nil
}

const fileHeader = "# elgo-lms configuration, written by the web installer.\n" +
	"# It holds secrets: keep it private (mode 0600). Environment variables\n" +
	"# override every value here.\n"

// StagedFile is a complete elgo.yaml, synced to disk next to its final path but
// not yet in place. Commit or Discard it.
type StagedFile struct {
	path string
	temp string
}

// EncodeFile marshals f into a structured YAML document with the standard
// elgo.yaml header using go.yaml.in/yaml/v3.
func EncodeFile(f File) ([]byte, error) {
	body, err := yaml.Marshal(f)
	if err != nil {
		return nil, fmt.Errorf("config: encode yaml: %w", err)
	}
	return append([]byte(fileHeader), body...), nil
}

// StageFile writes f to a private temporary file in the directory of path.
func StageFile(path string, f File) (*StagedFile, error) {
	data, err := EncodeFile(f)
	if err != nil {
		return nil, fmt.Errorf("config: encode %s: %w", path, err)
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".elgo.yaml.*.tmp")
	if err != nil {
		return nil, fmt.Errorf("config: create temporary file in %s: %w", dir, err)
	}
	staged := &StagedFile{path: path, temp: tmp.Name()}

	err = writeSynced(tmp, data)
	if closeErr := tmp.Close(); err == nil && closeErr != nil {
		err = fmt.Errorf("config: close %s: %w", staged.temp, closeErr)
	}
	if err != nil {
		return nil, errors.Join(err, staged.Discard())
	}
	return staged, nil
}

func writeSynced(f *os.File, data []byte) error {
	// CreateTemp already uses 0600; Chmod states it, whatever the umask.
	if err := f.Chmod(fileMode); err != nil {
		return fmt.Errorf("config: chmod %s: %w", f.Name(), err)
	}
	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("config: write %s: %w", f.Name(), err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("config: sync %s: %w", f.Name(), err)
	}
	return nil
}

// Commit moves the file into place and syncs its directory. It refuses to
// replace an existing elgo.yaml.
func (s *StagedFile) Commit() error {
	if _, err := os.Lstat(s.path); err == nil {
		return ErrConfigExists
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("config: stat %s: %w", s.path, err)
	}
	if err := os.Rename(s.temp, s.path); err != nil {
		return fmt.Errorf("config: rename into %s: %w", s.path, err)
	}
	return syncDir(filepath.Dir(s.path))
}

// Discard removes the temporary file. It is safe after Commit.
func (s *StagedFile) Discard() error {
	if err := os.Remove(s.temp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("config: remove %s: %w", s.temp, err)
	}
	return nil
}

// WriteFileAtomic writes f to path: a temporary file in the same directory,
// mode 0600 and synced, then renamed into place. Readers see either no file or
// the complete one.
func WriteFileAtomic(path string, f File) error {
	staged, err := StageFile(path, f)
	if err != nil {
		return err
	}
	if err = staged.Commit(); err != nil {
		return errors.Join(err, staged.Discard())
	}
	return nil
}

// syncDir makes a rename in dir durable. Windows cannot sync a directory and
// does not need to: NTFS journals the rename.
func syncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir) // #nosec G304 -- the directory of the config file
	if err != nil {
		return fmt.Errorf("config: open %s: %w", dir, err)
	}
	syncErr := d.Sync()
	closeErr := d.Close()
	if syncErr != nil {
		return fmt.Errorf("config: sync %s: %w", dir, syncErr)
	}
	if closeErr != nil {
		return fmt.Errorf("config: close %s: %w", dir, closeErr)
	}
	return nil
}
