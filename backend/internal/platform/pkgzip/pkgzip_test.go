package pkgzip_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip/pkgziptest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

type entry = pkgziptest.Entry

func open(raw []byte, limits pkgzip.Limits) (*pkgzip.Archive, error) {
	return pkgzip.Open(bytes.NewReader(raw), int64(len(raw)), limits)
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) || invalid.Code != code {
		t.Fatalf("err = %v, want code %s", err, code)
	}
	if invalid.Fields[pkgzip.Field] == "" {
		t.Errorf("err = %v, want a reason on field %q", err, pkgzip.Field)
	}
}

func TestOpenRejectsUnsafeArchives(t *testing.T) {
	t.Parallel()
	limits := pkgzip.DefaultLimits(25 << 20)
	page := entry{Name: "index.html", Body: "<p>ok</p>"}
	many := make([]entry, limits.MaxEntries+1)
	for i := range many {
		many[i] = entry{Name: "p/" + strings.Repeat("a", i%50+1) + "/" + uuid.NewString() + ".html"}
	}
	tests := []struct {
		name    string
		entries []entry
		code    string
	}{
		{"parent folder", []entry{page, {Name: "../evil.html"}}, pkgzip.CodeUnsafePath},
		{"parent folder inside", []entry{page, {Name: "a/../../evil.html"}}, pkgzip.CodeUnsafePath},
		{"parent folder that stays inside", []entry{page, {Name: "a/../b.html"}}, pkgzip.CodeUnsafePath},
		{"absolute", []entry{page, {Name: "/etc/passwd"}}, pkgzip.CodeUnsafePath},
		{"backslash", []entry{page, {Name: `a\b.html`}}, pkgzip.CodeUnsafePath},
		{"backslash traversal", []entry{page, {Name: `..\..\evil.html`}}, pkgzip.CodeUnsafePath},
		{"drive letter", []entry{page, {Name: "C:/evil.html"}}, pkgzip.CodeUnsafePath},
		{"control character", []entry{page, {Name: "a\x00.html"}}, pkgzip.CodeUnsafePath},
		{"not UTF-8", []entry{page, {Name: "caf\xe9.html"}}, pkgzip.CodeUnsafePath},
		{"overlong", []entry{page, {Name: strings.Repeat("a", 500) + ".html"}}, pkgzip.CodeUnsafePath},
		{"too deep", []entry{page, {Name: strings.Repeat("a/", 40) + "b.html"}}, pkgzip.CodeUnsafePath},
		{"unsafe path in clutter", []entry{page, {Name: "__MACOSX/../../x"}}, pkgzip.CodeUnsafePath},
		{"symbolic link", []entry{page, {Name: "link.html", Body: "/etc/passwd", Mode: fs.ModeSymlink | 0o777}}, pkgzip.CodeUnsafeEntry},
		{"named pipe", []entry{page, {Name: "pipe.html", Mode: fs.ModeNamedPipe | 0o644}}, pkgzip.CodeUnsafeEntry},
		{"php", []entry{page, {Name: "shell.php", Body: "<?php"}}, pkgzip.CodeForbiddenFile},
		{"upper case jsp", []entry{page, {Name: "a/SHELL.JSP"}}, pkgzip.CodeForbiddenFile},
		{"htaccess", []entry{page, {Name: "a/.htaccess"}}, pkgzip.CodeForbiddenFile},
		{"windows program", []entry{page, {Name: "setup.exe"}}, pkgzip.CodeForbiddenFile},
		{"same file twice", []entry{page, page}, pkgzip.CodeInvalidZip},
		{"too many files", many, pkgzip.CodeTooManyFiles},
		{"nothing", nil, pkgzip.CodeInvalidZip},
		{"folders only", []entry{{Name: "a/", Mode: fs.ModeDir | 0o755}}, pkgzip.CodeInvalidZip},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := open(pkgziptest.Zip(t, tt.entries...), limits)
			wantCode(t, err, tt.code)
		})
	}
}

func TestOpenRejectsBombs(t *testing.T) {
	t.Parallel()
	zeros := strings.Repeat("\x00", 3<<20)
	noise := func(size int) string {
		var b strings.Builder
		for b.Len() < size {
			b.WriteString(uuid.NewString())
		}
		return b.String()
	}
	tests := []struct {
		name    string
		limits  func(*pkgzip.Limits)
		entries []entry
		code    string
	}{
		{"extreme ratio", func(*pkgzip.Limits) {}, []entry{{Name: "a.html", Body: zeros}}, pkgzip.CodeExpandsTooMuch},
		{"one large file", func(l *pkgzip.Limits) { l.MaxFileBytes = 1000 }, []entry{{Name: "a.html", Body: noise(1500)}}, pkgzip.CodeExpandsTooMuch},
		{
			"large in total", func(l *pkgzip.Limits) { l.MaxTotalBytes = 2500 },
			[]entry{{Name: "a.html", Body: noise(1000)}, {Name: "b.html", Body: noise(1000)}, {Name: "c.html", Body: noise(1000)}},
			pkgzip.CodeExpandsTooMuch,
		},
		{"clutter counts too", func(l *pkgzip.Limits) { l.MaxTotalBytes = 1000 }, []entry{{Name: "__MACOSX/a", Body: noise(1500)}}, pkgzip.CodeExpandsTooMuch},
		{"archive size", func(l *pkgzip.Limits) { l.MaxArchiveBytes = 100 }, []entry{{Name: "a.html", Body: noise(1000)}}, pkgzip.CodeTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			limits := pkgzip.DefaultLimits(25 << 20)
			tt.limits(&limits)
			_, err := open(pkgziptest.Zip(t, tt.entries...), limits)
			wantCode(t, err, tt.code)
		})
	}
}

// A bomb may lie about its size: reading must stop at the declared size.
func TestReadingStopsAtTheDeclaredSize(t *testing.T) {
	t.Parallel()
	raw := pkgziptest.Zip(t, entry{Name: "a.html", Body: strings.Repeat("a", 900_000)})
	// The central directory, which readers trust, holds the size at offset 24.
	header := bytes.LastIndex(raw, []byte("PK\x01\x02"))
	binary.LittleEndian.PutUint32(raw[header+24:], 10)

	archive, err := open(raw, pkgzip.DefaultLimits(25<<20))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	content, err := archive.Files()[0].Open()
	if err != nil {
		t.Fatalf("Open file: %v", err)
	}
	defer func() {
		if closeErr := content.Close(); closeErr != nil {
			t.Errorf("Close: %v", closeErr)
		}
	}()
	read, err := io.Copy(io.Discard, content)
	wantCode(t, err, pkgzip.CodeInvalidZip)
	if read > 10 {
		t.Errorf("read %d bytes of a file declared as 10", read)
	}
}

func TestOpenRejectsDamagedFiles(t *testing.T) {
	t.Parallel()
	valid := pkgziptest.Zip(t, entry{Name: "index.html", Body: "<p>ok</p>"})
	for name, raw := range map[string][]byte{
		"empty": {}, "text": []byte("not a zip"), "truncated": valid[:len(valid)/2],
	} {
		_, err := open(raw, pkgzip.DefaultLimits(25<<20))
		t.Run(name, func(t *testing.T) { wantCode(t, err, pkgzip.CodeInvalidZip) })
	}

	encrypted := bytes.Clone(valid)
	encrypted[bytes.LastIndex(encrypted, []byte("PK\x01\x02"))+8] |= 1
	_, err := open(encrypted, pkgzip.DefaultLimits(25<<20))
	wantCode(t, err, pkgzip.CodeUnsafeEntry)
}

func TestArchiveKeepsWebContentOnly(t *testing.T) {
	t.Parallel()
	archive, err := open(pkgziptest.Zip(t,
		entry{Name: "./index.html", Body: "<p>ok</p>"},
		entry{Name: "assets/", Mode: fs.ModeDir | 0o755},
		entry{Name: "assets/Übung 1.PNG", Body: "png"},
		entry{Name: "i18n/messages.pl.js", Body: "x"},
		entry{Name: "schema.xsd", Body: "x"},
		entry{Name: "__MACOSX/._index.html", Body: "x"},
		entry{Name: "assets/.DS_Store", Body: "x"},
	), pkgzip.DefaultLimits(25<<20))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	var names []string
	for _, file := range archive.Files() {
		names = append(names, file.Path)
	}
	if want := []string{"index.html", "assets/Übung 1.PNG", "i18n/messages.pl.js", "schema.xsd"}; !slices.Equal(names, want) {
		t.Errorf("files = %q, want %q", names, want)
	}
	if file, found := archive.Lookup("ASSETS/übung 1.png"); !found || file.ContentType != "image/png" {
		t.Errorf("Lookup ignoring case = %+v, %v", file, found)
	}

	store := &memoryStore{objects: map[string]string{}}
	prefix := pkgzip.RevisionPrefix(uuid.New(), uuid.New(), uuid.New())
	stored, err := archive.Store(t.Context(), store, prefix)
	if err != nil {
		t.Fatalf("Store: %v", err)
	}
	if len(stored) != 3 || len(store.objects) != 3 || stored.TotalBytes() != int64(len("<p>ok</p>")+len("png")+1) {
		t.Errorf("stored = %+v, objects = %v", stored, store.objects)
	}
	for name, file := range stored {
		if err = storage.ValidateKey(file.Key); err != nil || !strings.HasPrefix(file.Key, prefix+"/") {
			t.Errorf("%s: key %q: %v", name, file.Key, err)
		}
	}
	if err = pkgzip.Remove(t.Context(), store, stored.Keys()); err != nil || len(store.objects) != 0 {
		t.Errorf("Remove: %v, left %v", err, store.objects)
	}
}

func TestOnlyLooksUpAndStoresWhatIsKept(t *testing.T) {
	t.Parallel()
	archive, err := open(pkgziptest.Zip(t,
		entry{Name: "a.js", Body: "a"}, entry{Name: "tools/b.js", Body: "b"}, entry{Name: "Lib/C.js", Body: "c"},
	), pkgzip.DefaultLimits(25<<20))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	kept := archive.Only(func(file pkgzip.File) bool { return !strings.HasPrefix(file.Path, "tools/") })
	if len(kept.Files()) != 2 || len(archive.Files()) != 3 {
		t.Errorf("kept %d of %d files, want 2 of 3", len(kept.Files()), len(archive.Files()))
	}
	// The places of the files behind the one that is left out have moved.
	if file, found := kept.Lookup("lib/c.js"); !found || file.Path != "Lib/C.js" {
		t.Errorf("Lookup = %+v, %v", file, found)
	}
	if file, found := kept.Lookup("tools/b.js"); found {
		t.Errorf("Lookup found %+v, which was left out", file)
	}
	store := &memoryStore{objects: map[string]string{}}
	stored, err := kept.Store(t.Context(), store, pkgzip.RevisionPrefix(uuid.New(), uuid.New(), uuid.New()))
	if err != nil || len(stored) != 2 || len(store.objects) != 2 {
		t.Errorf("stored = %+v, %v", stored, err)
	}
}

func TestStoreReportsFailuresWithTheKeysToDelete(t *testing.T) {
	t.Parallel()
	entries := make([]entry, 40)
	for i := range entries {
		entries[i] = entry{Name: uuid.NewString() + ".html", Body: "x"}
	}
	archive, err := open(pkgziptest.Zip(t, entries...), pkgzip.DefaultLimits(25<<20))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	failure := errors.New("disk full")
	store := &memoryStore{objects: map[string]string{}, failAfter: 5, failure: failure}
	stored, err := archive.Store(t.Context(), store, "p")
	if !errors.Is(err, failure) {
		t.Fatalf("Store = %v, want %v", err, failure)
	}
	for key := range store.objects {
		if !slices.Contains(stored.Keys(), key) {
			t.Errorf("object %q was not reported", key)
		}
	}
}

func TestDecodeXML(t *testing.T) {
	t.Parallel()
	type document struct {
		Title string `xml:"title"`
	}
	var got document
	if err := pkgzip.DecodeXML([]byte("\xEF\xBB\xBF<m><title>A &amp; B</title></m>"), &got); err != nil || got.Title != "A & B" {
		t.Fatalf("DecodeXML = %+v, %v", got, err)
	}
	for name, raw := range map[string]string{
		"ISO 8859-1":            "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><m><title>Caf\xe9</title></m>",
		"Windows-1252":          "<?xml version='1.0' encoding='windows-1252' standalone='yes'?><m><title>Caf\xe9</title></m>",
		"UTF-8 declared Latin1": "<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><m><title>Café</title></m>",
	} {
		if err := pkgzip.DecodeXML([]byte(raw), &got); err != nil || got.Title != "Café" {
			t.Errorf("DecodeXML(%s) = %+v, %v", name, got, err)
		}
	}
	for name, tt := range map[string]struct{ raw, code string }{
		"other encoding":      {`<?xml version="1.0" encoding="Shift_JIS"?><m/>`, pkgzip.CodeManifestInvalid},
		"Latin1 with doctype": {"<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><!DOCTYPE m><m>\xe9</m>", pkgzip.CodeUnsafeXML},
		"external entity":     {`<!DOCTYPE m [<!ENTITY x SYSTEM "file:///etc/passwd">]><m><title>&x;</title></m>`, pkgzip.CodeUnsafeXML},
		"doctype":             {`<!doctype m><m/>`, pkgzip.CodeUnsafeXML},
		"external doctype":    {`<!DOCTYPE m SYSTEM "http://example.com/m.dtd"><m/>`, pkgzip.CodeUnsafeXML},
		"spaced entity":       {"<! \n ENTITY x 'y'><m/>", pkgzip.CodeUnsafeXML},
		"billion laughs":      {`<!DOCTYPE m [<!ENTITY a "ha"><!ENTITY b "&a;&a;&a;">]><m>&b;</m>`, pkgzip.CodeUnsafeXML},
		"undeclared":          {`<m><title>&x;</title></m>`, pkgzip.CodeManifestInvalid},
		"UTF-16":              {"\xff\xfe<\x00m\x00/\x00>\x00", pkgzip.CodeUnsafeXML},
		"too deep":            {strings.Repeat("<m>", 100) + strings.Repeat("</m>", 100), pkgzip.CodeUnsafeXML},
		"unclosed":            {`<m><title>`, pkgzip.CodeManifestInvalid},
		"empty":               {``, pkgzip.CodeManifestInvalid},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var target document
			wantCode(t, pkgzip.DecodeXML([]byte(tt.raw), &target), tt.code)
		})
	}
}

// memoryStore is a storage.Store that can fail after some writes.
type memoryStore struct {
	storage.Store
	mu        sync.Mutex
	objects   map[string]string
	failAfter int
	failure   error
}

func (s *memoryStore) Put(_ context.Context, key string, r io.Reader, size int64, contentType string) (storage.ObjectInfo, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil && len(s.objects) >= s.failAfter {
		return storage.ObjectInfo{}, s.failure
	}
	s.objects[key] = string(raw)
	return storage.ObjectInfo{Key: key, Size: size, ContentType: contentType}, nil
}

func (s *memoryStore) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}
