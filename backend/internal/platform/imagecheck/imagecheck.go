// Package imagecheck accepts uploaded raster images: PNG, JPEG and WebP only.
//
// An upload is accepted when its leading bytes are those of one of the three
// formats, its header decodes as that same format, and its size and dimensions
// are within the caller's limits. Anything else, SVG and GIF included, is
// refused: an SVG can carry script, and the server never serves a file under a
// content type it has not checked. Accepted files are stored under a random
// name, so the client's file name never reaches the storage key.
package imagecheck

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/jpeg" // registers the JPEG header decoder with image.DecodeConfig
	_ "image/png"  // registers the PNG header decoder with image.DecodeConfig
	"regexp"
	"strings"

	"github.com/google/uuid"
	_ "golang.org/x/image/webp" // registers the WebP header decoder with image.DecodeConfig

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// Field is the name of the multipart field, and of the validation error
// detail, of an uploaded image.
const Field = "file"

// Format is an accepted raster format.
type Format struct {
	// Ext is the extension of stored files, without the dot.
	Ext string
	// ContentType is the media type the file is served as.
	ContentType string
	// decoder is the name image.DecodeConfig reports for the format.
	decoder string
}

var (
	PNG  = Format{Ext: "png", ContentType: "image/png", decoder: "png"}
	JPEG = Format{Ext: "jpg", ContentType: "image/jpeg", decoder: "jpeg"}
	WebP = Format{Ext: "webp", ContentType: "image/webp", decoder: "webp"}

	formats = []Format{PNG, JPEG, WebP}

	// objectNamePattern is a lowercase UUID and an accepted extension: no path
	// separator, no dot segment, nothing a client chose.
	objectNamePattern = regexp.MustCompile(
		`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(png|jpg|webp)$`)
)

// Limits bound an accepted image.
type Limits struct {
	// MaxBytes is the largest file accepted.
	MaxBytes int
	// MaxDimension is the largest width and height accepted, in pixels.
	MaxDimension int
}

// Image describes an accepted upload whose metadata has been stripped.
type Image struct {
	Format
	Width  int
	Height int
	// Data holds the sanitized image bytes ready to store.
	Data []byte
}

// Validate accepts data if it is a PNG, JPEG or WebP image within limits,
// strips EXIF/GPS/XMP/camera metadata, and returns the sanitized image bytes
// and post-orientation dimensions. A rejection is an apperr.ValidationError on
// Field.
func Validate(data []byte, limits Limits) (Image, error) {
	if len(data) == 0 {
		return Image{}, apperr.Invalid(Field, "must not be empty")
	}
	if len(data) > limits.MaxBytes {
		return Image{}, apperr.Invalid(Field, "must not be larger than "+formatBytes(limits.MaxBytes))
	}

	format, ok := sniff(data)
	if !ok {
		return Image{}, apperr.Invalid(Field, "must be a PNG, JPEG, or WebP image")
	}
	cfg, decoder, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || decoder != format.decoder {
		return Image{}, invalidFormatError(format)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return Image{}, apperr.Invalid(Field, "has no pixels")
	}
	if cfg.Width > limits.MaxDimension || cfg.Height > limits.MaxDimension {
		return Image{}, apperr.Invalid(Field,
			fmt.Sprintf("must not be wider or taller than %d pixels", limits.MaxDimension))
	}

	cleaned, err := stripMetadata(data, format, limits)
	if err != nil {
		return Image{}, err
	}
	if len(cleaned) == 0 || len(cleaned) > limits.MaxBytes {
		return Image{}, apperr.Invalid(Field, "must not be larger than "+formatBytes(limits.MaxBytes))
	}

	outCfg, outDecoder, err := image.DecodeConfig(bytes.NewReader(cleaned))
	if err != nil || outDecoder != format.decoder {
		return Image{}, invalidFormatError(format)
	}
	if outCfg.Width <= 0 || outCfg.Height <= 0 {
		return Image{}, apperr.Invalid(Field, "has no pixels")
	}
	if outCfg.Width > limits.MaxDimension || outCfg.Height > limits.MaxDimension {
		return Image{}, apperr.Invalid(Field,
			fmt.Sprintf("must not be wider or taller than %d pixels", limits.MaxDimension))
	}
	return Image{Format: format, Width: outCfg.Width, Height: outCfg.Height, Data: cleaned}, nil
}

// ObjectName returns a new random file name for an image of format f: a
// version 4 UUID, which cannot be guessed from other names, and f's extension.
func ObjectName(f Format) (string, error) {
	id, err := uuid.NewRandomFromReader(rand.Reader)
	if err != nil {
		return "", fmt.Errorf("imagecheck.ObjectName: %w", err)
	}
	return id.String() + "." + f.Ext, nil
}

// ParseObjectName accepts a name made by ObjectName (or an earlier UUID based
// name) and returns the format its extension stands for.
func ParseObjectName(name string) (Format, bool) {
	if !objectNamePattern.MatchString(name) {
		return Format{}, false
	}
	ext := name[strings.LastIndexByte(name, '.')+1:]
	for _, f := range formats {
		if f.Ext == ext {
			return f, true
		}
	}
	return Format{}, false
}

// sniff reads the format from the leading bytes, never from a file name or a
// client's Content-Type.
func sniff(data []byte) (Format, bool) {
	switch {
	case isPNG(data):
		return PNG, true
	case isJPEG(data):
		return JPEG, true
	case isWebP(data):
		return WebP, true
	default:
		return Format{}, false
	}
}

func isPNG(data []byte) bool {
	return bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n"))
}

func isJPEG(data []byte) bool {
	return bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff})
}

// isWebP also requires the RIFF container to fit in data, so that a truncated
// file is refused before its header is decoded.
func isWebP(data []byte) bool {
	if len(data) < 16 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return false
	}
	return uint64(binary.LittleEndian.Uint32(data[4:8]))+8 <= uint64(len(data))
}

func formatBytes(n int) string {
	const mib = 1 << 20
	if n >= mib && n%mib == 0 {
		return fmt.Sprintf("%d MiB", n/mib)
	}
	return fmt.Sprintf("%d bytes", n)
}
