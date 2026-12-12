package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

const (
	// ConfigPathEnv names the variable that points at elgo.yaml.
	ConfigPathEnv = "ELGO_CONFIG_PATH"
	// DefaultConfigPath is elgo.yaml in the working directory of the server.
	DefaultConfigPath = "elgo.yaml"
	// SetupTokenEnv fixes the setup token instead of a random one.
	SetupTokenEnv = "ELGO_SETUP_TOKEN" // #nosec G101 -- a variable name, not a credential

	defaultRedisAddr = "127.0.0.1:6379"
	defaultRedisPort = "6379"
)

// Mode says whether the server is installed.
type Mode string

const (
	// ModeLive serves the application.
	ModeLive Mode = "live"
	// ModeSetup serves only the web installer.
	ModeSetup Mode = "setup"
)

// Source says where the configuration comes from.
type Source struct {
	// EnvFiles are .env files; the first that exists is read.
	EnvFiles []string
	// ConfigPath replaces ELGO_CONFIG_PATH and DefaultConfigPath.
	ConfigPath string
	// LookupEnv replaces os.LookupEnv, so that tests need not change the
	// environment of the process.
	LookupEnv func(key string) (string, bool)
}

// Environment is the configuration of the server, layered: the process
// environment overrides the .env file, which overrides elgo.yaml, which
// overrides the defaults (12-factor).
type Environment struct {
	configPath string
	hasFile    bool
	fileValues map[string]string
	env        func(key string) (string, bool)
}

// ReadEnvironment reads the .env file and elgo.yaml of src. Missing files are
// not an error.
func ReadEnvironment(src Source) (Environment, error) {
	lookupEnv := src.LookupEnv
	if lookupEnv == nil {
		lookupEnv = os.LookupEnv
	}
	envFile, err := readFirstEnvFile(src.EnvFiles)
	if err != nil {
		return Environment{}, err
	}
	env := func(key string) (string, bool) {
		if v, ok := lookupEnv(key); ok {
			return v, true
		}
		v, ok := envFile[key]
		return v, ok
	}

	path := src.ConfigPath
	if path == "" {
		if v, ok := env(ConfigPathEnv); ok && strings.TrimSpace(v) != "" {
			path = strings.TrimSpace(v)
		} else {
			path = DefaultConfigPath
		}
	}
	file, found, err := ReadFile(path)
	if err != nil {
		return Environment{}, err
	}
	return Environment{configPath: path, hasFile: found, fileValues: file.values(), env: env}, nil
}

func readFirstEnvFile(paths []string) (map[string]string, error) {
	for _, path := range paths {
		values, err := godotenv.Read(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("config: read %s: %w", path, err)
		}
		return values, nil
	}
	return map[string]string{}, nil
}

// ConfigPath is where elgo.yaml is read from and written to.
func (e Environment) ConfigPath() string { return e.configPath }

// HasConfigFile reports whether elgo.yaml exists.
func (e Environment) HasConfigFile() bool { return e.hasFile }

// Mode is Live when elgo.yaml exists or the environment sets DATABASE_URL,
// Redis (REDIS_URL or REDIS_ADDR) and JWT_SECRET, as a development .env and
// every test environment do. Otherwise the server waits for the installer.
func (e Environment) Mode() Mode {
	if e.hasFile {
		return ModeLive
	}
	if e.EnvSet("DATABASE_URL") && e.EnvRedisSet() && e.EnvSet("JWT_SECRET") {
		return ModeLive
	}
	return ModeSetup
}

// EnvSet reports whether the environment (or .env file), not elgo.yaml, sets
// key to a non-blank value.
func (e Environment) EnvSet(key string) bool {
	v, ok := e.env(key)
	return ok && strings.TrimSpace(v) != ""
}

// EnvRedisSet reports whether the environment chooses a Redis server.
func (e Environment) EnvRedisSet() bool {
	return e.EnvSet("REDIS_URL") || e.EnvSet("REDIS_ADDR")
}

// EnvDatabaseURL is DATABASE_URL of the environment, without elgo.yaml.
func (e Environment) EnvDatabaseURL() (string, bool) {
	if !e.EnvSet("DATABASE_URL") {
		return "", false
	}
	v, _ := e.env("DATABASE_URL")
	return strings.TrimSpace(v), true
}

// EnvRedis is the Redis server of the environment, without elgo.yaml.
func (e Environment) EnvRedis() (Redis, bool, error) {
	if !e.EnvRedisSet() {
		return Redis{}, false, nil
	}
	r := &reader{lookup: e.env}
	redis := r.redis()
	if err := r.err(); err != nil {
		return Redis{}, true, err
	}
	return redis, true, nil
}

// Server returns the settings of the HTTP server, which Setup Mode also needs.
func (e Environment) Server() (Server, error) {
	srv, err := parseServer(e.lookup)
	if err != nil {
		return Server{}, err
	}
	// Never from elgo.yaml: the file is written once the token is useless.
	if v, ok := e.env(SetupTokenEnv); ok {
		srv.SetupToken = strings.TrimSpace(v)
	}
	return srv, nil
}

// Config returns the complete configuration of Live Mode.
func (e Environment) Config() (Config, error) {
	return parse(e.lookup)
}

// WithFile returns the environment as it will be once f is saved as elgo.yaml,
// so that the installer starts Live Mode with what the next start reads.
func (e Environment) WithFile(f File) Environment {
	e.hasFile = true
	e.fileValues = f.values()
	return e
}

func (e Environment) lookup(key string) (string, bool) {
	if v, ok := e.env(key); ok && v != "" {
		return v, true
	}
	v, ok := e.fileValues[key]
	return v, ok
}

// Redis is a Redis server.
type Redis struct {
	Addr     string
	Password string
	DB       int
}

// ParseRedisURL reads redis://[:password@]host[:port][/db]. Errors never
// contain the address, which may hold a password.
func ParseRedisURL(raw string) (Redis, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return Redis{}, errors.New("must be a URL such as redis://127.0.0.1:6379/0")
	}
	switch {
	case u.Scheme == "rediss":
		return Redis{}, errors.New("TLS (rediss://) is not supported yet")
	case u.Scheme != "redis" || u.Host == "" || u.Opaque != "":
		return Redis{}, errors.New("must be a URL such as redis://127.0.0.1:6379/0")
	case u.RawQuery != "" || u.Fragment != "":
		return Redis{}, errors.New("must not have query parameters")
	}

	redis := Redis{Addr: u.Host}
	if u.Port() == "" {
		redis.Addr = net.JoinHostPort(u.Hostname(), defaultRedisPort)
	}
	if u.User != nil {
		if name := u.User.Username(); name != "" && name != "default" {
			return Redis{}, errors.New("must not name a user other than default")
		}
		redis.Password, _ = u.User.Password()
	}
	if db := strings.TrimPrefix(u.Path, "/"); db != "" {
		n, convErr := strconv.Atoi(db)
		if convErr != nil || n < 0 {
			return Redis{}, errors.New("must end in a database number such as /0")
		}
		redis.DB = n
	}
	return redis, nil
}
