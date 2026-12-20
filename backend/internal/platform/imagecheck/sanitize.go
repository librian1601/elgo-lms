package imagecheck

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"math"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	// jpegDefaultQuality is the initial re-encoding quality for stripped JPEGs.
	jpegDefaultQuality = 88

	// WebP VP8X feature flag bits (RFC 9649 Section 2.7).
	webpFlagXMP  byte = 1 << 2
	webpFlagEXIF byte = 1 << 3
)

var (
	pngSignature = []byte("\x89PNG\r\n\x1a\n")

	// jpegFallbackQualities steps down quality only if re-encoding at the default
	// quality pushes a tightly compressed upload over limits.MaxBytes.
	jpegFallbackQualities = []int{jpegDefaultQuality, 80, 72, 62}
)

// stripMetadata removes EXIF, GPS, XMP, camera, comment, and other non-essential
// metadata from a validated PNG, JPEG, or WebP payload without CGO.
func stripMetadata(data []byte, format Format, limits Limits) ([]byte, error) {
	switch format {
	case JPEG:
		return stripJPEG(data, limits)
	case PNG:
		return stripPNG(data, limits)
	case WebP:
		return stripWebP(data, limits)
	default:
		return nil, apperr.Invalid(Field, "must be a PNG, JPEG, or WebP image")
	}
}

// ---- JPEG ----

func stripJPEG(data []byte, limits Limits) ([]byte, error) {
	orientation := readJPEGOrientation(data)
	decoded, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, apperr.Invalid(Field, "is not a valid JPEG image")
	}
	oriented := applyOrientation(decoded, orientation)

	var buf bytes.Buffer
	for _, quality := range jpegFallbackQualities {
		buf.Reset()
		if encErr := jpeg.Encode(&buf, oriented, &jpeg.Options{Quality: quality}); encErr != nil {
			return nil, apperr.Invalid(Field, "is not a valid JPEG image")
		}
		if buf.Len() <= limits.MaxBytes {
			return bytes.Clone(buf.Bytes()), nil
		}
	}
	return nil, apperr.Invalid(Field, "must not be larger than "+formatBytes(limits.MaxBytes))
}

// readJPEGOrientation extracts the EXIF Orientation tag (0x0112) from the first
// valid APP1 Exif segment before SOS/EOI. It returns 1 when absent or malformed.
func readJPEGOrientation(data []byte) uint16 {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return 1
	}
	pos := 2
	for pos < len(data) {
		if data[pos] != 0xff {
			return 1
		}
		for pos < len(data) && data[pos] == 0xff {
			pos++
		}
		if pos >= len(data) {
			return 1
		}
		marker := data[pos]
		pos++

		// End of image or start of scan: metadata segments never follow.
		if marker == 0xd9 || marker == 0xda {
			return 1
		}
		// Standalone markers without a length field.
		if marker == 0x00 || marker == 0x01 || (marker >= 0xd0 && marker <= 0xd8) {
			continue
		}
		if pos+2 > len(data) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(data) {
			return 1
		}
		payload := data[pos+2 : pos+segLen]
		pos += segLen

		if marker == 0xe1 && len(payload) >= 14 && string(payload[:6]) == "Exif\x00\x00" {
			if orientation := parseTIFFOrientation(payload[6:]); orientation >= 1 && orientation <= 8 {
				return orientation
			}
		}
	}
	return 1
}

// parseTIFFOrientation parses the TIFF header and IFD0 inside an EXIF payload
// to locate tag 0x0112 (Orientation). Returns 0 if absent or malformed.
func parseTIFFOrientation(tiff []byte) uint16 {
	if len(tiff) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch {
	case tiff[0] == 'I' && tiff[1] == 'I':
		bo = binary.LittleEndian
	case tiff[0] == 'M' && tiff[1] == 'M':
		bo = binary.BigEndian
	default:
		return 0
	}
	if bo.Uint16(tiff[2:4]) != 0x002a {
		return 0
	}
	ifdOffset := uint64(bo.Uint32(tiff[4:8]))
	if ifdOffset < 8 || ifdOffset+2 > uint64(len(tiff)) {
		return 0
	}
	entryCount := uint64(bo.Uint16(tiff[ifdOffset : ifdOffset+2]))
	entriesStart := ifdOffset + 2
	const entrySize = 12
	for i := range entryCount {
		entryPos := entriesStart + i*entrySize
		if entryPos+entrySize > uint64(len(tiff)) {
			return 0
		}
		tag := bo.Uint16(tiff[entryPos : entryPos+2])
		if tag != 0x0112 {
			continue
		}
		typ := bo.Uint16(tiff[entryPos+2 : entryPos+4])
		count := bo.Uint32(tiff[entryPos+4 : entryPos+8])
		// EXIF Orientation is SHORT (3), count 1, stored in the first 2 bytes of the value field.
		if typ == 3 && count == 1 {
			return bo.Uint16(tiff[entryPos+8 : entryPos+10])
		}
		return 0
	}
	return 0
}

// applyOrientation transforms src according to EXIF Orientation values 1..8 so
// that portrait photos keep their upright appearance after EXIF is stripped.
func applyOrientation(src image.Image, orientation uint16) image.Image {
	if orientation <= 1 || orientation > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	var dst *image.RGBA
	if orientation >= 5 {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	} else {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	}

	for y := range h {
		for x := range w {
			c := src.At(b.Min.X+x, b.Min.Y+y)
			switch orientation {
			case 2: // flip horizontal
				dst.Set(w-1-x, y, c)
			case 3: // rotate 180
				dst.Set(w-1-x, h-1-y, c)
			case 4: // flip vertical
				dst.Set(x, h-1-y, c)
			case 5: // transpose (flip horizontal + rotate 270 CW)
				dst.Set(y, x, c)
			case 6: // rotate 90 CW
				dst.Set(h-1-y, x, c)
			case 7: // transverse (flip horizontal + rotate 90 CW)
				dst.Set(h-1-y, w-1-x, c)
			case 8: // rotate 270 CW (90 CCW)
				dst.Set(y, w-1-x, c)
			}
		}
	}
	return dst
}

// ---- PNG ----

// keepPNGChunk allows only critical image chunks and fixed-size rendering
// ancillary chunks. Metadata chunks (eXIf, tEXt, zTXt, iTXt, tIME, iCCP, and
// any private/unknown chunks) are dropped.
func keepPNGChunk(chunkType string) bool {
	switch chunkType {
	case "IHDR", "PLTE", "IDAT", "IEND",
		"tRNS", "gAMA", "cHRM", "sRGB", "sBIT", "bKGD", "pHYs":
		return true
	default:
		return false
	}
}

func stripPNG(data []byte, limits Limits) ([]byte, error) {
	if !bytes.HasPrefix(data, pngSignature) {
		return nil, apperr.Invalid(Field, "is not a valid PNG image")
	}

	out := make([]byte, 0, len(data))
	out = append(out, pngSignature...)

	pos := len(pngSignature)
	seenIHDR := false
	seenIDAT := false
	seenIEND := false

	for pos < len(data) {
		if pos+12 > len(data) {
			return nil, apperr.Invalid(Field, "is not a valid PNG image")
		}
		length := binary.BigEndian.Uint32(data[pos : pos+4])
		// PNG specification caps chunk length at 2^31-1.
		if length > math.MaxInt32 || int(length) > len(data)-pos-12 {
			return nil, apperr.Invalid(Field, "is not a valid PNG image")
		}
		chunkEnd := pos + 12 + int(length)
		chunkType := string(data[pos+4 : pos+8])
		typeAndData := data[pos+4 : chunkEnd-4]
		wantCRC := binary.BigEndian.Uint32(data[chunkEnd-4 : chunkEnd])

		if !seenIHDR {
			if chunkType != "IHDR" {
				return nil, apperr.Invalid(Field, "is not a valid PNG image")
			}
			seenIHDR = true
		}

		if keepPNGChunk(chunkType) {
			if crc32.ChecksumIEEE(typeAndData) != wantCRC {
				return nil, apperr.Invalid(Field, "is not a valid PNG image")
			}
			out = append(out, data[pos:chunkEnd]...)
			if chunkType == "IDAT" {
				seenIDAT = true
			}
		}

		pos = chunkEnd
		if chunkType == "IEND" {
			seenIEND = true
			// Drop any trailing bytes appended after IEND.
			break
		}
	}

	if !seenIHDR || !seenIDAT || !seenIEND {
		return nil, apperr.Invalid(Field, "is not a valid PNG image")
	}
	if len(out) > limits.MaxBytes {
		return nil, apperr.Invalid(Field, "must not be larger than "+formatBytes(limits.MaxBytes))
	}
	return out, nil
}

// ---- WebP ----

// keepWebPChunk retains standard WebP rendering chunks and strips EXIF, XMP,
// and unrecognized/private chunks at the RIFF container level.
func keepWebPChunk(fourCC string) bool {
	switch fourCC {
	case "VP8X", "VP8 ", "VP8L", "ALPH", "ANIM", "ANMF", "ICCP":
		return true
	default:
		return false
	}
}

func stripWebP(data []byte, limits Limits) ([]byte, error) {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, apperr.Invalid(Field, "is not a valid WEBP image")
	}
	riffSize := binary.LittleEndian.Uint32(data[4:8])
	if riffSize < 4 || riffSize > math.MaxInt32 || int(riffSize) > len(data)-8 {
		return nil, apperr.Invalid(Field, "is not a valid WEBP image")
	}
	riffEnd := 8 + int(riffSize)

	var body bytes.Buffer
	body.Grow(riffEnd - 8)
	body.WriteString("WEBP")

	pos := 12
	keptImageChunk := false
	seenVP8X := false

	for pos < riffEnd {
		if pos+8 > riffEnd {
			return nil, apperr.Invalid(Field, "is not a valid WEBP image")
		}
		fourCC := string(data[pos : pos+4])
		chunkSize := binary.LittleEndian.Uint32(data[pos+4 : pos+8])
		payloadStart := pos + 8
		if chunkSize > math.MaxInt32 || int(chunkSize) > riffEnd-payloadStart {
			return nil, apperr.Invalid(Field, "is not a valid WEBP image")
		}
		payloadEnd := payloadStart + int(chunkSize)
		pad := int(chunkSize & 1)
		nextPos := payloadEnd + pad
		if nextPos > riffEnd {
			// Some encoders omit the trailing pad byte on the very last chunk.
			if payloadEnd == riffEnd {
				nextPos = payloadEnd
			} else {
				return nil, apperr.Invalid(Field, "is not a valid WEBP image")
			}
		}

		payload := data[payloadStart:payloadEnd]
		pos = nextPos

		if !keepWebPChunk(fourCC) {
			continue
		}

		if fourCC == "VP8X" {
			if seenVP8X || len(payload) != 10 {
				return nil, apperr.Invalid(Field, "is not a valid WEBP image")
			}
			seenVP8X = true
			var vp8x [10]byte
			copy(vp8x[:], payload)
			// Clear the EXIF and XMP feature bits because those chunks are stripped.
			vp8x[0] &^= webpFlagEXIF | webpFlagXMP
			writeRIFFChunk(&body, fourCC, vp8x[:])
			keptImageChunk = true
			continue
		}

		if fourCC == "VP8 " || fourCC == "VP8L" {
			keptImageChunk = true
		}
		writeRIFFChunk(&body, fourCC, payload)
	}

	if !keptImageChunk {
		return nil, apperr.Invalid(Field, "is not a valid WEBP image")
	}
	bodyLen := body.Len()
	if bodyLen > limits.MaxBytes || bodyLen > math.MaxInt32 {
		return nil, apperr.Invalid(Field, "must not be larger than "+formatBytes(limits.MaxBytes))
	}

	out := make([]byte, 8+bodyLen)
	copy(out[0:4], "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], uint32(bodyLen)) // #nosec G115 -- checked 0 <= bodyLen <= math.MaxInt32
	copy(out[8:], body.Bytes())

	if len(out) > limits.MaxBytes {
		return nil, apperr.Invalid(Field, "must not be larger than "+formatBytes(limits.MaxBytes))
	}
	return out, nil
}

func writeRIFFChunk(buf *bytes.Buffer, fourCC string, payload []byte) {
	buf.WriteString(fourCC)
	var sizeBuf [4]byte
	binary.LittleEndian.PutUint32(sizeBuf[:], uint32(len(payload))) // #nosec G115 -- bounded by MaxBytes
	buf.Write(sizeBuf[:])
	buf.Write(payload)
	if len(payload)%2 == 1 {
		buf.WriteByte(0)
	}
}

// hasInvalidDecoderError wraps a format mismatch message consistently.
func invalidFormatError(format Format) error {
	return apperr.Invalid(Field, "is not a valid "+strings.ToUpper(format.decoder)+" image")
}
