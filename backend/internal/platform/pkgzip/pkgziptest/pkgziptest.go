// Package pkgziptest builds small content packages for tests.
package pkgziptest

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"testing"
)

// Entry is one entry of a ZIP file. Names are written as they are, so tests can
// build archives that no honest tool would.
type Entry struct {
	Name string
	Body string
	// Mode defaults to a regular file.
	Mode fs.FileMode
}

// Zip returns a ZIP file with the entries in order.
func Zip(t testing.TB, entries ...Entry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.Name, Method: zip.Deflate}
		header.SetMode(0o644)
		if entry.Mode != 0 {
			header.SetMode(entry.Mode)
		}
		part, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatalf("zip %s: %v", entry.Name, err)
		}
		if _, err = part.Write([]byte(entry.Body)); err != nil {
			t.Fatalf("zip %s: %v", entry.Name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("zip: %v", err)
	}
	return buffer.Bytes()
}

// Manifest returns imsmanifest.xml with one organization. Both arguments are
// XML: the item elements and the resource elements.
func Manifest(title, items, resources string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<manifest identifier="M" xmlns="http://www.imsglobal.org/xsd/imscp_v1p1">
  <organizations default="O"><organization identifier="O"><title>` + title + `</title>` + items + `</organization></organizations>
  <resources>` + resources + `</resources>
</manifest>`
}
