package pkgzip

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"unicode/utf8"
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
)

// DecodeXML unmarshals raw into target. Documents with a DOCTYPE or an entity
// declaration are refused, so there is nothing to expand and nothing external
// to fetch; nesting and size are bounded.
func DecodeXML(raw []byte, target any) error {
	raw = bytes.TrimPrefix(raw, utf8BOM)
	switch {
	case len(raw) > MaxXMLBytes:
		return Err(CodeUnsafeXML, "the manifest is too large")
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

func newXMLDecoder(raw []byte) *xml.Decoder {
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	decoder.Strict = true
	decoder.Entity = map[string]string{}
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
