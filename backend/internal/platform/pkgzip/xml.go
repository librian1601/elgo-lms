package pkgzip

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

const (
	// MaxXMLBytes bounds a manifest.
	MaxXMLBytes  = 5 << 20
	maxXMLDepth  = 64
	maxXMLTokens = 200_000
)

var (
	utf8BOM = []byte{0xEF, 0xBB, 0xBF}
	// Matched on the raw bytes, comments and CDATA included: a manifest has no
	// reason to mention either.
	unsafeXMLDecl = regexp.MustCompile(`(?is)<!\s*(doctype|entity)\b`)
	xmlEncoding   = regexp.MustCompile(`^<\?xml[^>]*\sencoding\s*=\s*["']([\w.-]+)["']`)
)

// DecodeXML unmarshals raw into target. Documents with a DOCTYPE or an entity
// declaration are refused, so there is nothing to expand and nothing external
// to fetch; nesting and size are bounded.
func DecodeXML(raw []byte, target any) error {
	if len(raw) > MaxXMLBytes {
		return Err(CodeUnsafeXML, "the manifest is too large")
	}
	raw = toUTF8(bytes.TrimPrefix(raw, utf8BOM))
	switch {
	case !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0:
		return Err(CodeUnsafeXML, "the manifest must be UTF-8 text")
	case unsafeXMLDecl.Match(raw):
		return Err(CodeUnsafeXML, "the manifest must not declare a DOCTYPE or entities")
	}
	if err := scanXML(raw); err != nil {
		return err
	}
	if err := newXMLDecoder(raw).Decode(target); err != nil {
		return Err(CodeManifestInvalid, "the manifest is not valid XML")
	}
	return nil
}

// isWestern reports whether a declared encoding is one of the single-byte ones
// that older authoring tools write. As browsers do, all of them are read as
// Windows-1252, which ASCII and ISO 8859-1 are parts of.
func isWestern(label string) bool {
	switch strings.ToLower(label) {
	case "iso-8859-1", "latin1", "windows-1252", "cp1252", "us-ascii", "ascii":
		return true
	}
	return false
}

// toUTF8 converts a document that declares a Western encoding, unless it is
// UTF-8 in spite of its declaration. Everything is checked after this.
func toUTF8(raw []byte) []byte {
	declared := xmlEncoding.FindSubmatch(raw)
	if declared == nil || !isWestern(string(declared[1])) || utf8.Valid(raw) {
		return raw
	}
	converted, err := charmap.Windows1252.NewDecoder().Bytes(raw)
	if err != nil {
		return raw // refused as not being UTF-8
	}
	return converted
}

func newXMLDecoder(raw []byte) *xml.Decoder {
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	decoder.Strict = true
	decoder.Entity = map[string]string{}
	decoder.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		if !isWestern(label) {
			return nil, errors.New("pkgzip: unsupported encoding")
		}
		return input, nil // converted by toUTF8
	}
	return decoder
}

// scanXML walks the document once before anything is built from it.
func scanXML(raw []byte) error {
	decoder := newXMLDecoder(raw)
	depth, tokens := 0, 0
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return Err(CodeManifestInvalid, "the manifest is not valid XML")
		}
		if tokens++; tokens > maxXMLTokens {
			return Err(CodeUnsafeXML, "the manifest is too complex")
		}
		switch token.(type) {
		case xml.Directive:
			return Err(CodeUnsafeXML, "the manifest must not declare a DOCTYPE or entities")
		case xml.StartElement:
			if depth++; depth > maxXMLDepth {
				return Err(CodeUnsafeXML, "the manifest is nested too deeply")
			}
		case xml.EndElement:
			depth--
		}
	}
}
