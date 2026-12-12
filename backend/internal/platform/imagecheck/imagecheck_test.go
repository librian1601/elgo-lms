package imagecheck

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

var testLimits = Limits{MaxBytes: 64 << 10, MaxDimension: 64}

func TestValidateAccepts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		data          []byte
		want          Format
		width, height int
	}{
		{"png", encodePNG(t, 4, 3), PNG, 4, 3},
		{"jpeg", encodeJPEG(t, 5, 2), JPEG, 5, 2},
		{"webp lossless", losslessWebP(1, 1), WebP, 1, 1},
		{"webp extended", extendedWebP(64, 48), WebP, 64, 48},
		{"png at the dimension limit", encodePNG(t, 64, 1), PNG, 64, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Validate(tt.data, testLimits)
			if err != nil {
				t.Fatalf("Validate: %v", err)
			}
			if got.Format != tt.want || got.Width != tt.width || got.Height != tt.height {
				t.Errorf("Validate = %+v, want %s %dx%d", got, tt.want.Ext, tt.width, tt.height)
			}
		})
	}
}

func TestValidateRejects(t *testing.T) {
	t.Parallel()

	svg := `<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><script>alert(1)</script></svg>`
	tests := []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"too large", append(encodePNG(t, 1, 1), make([]byte, testLimits.MaxBytes)...)},
		{"svg", []byte(svg)},
		{"svg with xml prolog", []byte(`<?xml version="1.0"?>` + svg)},
		{"svg with leading whitespace", []byte("\n\t " + svg)},
		{"svgz", gzipped(t, svg)},
		{"gif", encodeGIF(t)},
		{"html", []byte(`<!DOCTYPE html><html><body><img src=x onerror=alert(1)></body></html>`)},
		{"bmp", append([]byte("BM"), make([]byte, 64)...)},
		{"pdf", []byte("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")},
		{"png magic then garbage", append([]byte("\x89PNG\r\n\x1a\n"), "not really a png"...)},
		{"jpeg magic then garbage", append([]byte{0xff, 0xd8, 0xff, 0xe0}, "not really a jpeg"...)},
		{"jpeg magic then svg", append([]byte{0xff, 0xd8, 0xff}, svg...)},
		{"webp container larger than the file", truncate(extendedWebP(8, 8), 4)},
		{"webp with an unknown chunk", unknownChunkWebP()},
		{"png wider than the limit", encodePNG(t, 65, 1)},
		{"png taller than the limit", encodePNG(t, 1, 65)},
		{"webp wider than the limit", extendedWebP(5000, 10)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := Validate(tt.data, testLimits)
			var invalid *apperr.ValidationError
			if !errors.As(err, &invalid) || invalid.Fields[Field] == "" {
				t.Fatalf("Validate = %v, want a validation error on %q", err, Field)
			}
		})
	}
}

// Validate is called from concurrent requests; the decoders it registers must
// be safe for that.
func TestValidateConcurrently(t *testing.T) {
	t.Parallel()

	inputs := [][]byte{encodePNG(t, 8, 8), encodeJPEG(t, 8, 8), losslessWebP(1, 1), []byte("<svg/>")}
	var wg sync.WaitGroup
	for i := range 64 {
		data := inputs[i%len(inputs)]
		wg.Go(func() {
			_, err := Validate(data, testLimits)
			if (err == nil) == strings.HasPrefix(string(data), "<svg") {
				t.Errorf("Validate(%.8q) = %v", data, err)
			}
		})
	}
	wg.Wait()
}

func TestObjectName(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	for _, f := range []Format{PNG, JPEG, WebP} {
		for range 50 {
			name, err := ObjectName(f)
			if err != nil {
				t.Fatalf("ObjectName: %v", err)
			}
			if seen[name] {
				t.Fatalf("ObjectName repeated %s", name)
			}
			seen[name] = true

			id, err := uuid.Parse(strings.TrimSuffix(name, "."+f.Ext))
			if err != nil || id.Version() != 4 {
				t.Errorf("ObjectName = %s, want a version 4 UUID", name)
			}
			if parsed, ok := ParseObjectName(name); !ok || parsed != f {
				t.Errorf("ParseObjectName(%s) = %+v, %v", name, parsed, ok)
			}
		}
	}
}

func TestParseObjectName(t *testing.T) {
	t.Parallel()

	const id = "01900000-0000-7000-8000-000000000001"
	valid := map[string]Format{id + ".png": PNG, id + ".jpg": JPEG, id + ".webp": WebP}
	for name, want := range valid {
		if got, ok := ParseObjectName(name); !ok || got != want {
			t.Errorf("ParseObjectName(%s) = %+v, %v", name, got, ok)
		}
	}

	invalid := []string{
		"", "avatar.png", id, id + ".svg", id + ".svgz", id + ".gif", id + ".jpeg", id + ".PNG",
		"0190ABCD-0000-7000-8000-00000000000F.png", id + ".png.svg", id + ".pngx", id + ".jpg.png",
		"../" + id + ".png", id + ".png/../../etc/passwd", id + "/.png", " " + id + ".png",
	}
	for _, name := range invalid {
		if got, ok := ParseObjectName(name); ok {
			t.Errorf("ParseObjectName(%q) = %+v, want rejection", name, got)
		}
	}
}

// ---- fixtures ----

func testImage(width, height int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	img.Set(0, 0, color.RGBA{R: 31, G: 78, B: 70, A: 255})
	return img
}

func encodePNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, testImage(width, height)); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func encodeJPEG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, testImage(width, height), nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return buf.Bytes()
}

func encodeGIF(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := gif.Encode(&buf, testImage(2, 2), nil); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buf.Bytes()
}

func gzipped(t *testing.T, text string) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := gzip.NewWriter(&buf)
	if _, err := writer.Write([]byte(text)); err != nil {
		t.Fatalf("gzip: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("gzip: %v", err)
	}
	return buf.Bytes()
}

// riff wraps chunks in a RIFF/WEBP container.
func riff(chunks ...[]byte) []byte {
	var body []byte
	body = append(body, "WEBP"...)
	for _, c := range chunks {
		body = append(body, c...)
	}
	out := append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...)
	return append(out, body...)
}

func chunk(fourCC string, payload []byte) []byte {
	out := append([]byte(fourCC), binary.LittleEndian.AppendUint32(nil, uint32(len(payload)))...)
	out = append(out, payload...)
	if len(payload)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

// losslessWebP is a VP8L header: the 0x2f signature, then the width and height
// less one in 14 bits each.
func losslessWebP(width, height int) []byte {
	bits := uint32(width-1) | uint32(height-1)<<14
	return riff(chunk("VP8L", append([]byte{0x2f}, binary.LittleEndian.AppendUint32(nil, bits)...)))
}

// extendedWebP is a VP8X header: flags, then the canvas width and height less
// one in 24 bits each.
func extendedWebP(width, height int) []byte {
	payload := make([]byte, 10)
	w, h := width-1, height-1
	payload[4], payload[5], payload[6] = byte(w), byte(w>>8), byte(w>>16)
	payload[7], payload[8], payload[9] = byte(h), byte(h>>8), byte(h>>16)
	return riff(chunk("VP8X", payload))
}

func unknownChunkWebP() []byte {
	return riff(chunk("JUNK", []byte("<svg onload=alert(1)>")))
}

func truncate(data []byte, n int) []byte {
	return data[:len(data)-n]
}
