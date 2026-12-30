package opsbackup

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	testPassphrase = "correct horse battery staple"
	testSecret     = "a-signing-secret-of-more-than-32-characters"
	configYAML     = `# comment that only the encrypted and plain modes keep
app:
  env: production
  port: 8080
  frontend_origin: https://lms.example.edu
database:
  url: postgres://elgo:db-password-1@127.0.0.1:5432/elgo?sslmode=disable
redis:
  addr: 127.0.0.1:6379
  password: redis-password-2
jwt:
  secret: jwt-secret-3-jwt-secret-3-jwt-secret-3
storage:
  driver: local
  local_dir: ./data/uploads
  signing_secret: signing-secret-4-signing-secret-4
  s3:
    access_key_id: AKIAEXAMPLE
    secret_access_key: s3-secret-5
`
)

var configSecrets = []string{"db-password-1", "redis-password-2", "jwt-secret-3", "signing-secret-4", "s3-secret-5"}

// testArchive writes an archive without a database, whose description is made
// up. Only TestBackupAndRestoreDatabase needs a real one.
func testArchive(t *testing.T, mode ConfigMode, store storage.Options, includeFiles bool) (name string, manifest Manifest) {
	t.Helper()
	options := BackupOptions{ConfigYAML: []byte(configYAML), ConfigMode: mode, Passphrase: testPassphrase}
	content, err := prepareConfig(options)
	if err != nil {
		t.Fatalf("prepareConfig: %v", err)
	}
	name = filepath.Join(t.TempDir(), "backup.zip")
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	w := newWriter(t.Context(), file, time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC))
	metadata := databaseMetadata{Dialect: dialect, ServerVersion: "18.4", MigrationVersion: 45, Tables: []tableCount{{Name: "users", Rows: 3}}}
	listing, listErr := listStorage(t.Context(), store, includeFiles, w)
	if err = errors.Join(w.add(mode.path(), content), w.addJSON(databasePath, metadata), listErr, w.addJSON(storagePath, listing)); err != nil {
		t.Fatalf("write the archive: %v", err)
	}
	manifest = Manifest{
		Format: Format, SchemaVersion: SchemaVersion, CreatedAt: w.now, AppVersion: "test", ConfigMode: mode,
		Database: DatabaseSummary{Dialect: dialect, MigrationVersion: 45, TableCounts: map[string]int64{"users": 3}},
		Storage:  StorageSummary{Driver: listing.Driver, ObjectCount: len(listing.Objects), FilesIncluded: includeFiles},
	}
	for _, object := range listing.Objects {
		manifest.Storage.TotalBytes += object.Size
	}
	if err = errors.Join(w.finish(manifest), file.Close()); err != nil {
		t.Fatalf("finish the archive: %v", err)
	}
	return name, manifest
}

func localStorage(t *testing.T, objects map[string]string) storage.Options {
	t.Helper()
	options := storage.Options{Driver: storage.DriverLocal, LocalDir: t.TempDir(), SigningSecret: testSecret}
	store, err := storage.NewLocal(options.LocalDir, options.SigningSecret)
	if err != nil {
		t.Fatal(err)
	}
	for key, content := range objects {
		if _, err = store.Put(t.Context(), key, strings.NewReader(content), int64(len(content)), "text/x-test"); err != nil {
			t.Fatal(err)
		}
	}
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	return options
}

// tree lists the files below dir with their content.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(name)
		found[strings.TrimPrefix(name, dir)] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestRoundTripRedacted(t *testing.T) {
	t.Parallel()
	name, manifest := testArchive(t, ConfigRedacted, localStorage(t, nil), false)
	raw := readFile(t, name)
	reader, err := zip.NewReader(strings.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range reader.File {
		content, readErr := readLimited(entry, 1<<20)
		if readErr != nil {
			t.Fatal(readErr)
		}
		for _, secret := range configSecrets {
			if bytes.Contains(content, []byte(secret)) {
				t.Errorf("%s contains %q", entry.Name, secret)
			}
		}
	}

	out := filepath.Join(t.TempDir(), "elgo.yaml")
	report, err := Restore(t.Context(), RestoreOptions{Input: name, ConfigOut: out})
	if err != nil || !report.Done || report.Manifest.Database.MigrationVersion != manifest.Database.MigrationVersion {
		t.Fatalf("Restore = %+v, %v", report, err)
	}
	if len(report.Warnings) != 1 || !strings.Contains(report.Warnings[0], Redacted) {
		t.Errorf("warnings = %q, want one about the markers", report.Warnings)
	}
	restored, found, err := config.ReadFile(out)
	if err != nil || !found {
		t.Fatalf("ReadFile: %t, %v", found, err)
	}
	if restored.Database.URL != "postgres://elgo:"+Redacted+"@127.0.0.1:5432/elgo?sslmode=disable" ||
		restored.Redis.Password != Redacted || restored.JWT.Secret != Redacted || restored.Storage.SigningSecret != Redacted ||
		restored.Storage.S3.SecretAccessKey != Redacted || restored.App.Port != 8080 || restored.Redis.Addr != "127.0.0.1:6379" {
		t.Errorf("restored = %+v", restored)
	}
	assertPrivate(t, out)
}

func assertPrivate(t *testing.T, name string) {
	t.Helper()
	info, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode of %s = %o, want 600", name, info.Mode().Perm())
	}
}

func TestRoundTripEncryptedAndPlain(t *testing.T) {
	t.Parallel()
	for _, mode := range []ConfigMode{ConfigEncrypted, ConfigPlain} {
		name, _ := testArchive(t, mode, localStorage(t, nil), false)
		if mode == ConfigEncrypted {
			for _, hidden := range append(configSecrets, testPassphrase, "lms.example.edu") {
				if strings.Contains(readFile(t, name), hidden) {
					t.Errorf("the encrypted archive contains %q", hidden)
				}
			}
			// Nobody needs the passphrase to check the rest.
			if report, err := Restore(t.Context(), RestoreOptions{Input: name}); err != nil || report.Done {
				t.Errorf("checking without a passphrase = %+v, %v", report, err)
			}
			for _, wrong := range []string{"", "correct horse battery stable"} {
				out := filepath.Join(t.TempDir(), "elgo.yaml")
				if _, err := Restore(t.Context(), RestoreOptions{Input: name, ConfigOut: out, Passphrase: wrong}); !errors.Is(err, ErrPassphrase) {
					t.Errorf("Restore with passphrase %q: %v", wrong, err)
				}
				if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("a file was written with passphrase %q", wrong)
				}
			}
		}
		out := filepath.Join(t.TempDir(), "elgo.yaml")
		report, err := Restore(t.Context(), RestoreOptions{Input: name, ConfigOut: out, Passphrase: testPassphrase})
		if err != nil || !report.Done || len(report.Warnings) != 0 {
			t.Fatalf("%s: Restore = %+v, %v", mode, report, err)
		}
		if got := readFile(t, out); got != configYAML {
			t.Errorf("%s: restored %q", mode, got)
		}
		assertPrivate(t, out)
	}
}

func TestEncryptionRejects(t *testing.T) {
	t.Parallel()
	if _, err := encryptConfig([]byte("x"), "short"); !errors.Is(err, ErrPassphrase) {
		t.Errorf("a short passphrase: %v", err)
	}
	first, err := encryptConfig([]byte(configYAML), testPassphrase)
	if err != nil {
		t.Fatal(err)
	}
	second, err := encryptConfig([]byte(configYAML), testPassphrase)
	if err != nil || bytes.Equal(first, second) {
		t.Errorf("encrypting twice gives the same result (%v)", err)
	}
	for name, change := range map[string]func(*sealedConfig){
		"ciphertext": func(s *sealedConfig) { s.Ciphertext[0] ^= 1 },
		"nonce":      func(s *sealedConfig) { s.Nonce[0] ^= 1 },
		"salt":       func(s *sealedConfig) { s.KDF.Salt[0] ^= 1 },
		"cost":       func(s *sealedConfig) { s.KDF.Time-- },
	} {
		if _, err = decryptConfig(resealed(t, first, change), testPassphrase); !errors.Is(err, ErrPassphrase) {
			t.Errorf("changed %s: %v", name, err)
		}
	}
	for name, change := range map[string]func(*sealedConfig){
		"endless derivation": func(s *sealedConfig) { s.KDF.Time = 1 << 30 },
		"huge memory":        func(s *sealedConfig) { s.KDF.MemoryKiB = 1 << 31 },
		"no threads":         func(s *sealedConfig) { s.KDF.Threads = 0 },
		"another cipher":     func(s *sealedConfig) { s.Cipher = "none" },
		"a short nonce":      func(s *sealedConfig) { s.Nonce = s.Nonce[:4] },
	} {
		if _, err = decryptConfig(resealed(t, first, change), testPassphrase); !errors.Is(err, ErrArchive) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func resealed(t *testing.T, encoded []byte, change func(*sealedConfig)) []byte {
	t.Helper()
	var sealed sealedConfig
	if err := json.Unmarshal(encoded, &sealed); err != nil {
		t.Fatal(err)
	}
	change(&sealed)
	raw, err := json.Marshal(sealed)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestRedactConnection(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":                              "",
		"postgres://u@h/db":             "postgres://u@h/db",
		"postgres://u:p%40ss@h:5432/db": "postgres://u:" + Redacted + "@h:5432/db",
		"postgres://h/db?password=p&sslmode=require": "postgres://h/db?password=" + Redacted + "&sslmode=require",
		"host=h user=u password=p dbname=db":         "host=h user=u password=" + Redacted + " dbname=db",
		`host=h password='a \' b' dbname=db`:         "host=h password=" + Redacted + " dbname=db",
		"postgres://u:p%zz@h/db":                     Redacted,
		"https://minio.example.test:9000":            "https://minio.example.test:9000",
	} {
		if got := redactConnection(in); got != want {
			t.Errorf("redactConnection(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestToolConnectionKeepsThePasswordOutOfTheArguments(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"postgres://u:p%40ss@h:5432/db?sslmode=disable&pool_max_conns=4": "postgres://u@h:5432/db?sslmode=disable",
		"postgres://u@h/db?password=p%40ss":                              "postgres://u@h/db",
		"host=h user=u password=p@ss dbname=db sslmode=disable":          "host=h user=u  dbname=db sslmode=disable",
	} {
		connection, password := toolConnection(in)
		if connection != want || password != "p@ss" {
			t.Errorf("toolConnection(%q) = %q, %q, want %q", in, connection, password, want)
		}
	}
}

func TestLocalStorageRoundTrip(t *testing.T) {
	t.Parallel()
	objects := map[string]string{"courses/a/file.txt": "one", "avatars/b.png": strings.Repeat("two", 50_000), "empty": ""}
	source := localStorage(t, objects)
	name, manifest := testArchive(t, ConfigRedacted, source, true)
	if manifest.Storage.ObjectCount != 3 || manifest.Storage.TotalBytes != 150_003 {
		t.Errorf("storage = %+v", manifest.Storage)
	}

	dir := filepath.Join(t.TempDir(), "restored")
	if _, err := Restore(t.Context(), RestoreOptions{Input: name, StorageDir: dir}); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	// The content types lie next to the files, so the whole directory is equal.
	want, got := tree(t, source.LocalDir), tree(t, dir)
	if len(got) != 2*len(objects) || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("restored %d files, want %d", len(got), len(want))
	}

	if err := os.WriteFile(filepath.Join(dir, "empty"), []byte("newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(t.Context(), RestoreOptions{Input: name, StorageDir: dir}); !errors.Is(err, ErrExists) {
		t.Errorf("Restore over existing files: %v", err)
	}
	if readFile(t, filepath.Join(dir, "empty")) != "newer" {
		t.Error("a file was replaced without Force")
	}
	if _, err := Restore(t.Context(), RestoreOptions{Input: name, StorageDir: dir, Force: true}); err != nil {
		t.Fatalf("Restore with Force: %v", err)
	}
	if fmt.Sprint(tree(t, dir)) != fmt.Sprint(want) {
		t.Error("Force did not bring the files back")
	}
}

func TestLocalStorageIsListedWithChecksums(t *testing.T) {
	t.Parallel()
	store := localStorage(t, map[string]string{"b/two": "2", "a/one": "1"})
	w := newWriter(t.Context(), io.Discard, time.Now())
	listing, err := listStorage(t.Context(), store, false, w)
	if err != nil || listing.Driver != "local" || listing.Checksum != "sha256" || len(listing.Objects) != 2 || len(w.files) != 0 {
		t.Fatalf("listStorage = %+v, %v", listing, err)
	}
	sum := sha256.Sum256([]byte("1"))
	if first := listing.Objects[0]; first.Key != "a/one" || first.Size != 1 || first.SHA256OrETag != hex.EncodeToString(sum[:]) ||
		first.ModifiedAt.IsZero() || first.ContentType != "text/x-test" {
		t.Errorf("first object = %+v", first)
	}
	name, _ := testArchive(t, ConfigRedacted, store, false)
	if _, err = Restore(t.Context(), RestoreOptions{Input: name, StorageDir: t.TempDir()}); err == nil {
		t.Error("files were restored from an archive without them")
	}

	missing := storage.Options{Driver: storage.DriverLocal, LocalDir: filepath.Join(t.TempDir(), "none"), SigningSecret: testSecret}
	if listing, err = listStorage(t.Context(), missing, false, w); err != nil || len(listing.Objects) != 0 {
		t.Errorf("a missing directory = %+v, %v", listing, err)
	}
	if _, err = os.Stat(missing.LocalDir); !errors.Is(err, fs.ErrNotExist) {
		t.Error("listing created the directory")
	}
}

func TestS3StorageIsListedWithETags(t *testing.T) {
	t.Parallel()
	page := func(token, next, key, etag string, size int) string {
		truncated := next != ""
		return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><ListBucketResult><Name>media</Name><Prefix>elgo/</Prefix>
			<ContinuationToken>%s</ContinuationToken><NextContinuationToken>%s</NextContinuationToken><IsTruncated>%t</IsTruncated>
			<Contents><Key>elgo/%s</Key><LastModified>2026-12-01T10:00:00.000Z</LastModified><ETag>&quot;%s&quot;</ETag><Size>%d</Size></Contents>
			</ListBucketResult>`, token, next, truncated, key, etag, size)
	}
	var unexpected []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.Method != http.MethodGet || strings.Trim(r.URL.Path, "/") != "media" || query.Get("prefix") != "elgo/" {
			unexpected = append(unexpected, r.Method+" "+r.URL.String())
			w.WriteHeader(http.StatusTeapot)
			return
		}
		body := page("", "two", "courses/a.pdf", "etag-1", 10)
		if query.Get("continuation-token") == "two" {
			body = page("two", "", "courses/b.pdf", "etag-2-3", 20)
		}
		w.Header().Set("Content-Type", "application/xml")
		if _, err := io.WriteString(w, body); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)

	options := storage.Options{Driver: storage.DriverS3, S3: storage.S3Options{
		Endpoint: server.URL, Region: "us-east-1", Bucket: "media", Prefix: "elgo",
		AccessKeyID: "AKIAEXAMPLE", SecretAccessKey: "secret", ForcePathStyle: true,
	}}
	name, manifest := testArchive(t, ConfigRedacted, options, false)
	if len(unexpected) > 0 {
		t.Errorf("the bucket was asked for more than its list: %v", unexpected)
	}
	if manifest.Storage != (StorageSummary{Driver: "s3", ObjectCount: 2, TotalBytes: 30}) {
		t.Errorf("storage = %+v", manifest.Storage)
	}
	a, err := openArchive(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := a.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	var listing storageManifest
	if err = readJSON(t.Context(), a, storagePath, &listing); err != nil {
		t.Fatal(err)
	}
	if listing.Checksum != "etag" || listing.Objects[0].Key != "courses/a.pdf" || listing.Objects[0].SHA256OrETag != "etag-1" ||
		listing.Objects[1].SHA256OrETag != "etag-2-3" || listing.Objects[1].Size != 20 {
		t.Errorf("listing = %+v", listing)
	}
	if _, err = Backup(t.Context(), BackupOptions{
		Output: filepath.Join(t.TempDir(), "b.zip"), ConfigYAML: []byte(configYAML), ConfigMode: ConfigRedacted, Storage: options, IncludeStorage: true,
	}); err == nil || !strings.Contains(err.Error(), "local storage") {
		t.Errorf("including the files of a bucket: %v", err)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	name, _ := testArchive(t, ConfigEncrypted, localStorage(t, map[string]string{"a/one": "1"}), true)
	dir := t.TempDir()
	options := RestoreOptions{
		Input: name, DryRun: true, Passphrase: testPassphrase,
		ConfigOut: filepath.Join(dir, "elgo.yaml"), StorageDir: filepath.Join(dir, "uploads"),
	}
	report, err := Restore(t.Context(), options)
	if err != nil || report.Done || len(report.Actions) != 2 {
		t.Fatalf("dry run = %+v, %v", report, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Errorf("the dry run left %v, %v", entries, err)
	}

	// It also finds what would stop the real run.
	if err = os.WriteFile(options.ConfigOut, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, dryRun := range []bool{true, false} {
		options.DryRun = dryRun
		if report, err = Restore(t.Context(), options); !errors.Is(err, ErrExists) || report.Done || report.Manifest.Format == "" {
			t.Errorf("dry run %t over an existing file = %+v, %v", dryRun, report, err)
		}
	}
	if len(tree(t, dir)) != 1 || readFile(t, options.ConfigOut) != "mine" {
		t.Error("something was changed although a target was blocked")
	}
	options.Force = true
	if _, err = Restore(t.Context(), options); err != nil || readFile(t, options.ConfigOut) != configYAML {
		t.Errorf("Restore with Force: %v", err)
	}
	assertPrivate(t, options.ConfigOut)
}

// ---- hostile archives ----

type zipEntry struct {
	name    string
	content []byte
	mode    fs.FileMode
}

// rebuild copies an archive, letting change add to, remove from and alter it.
func rebuild(t *testing.T, name string, change func([]zipEntry) []zipEntry) string {
	t.Helper()
	reader, err := zip.OpenReader(name)
	if err != nil {
		t.Fatal(err)
	}
	var entries []zipEntry
	for _, f := range reader.File {
		content, readErr := readLimited(f, 1<<20)
		if readErr != nil {
			t.Fatal(readErr)
		}
		entries = append(entries, zipEntry{name: f.Name, content: content, mode: 0o600})
	}
	if err = reader.Close(); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "changed.zip")
	file, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(file)
	for _, entry := range change(entries) {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		header.SetMode(entry.mode)
		part, createErr := w.CreateHeader(header)
		if createErr != nil {
			t.Fatal(createErr)
		}
		if _, err = part.Write(entry.content); err != nil {
			t.Fatal(err)
		}
	}
	if err = errors.Join(w.Close(), file.Close()); err != nil {
		t.Fatal(err)
	}
	return out
}

// edit changes the content of one file; the manifest stays as it is.
func edit(name string, change func(string) string) func([]zipEntry) []zipEntry {
	return func(entries []zipEntry) []zipEntry {
		for i := range entries {
			if entries[i].name == name {
				entries[i].content = []byte(change(string(entries[i].content)))
			}
		}
		return entries
	}
}

// smuggle adds a file and lists it in the manifest, with a correct checksum.
func smuggle(entry zipEntry) func([]zipEntry) []zipEntry {
	return func(entries []zipEntry) []zipEntry {
		for i := range entries {
			if entries[i].name != manifestPath {
				continue
			}
			var manifest Manifest
			if err := json.Unmarshal(entries[i].content, &manifest); err != nil {
				panic(err)
			}
			sum := sha256.Sum256(entry.content)
			manifest.Files = append(manifest.Files, File{Path: entry.name, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(entry.content))})
			raw, err := json.Marshal(manifest)
			if err != nil {
				panic(err)
			}
			entries[i].content = raw
		}
		return append(entries, entry)
	}
}

func TestRestoreRefusesChangedArchives(t *testing.T) {
	t.Parallel()
	name, _ := testArchive(t, ConfigPlain, localStorage(t, map[string]string{"a/one": "1234"}), true)
	replace := func(from, to string) func(string) string {
		return func(s string) string {
			if !strings.Contains(s, from) {
				t.Errorf("%q is not in %q", from, s)
			}
			return strings.Replace(s, from, to, 1)
		}
	}
	extra := func(name string, mode fs.FileMode) func([]zipEntry) []zipEntry {
		return smuggle(zipEntry{name: name, content: []byte("evil"), mode: mode})
	}
	for label, change := range map[string]func([]zipEntry) []zipEntry{
		"a changed configuration": edit(configPath, replace("port: 8080", "port: 8081")),
		"a changed stored file":   edit(objectsPrefix+"a/one", replace("1", "2")),
		"a longer stored file":    edit(objectsPrefix+"a/one", replace("1", "11")),
		"a changed list of files": edit(storagePath, replace("a/one", "b/one")),
		"a changed description":   edit(databasePath, replace("users", "admin")),
		"another format":          edit(manifestPath, replace(Format, "other")),
		"a newer schema":          edit(manifestPath, replace(`"schema_version": 1`, `"schema_version": 2`)),
		"an unknown setting":      edit(manifestPath, replace(`"app_version"`, `"extra": 1, "app_version"`)),
		"no manifest": func(entries []zipEntry) []zipEntry {
			return entries[:len(entries)-1]
		},
		"a missing file": func(entries []zipEntry) []zipEntry { return entries[1:] },
		"an unlisted file": func(entries []zipEntry) []zipEntry {
			return append(entries, zipEntry{name: objectsPrefix + "a/two", content: []byte("x"), mode: 0o600})
		},
		"a file twice":            func(entries []zipEntry) []zipEntry { return append(entries, entries[0]) },
		"a listed file elsewhere": extra("etc/passwd", 0o600),
		"an unlisted object":      extra(objectsPrefix+"a/two", 0o600),
		"a parent directory":      extra("../evil", 0o600),
		"a hidden parent":         extra(objectsPrefix+"a/../../../evil", 0o600),
		"an absolute path":        extra("/etc/evil", 0o600),
		"a drive letter":          extra("C:/evil", 0o600),
		"a backslash":             extra(objectsPrefix+`..\evil`, 0o600),
		"a NUL":                   extra(objectsPrefix+"a\x00b", 0o600),
		"a doubled slash":         extra(objectsPrefix+"/evil", 0o600),
		"a symbolic link":         extra(objectsPrefix+"link", 0o777|fs.ModeSymlink),
		"a directory":             extra(objectsPrefix+"dir", 0o755|fs.ModeDir),
	} {
		dir := t.TempDir()
		changed := rebuild(t, name, change)
		_, err := Restore(t.Context(), RestoreOptions{
			Input: changed, ConfigOut: filepath.Join(dir, "elgo.yaml"), StorageDir: filepath.Join(dir, "uploads"), Force: true,
		})
		if !errors.Is(err, ErrArchive) {
			t.Errorf("%s: %v, want ErrArchive", label, err)
		}
		if left := tree(t, dir); len(left) != 0 {
			t.Errorf("%s: %v was written", label, left)
		}
	}

	garbage := filepath.Join(t.TempDir(), "garbage.zip")
	if err := os.WriteFile(garbage, []byte("not a zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(t.Context(), RestoreOptions{Input: garbage}); !errors.Is(err, ErrArchive) {
		t.Errorf("garbage: %v", err)
	}
}

func TestArchiveLimits(t *testing.T) {
	t.Parallel()
	bomb := func(sizes ...uint64) []*zip.File {
		files := make([]*zip.File, len(sizes))
		for i, size := range sizes {
			files[i] = &zip.File{FileHeader: zip.FileHeader{Name: fmt.Sprintf("f%d", i), Method: zip.Deflate, UncompressedSize64: size}}
			files[i].SetMode(0o600)
		}
		return files
	}
	for label, files := range map[string][]*zip.File{
		"a huge file":            bomb(uint64(maxTotalBytes) + 1),
		"a size that overflows":  bomb(1 << 63),
		"files huge together":    bomb(uint64(maxTotalBytes), 1),
		"a suspicious expansion": bomb(uint64(expansionAllowance) + 1<<20),
	} {
		a := &archive{entries: map[string]*zip.File{}}
		if err := a.index(files, 1024); !errors.Is(err, ErrArchive) {
			t.Errorf("%s: %v", label, err)
		}
	}
	a := &archive{entries: map[string]*zip.File{}}
	if err := a.index(bomb(5<<20), 1024); err != nil {
		t.Errorf("a compressible file: %v", err)
	}
}

func TestBackupNeverReplacesAFile(t *testing.T) {
	t.Parallel()
	out := filepath.Join(t.TempDir(), "backup.zip")
	if err := os.WriteFile(out, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Backup(t.Context(), BackupOptions{Output: out, ConfigYAML: []byte(configYAML), ConfigMode: ConfigRedacted, Storage: localStorage(t, nil)})
	if !errors.Is(err, ErrExists) || readFile(t, out) != "mine" {
		t.Errorf("Backup over a file: %v", err)
	}
}

func TestFailedBackupLeavesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	_, err := Backup(t.Context(), BackupOptions{
		Output: filepath.Join(dir, "backup.zip"), ConfigYAML: []byte(configYAML), ConfigMode: ConfigRedacted, Storage: localStorage(t, nil),
		DatabaseURL: "postgres://elgo:db-password-1@127.0.0.1:1/none?connect_timeout=2",
	})
	if err == nil || strings.Contains(err.Error(), "db-password-1") {
		t.Errorf("Backup without a database: %v", err)
	}
	if left := tree(t, dir); len(left) != 0 {
		t.Errorf("%v was left behind", left)
	}
}

// ---- with PostgreSQL ----

// testDatabase creates an empty database next to the test database.
func testDatabase(t *testing.T) string {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	cfg, err := pgx.ParseConfig(base)
	if err != nil {
		t.Fatal("TEST_DATABASE_URL is malformed")
	}
	admin, err := pgx.ConnectConfig(t.Context(), cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	name := "elgo_opsbackup_" + strings.ReplaceAll(uuid.NewString(), "-", "") + "_test"
	if _, err = admin.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, dropErr := admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); dropErr != nil {
			t.Errorf("drop database: %v", dropErr)
		}
		if closeErr := admin.Close(ctx); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if !strings.Contains(base, "/"+cfg.Database) {
		t.Fatal("TEST_DATABASE_URL does not name its database in the path")
	}
	return strings.Replace(base, "/"+cfg.Database, "/"+name, 1)
}

func execSQL(t *testing.T, databaseURL, sql string) {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
	if err = conn.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationBackupAndRestoreDatabase(t *testing.T) {
	t.Parallel()
	source := testDatabase(t)
	execSQL(t, source, `
		CREATE TABLE goose_db_version (id INT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY, version_id BIGINT NOT NULL, is_applied BOOLEAN NOT NULL);
		INSERT INTO goose_db_version (version_id, is_applied) VALUES (0, TRUE), (43, TRUE), (44, TRUE), (45, TRUE), (45, FALSE);
		CREATE TABLE "odd Name" (id INT PRIMARY KEY, note TEXT NOT NULL);
		INSERT INTO "odd Name" SELECT n, E'it''s\n\\. ünï' || n FROM generate_series(1, 250) n;`)

	options := BackupOptions{
		Output: filepath.Join(t.TempDir(), "backup.zip"), ConfigYAML: []byte(configYAML), ConfigMode: ConfigRedacted, DatabaseURL: source,
		Storage: localStorage(t, map[string]string{"a/one": "1"}), IncludeStorage: true, AppVersion: "v9",
	}
	manifest, err := Backup(t.Context(), options)
	if err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if manifest.Database.MigrationVersion != 44 || manifest.Database.TableCounts["odd Name"] != 250 ||
		len(manifest.Database.TableCounts) != 2 || manifest.Database.DumpIncluded || manifest.AppVersion != "v9" {
		t.Errorf("database = %+v", manifest.Database)
	}
	assertPrivate(t, options.Output)
	if report, checkErr := Restore(t.Context(), RestoreOptions{Input: options.Output}); checkErr != nil || len(report.Actions) != 0 {
		t.Errorf("checking = %+v, %v", report, checkErr)
	}

	for _, tool := range []string{"pg_dump", "psql"} {
		if _, err = exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	options.Output, options.IncludeDump = filepath.Join(t.TempDir(), "full.zip"), true
	if manifest, err = Backup(t.Context(), options); err != nil {
		t.Fatalf("Backup with a dump: %v", err)
	}
	if !manifest.Database.DumpIncluded || manifest.Database.DumpFile != dumpPath {
		t.Errorf("database = %+v", manifest.Database)
	}

	target := testDatabase(t)
	restore := RestoreOptions{Input: options.Output, RestoreDB: true, DatabaseURL: target, DryRun: true}
	if report, dryErr := Restore(t.Context(), restore); dryErr != nil || report.Done || len(report.Actions) != 1 {
		t.Fatalf("dry run = %+v, %v", report, dryErr)
	}
	if err = checkEmpty(t.Context(), target); err != nil {
		t.Errorf("the dry run changed the database: %v", err)
	}
	restore.DryRun = false
	if _, err = Restore(t.Context(), restore); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	view, err := openSnapshot(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := view.metadata(t.Context())
	if err = errors.Join(err, view.Close(t.Context())); err != nil {
		t.Fatal(err)
	}
	if restored.MigrationVersion != 44 || fmt.Sprint(restored.Tables) != fmt.Sprint([]tableCount{{"goose_db_version", 5}, {"odd Name", 250}}) {
		t.Errorf("restored = %+v", restored)
	}
	// Never over existing tables, not even by force.
	restore.Force = true
	if _, err = Restore(t.Context(), restore); !errors.Is(err, ErrExists) {
		t.Errorf("Restore into a filled database: %v", err)
	}
	restore.DatabaseURL = ""
	if _, err = Restore(t.Context(), restore); err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Errorf("Restore without a database: %v", err)
	}
}

func TestFilterDumpForServer(t *testing.T) {
	t.Parallel()
	const sampleDump = "--\n" +
		"-- PostgreSQL database dump\n" +
		"--\n" +
		"\\restrict deadbeef\n" +
		"\n" +
		"-- Dumped from database version 16.4\n" +
		"-- Dumped by pg_dump version 17.2\n" +
		"\n" +
		"SET statement_timeout = 0;\n" +
		"SET lock_timeout = 0;\n" +
		"SET idle_in_transaction_session_timeout = 0;\n" +
		"SET transaction_timeout = 0;\n" +
		"SET client_encoding = 'UTF8';\n" +
		"SELECT pg_catalog.set_config('search_path', '', false);\n" +
		"\n" +
		"CREATE TABLE public.notes (id integer NOT NULL, body text NOT NULL);\n" +
		"COPY public.notes (id, body) FROM stdin;\n" +
		"1\tSET statement_timeout = 0;\n" +
		"2\tSET transaction_timeout = 0;\n" +
		"SET transaction_timeout = 0;\n" +
		"\\.\n" +
		"INSERT INTO public.notes VALUES (3, 'keep me');\n"

	const wantFiltered = "--\n" +
		"-- PostgreSQL database dump\n" +
		"--\n" +
		"\\restrict deadbeef\n" +
		"\n" +
		"-- Dumped from database version 16.4\n" +
		"-- Dumped by pg_dump version 17.2\n" +
		"\n" +
		"SET statement_timeout = 0;\n" +
		"SET lock_timeout = 0;\n" +
		"SET idle_in_transaction_session_timeout = 0;\n" +
		"SET client_encoding = 'UTF8';\n" +
		"SELECT pg_catalog.set_config('search_path', '', false);\n" +
		"\n" +
		"CREATE TABLE public.notes (id integer NOT NULL, body text NOT NULL);\n" +
		"COPY public.notes (id, body) FROM stdin;\n" +
		"1\tSET statement_timeout = 0;\n" +
		"2\tSET transaction_timeout = 0;\n" +
		"SET transaction_timeout = 0;\n" +
		"\\.\n" +
		"INSERT INTO public.notes VALUES (3, 'keep me');\n"

	t.Run("filters header transaction_timeout on PostgreSQL < 17", func(t *testing.T) {
		t.Parallel()
		for _, version := range []int{150008, 160000, 160004, 169999} {
			got, err := io.ReadAll(filterDumpForServer(strings.NewReader(sampleDump), version))
			if err != nil {
				t.Fatalf("version %d: %v", version, err)
			}
			if string(got) != wantFiltered {
				t.Errorf("version %d:\ngot:\n%s\nwant:\n%s", version, got, wantFiltered)
			}
		}
	})

	t.Run("leaves dump untouched on PostgreSQL >= 17", func(t *testing.T) {
		t.Parallel()
		for _, version := range []int{170000, 170002, 180000} {
			src := strings.NewReader(sampleDump)
			filtered := filterDumpForServer(src, version)
			if filtered != src {
				t.Errorf("version %d: expected original reader to be returned without wrapping", version)
			}
			got, err := io.ReadAll(filtered)
			if err != nil {
				t.Fatalf("version %d: %v", version, err)
			}
			if string(got) != sampleDump {
				t.Errorf("version %d modified dump", version)
			}
		}
	})

	t.Run("handles CRLF, small read chunks, and no trailing newline", func(t *testing.T) {
		t.Parallel()
		input := "SET statement_timeout = 0;\r\nSET transaction_timeout = 0;\r\nCREATE TABLE t (id int);"
		want := "SET statement_timeout = 0;\r\nCREATE TABLE t (id int);"
		reader := filterDumpForServer(strings.NewReader(input), 160004)
		var out bytes.Buffer
		chunk := make([]byte, 5)
		for {
			n, err := reader.Read(chunk)
			if n > 0 {
				out.Write(chunk[:n])
			}
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
		}
		if out.String() != want {
			t.Errorf("got %q, want %q", out.String(), want)
		}
	})

	t.Run("does not alter ordinary SQL without header", func(t *testing.T) {
		t.Parallel()
		plain := "CREATE TABLE t (id int);\nINSERT INTO t VALUES (1);\n"
		got, err := io.ReadAll(filterDumpForServer(strings.NewReader(plain), 160004))
		if err != nil {
			t.Fatalf("ReadAll: %v", err)
		}
		if string(got) != plain {
			t.Errorf("got %q, want %q", got, plain)
		}
	})
}
