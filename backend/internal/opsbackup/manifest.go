// Package opsbackup writes and reads the archives of `elgo-lms backup` and
// `elgo-lms restore`: the configuration, a description of the database with an
// optional dump, and the list of stored files, optionally with their content.
//
// An archive is a ZIP whose manifest.json names every other file with its size
// and SHA-256. That detects damage, not forgery: whoever can change a file can
// change the manifest as well, so only archives from a trusted place should be
// restored. Nothing in an archive is believed before it is checked all the same.
package opsbackup

import (
	"errors"
	"time"
)

const (
	// Format and SchemaVersion identify the archives of this package.
	Format        = "elgo-ops-backup"
	SchemaVersion = 1

	manifestPath        = "manifest.json"
	configPath          = "config/elgo.yaml"
	encryptedConfigPath = "config/elgo.yaml.enc"
	databasePath        = "database/metadata.json"
	dumpPath            = "database/dump.sql"
	storagePath         = "storage/manifest.json"
	objectsPrefix       = "storage/objects/"
)

// ConfigMode says how the archive holds elgo.yaml.
type ConfigMode string

const (
	// ConfigRedacted replaces every secret by a marker.
	ConfigRedacted ConfigMode = "redacted"
	// ConfigEncrypted seals the file with a passphrase.
	ConfigEncrypted ConfigMode = "encrypted"
	// ConfigPlain stores the file as it is, with its secrets.
	ConfigPlain ConfigMode = "plain"
)

// Valid reports whether m is one of the modes.
func (m ConfigMode) Valid() bool {
	return m == ConfigRedacted || m == ConfigEncrypted || m == ConfigPlain
}

func (m ConfigMode) path() string {
	if m == ConfigEncrypted {
		return encryptedConfigPath
	}
	return configPath
}

// Errors that callers and tests tell apart.
var (
	// ErrArchive marks an archive that is damaged, tampered with or none of ours.
	ErrArchive = errors.New("not a valid elgo-lms backup")
	// ErrPassphrase is returned for a missing or wrong passphrase.
	ErrPassphrase = errors.New("the passphrase is missing or wrong")
	// ErrExists is returned instead of replacing something without Force.
	ErrExists = errors.New("already exists")
)

// Manifest is manifest.json.
type Manifest struct {
	Format        string          `json:"format"`
	SchemaVersion int             `json:"schema_version"`
	CreatedAt     time.Time       `json:"created_at"`
	AppVersion    string          `json:"app_version"`
	ConfigMode    ConfigMode      `json:"config_mode"`
	Database      DatabaseSummary `json:"database"`
	Storage       StorageSummary  `json:"storage"`
	Files         []File          `json:"files"`
}

// DatabaseSummary describes the database at the time of the backup.
type DatabaseSummary struct {
	Dialect          string           `json:"dialect"`
	MigrationVersion int64            `json:"migration_version"`
	TableCounts      map[string]int64 `json:"table_counts"`
	DumpIncluded     bool             `json:"dump_included"`
	DumpFile         string           `json:"dump_file,omitempty"`
}

// StorageSummary describes the stored files at the time of the backup.
type StorageSummary struct {
	Driver        string `json:"driver"`
	ObjectCount   int    `json:"object_count"`
	TotalBytes    int64  `json:"total_bytes"`
	FilesIncluded bool   `json:"files_included"`
}

// File is a file of the archive.
type File struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// databaseMetadata is database/metadata.json.
type databaseMetadata struct {
	Dialect          string       `json:"dialect"`
	ServerVersion    string       `json:"server_version"`
	MigrationVersion int64        `json:"migration_version"`
	Tables           []tableCount `json:"tables"`
}

type tableCount struct {
	Name string `json:"name"`
	Rows int64  `json:"rows"`
}

// storageManifest is storage/manifest.json. Checksum says what sha256_or_etag
// of the objects is: "sha256", or "etag" for objects that were only listed.
type storageManifest struct {
	Driver   string          `json:"driver"`
	Checksum string          `json:"checksum"`
	Objects  []storageObject `json:"objects"`
}

type storageObject struct {
	Key          string    `json:"key"`
	Size         int64     `json:"size"`
	SHA256OrETag string    `json:"sha256_or_etag"`
	ModifiedAt   time.Time `json:"modified_at"`
	ContentType  string    `json:"content_type,omitempty"`
}
