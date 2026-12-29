package certificate

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"net/http"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
)

const (
	// MaxBackgroundSize is the largest background image accepted, in bytes.
	MaxBackgroundSize      = 10 << 20
	maxBackgroundDimension = 4096
	backgroundPrefix       = "certificates/backgrounds/"
	flattenedJPEGQuality   = 90

	mimePNG  = "image/png"
	mimeJPEG = "image/jpeg"

	// Offsets of the IHDR fields in a PNG file (RFC 2083, section 4.1.1).
	pngDepthOffset     = 24
	pngColorTypeOffset = 25
	pngInterlaceOffset = 28
	pngHeaderLength    = 33
	pngAlphaChannel    = 4
	pngIHDRLength      = 13
)

var backgroundLimits = imagecheck.Limits{MaxBytes: MaxBackgroundSize, MaxDimension: maxBackgroundDimension}

// checkBackground accepts a PNG or JPEG image within the limits, without its
// metadata, in a form that the PDF renderer can embed as it is. Rejections are
// apperr.ValidationErrors on imagecheck.Field.
func checkBackground(raw []byte) (imagecheck.Image, error) {
	// imagecheck also accepts WebP, which PDF cannot embed. The content decides,
	// never the file name or the client's Content-Type.
	if len(raw) > 0 {
		if kind := http.DetectContentType(raw); kind != mimePNG && kind != mimeJPEG {
			return imagecheck.Image{}, apperr.Invalid(imagecheck.Field, "must be a PNG or JPEG image")
		}
	}
	img, err := imagecheck.Validate(raw, backgroundLimits)
	if err != nil {
		return imagecheck.Image{}, err
	}
	if img.ContentType == mimePNG {
		return embeddablePNG(img)
	}
	return img, nil
}

// embeddablePNG decodes img completely, which finds damaged pixel data that a
// header check misses. Transparent, interlaced and 16 bit images, which the PDF
// library refuses or has to convert on every download, are redrawn on white.
func embeddablePNG(img imagecheck.Image) (imagecheck.Image, error) {
	invalid := apperr.Invalid(imagecheck.Field, "is not a valid PNG image")
	decoded, err := png.Decode(bytes.NewReader(img.Data))
	if err != nil {
		return imagecheck.Image{}, invalid
	}
	if len(img.Data) < pngHeaderLength || binary.BigEndian.Uint32(img.Data[8:12]) != pngIHDRLength {
		return imagecheck.Image{}, invalid
	}
	opaque, ok := decoded.(interface{ Opaque() bool })
	plain := img.Data[pngDepthOffset] <= 8 &&
		img.Data[pngColorTypeOffset]&pngAlphaChannel == 0 &&
		img.Data[pngInterlaceOffset] == 0 &&
		ok && opaque.Opaque()
	if plain {
		return img, nil
	}

	bounds := decoded.Bounds()
	flat := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(flat, flat.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), decoded, bounds.Min, draw.Over)
	var out bytes.Buffer
	if err := png.Encode(&out, flat); err != nil {
		return imagecheck.Image{}, fmt.Errorf("certificate.embeddablePNG: %w", err)
	}
	format := imagecheck.PNG
	if out.Len() > MaxBackgroundSize {
		out.Reset()
		if err := jpeg.Encode(&out, flat, &jpeg.Options{Quality: flattenedJPEGQuality}); err != nil {
			return imagecheck.Image{}, fmt.Errorf("certificate.embeddablePNG: %w", err)
		}
		format = imagecheck.JPEG
	}
	if out.Len() > MaxBackgroundSize {
		return imagecheck.Image{}, apperr.Invalid(imagecheck.Field, "must not be larger than 10 MiB")
	}
	return imagecheck.Image{Format: format, Width: bounds.Dx(), Height: bounds.Dy(), Data: bytes.Clone(out.Bytes())}, nil
}
