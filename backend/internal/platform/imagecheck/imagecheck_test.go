package imagecheck

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/image/webp"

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

// ---- EXIF / metadata stripping tests ----

func TestStripJPEGMetadataAndOrientation(t *testing.T) {
	t.Parallel()

	const (
		secretGPS    = "GPS_COORDS_6.2088S_106.8456E"
		secretCamera = "Canon EOS R5 Secret Serial 998877"
		secretXMP    = "<x:xmpmeta>PRIVATE_XMP_AUTHOR_SECRET</x:xmpmeta>"
		secretCom    = "SECRET_JPEG_COMMENT_GPS"
		secretTrail  = "SECRET_TRAILING_PAYLOAD"
	)

	// Build an asymmetric 16x8 image with distinct color quadrants (8x4 blocks so
	// JPEG 4:2:0 chroma subsampling preserves every corner color cleanly).
	baseImg := quadrantImage(16, 8)
	var baseBuf bytes.Buffer
	if err := jpeg.Encode(&baseBuf, baseImg, &jpeg.Options{Quality: 98}); err != nil {
		t.Fatalf("encode base jpeg: %v", err)
	}
	baseJPEG := baseBuf.Bytes()

	for _, byteOrder := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		boName := "LE"
		if byteOrder == binary.BigEndian {
			boName = "BE"
		}
		for orientation := uint16(1); orientation <= 8; orientation++ {
			t.Run(boName+"_orient_"+string(rune('0'+orientation)), func(t *testing.T) {
				t.Parallel()

				exifSeg := jpegSegment(0xe1, buildEXIFPayload(byteOrder, orientation, secretGPS+" "+secretCamera))
				xmpSeg := jpegSegment(0xe1, append([]byte("http://ns.adobe.com/xap/1.0/\x00"), secretXMP...))
				comSeg := jpegSegment(0xfe, []byte(secretCom))

				var dirty []byte
				dirty = append(dirty, baseJPEG[:2]...) // SOI
				dirty = append(dirty, exifSeg...)
				dirty = append(dirty, xmpSeg...)
				dirty = append(dirty, comSeg...)
				dirty = append(dirty, baseJPEG[2:]...)
				dirty = append(dirty, secretTrail...)

				originalCopy := slices.Clone(dirty)
				got, err := Validate(dirty, testLimits)
				if err != nil {
					t.Fatalf("Validate: %v", err)
				}
				if !bytes.Equal(dirty, originalCopy) {
					t.Fatal("Validate mutated input slice")
				}

				// 0% of metadata strings may remain in output bytes.
				for _, secret := range []string{secretGPS, secretCamera, secretXMP, secretCom, secretTrail, "Exif\x00\x00"} {
					if bytes.Contains(got.Data, []byte(secret)) {
						t.Errorf("cleaned JPEG still contains metadata %q", secret)
					}
				}
				// Ensure no APP1 (0xE1) or COM (0xFE) markers survive.
				if hasJPEGMarker(got.Data, 0xe1) || hasJPEGMarker(got.Data, 0xfe) {
					t.Errorf("cleaned JPEG still contains APP1 or COM marker")
				}

				// Output must decode cleanly and match post-orientation dimensions.
				wantW, wantH := 16, 8
				if orientation >= 5 {
					wantW, wantH = 8, 16
				}
				if got.Width != wantW || got.Height != wantH {
					t.Fatalf("dimensions = %dx%d, want %dx%d", got.Width, got.Height, wantW, wantH)
				}
				cfg, dec, err := image.DecodeConfig(bytes.NewReader(got.Data))
				if err != nil || dec != "jpeg" || cfg.Width != wantW || cfg.Height != wantH {
					t.Fatalf("DecodeConfig = (%+v, %q, %v), want jpeg %dx%d", cfg, dec, err, wantW, wantH)
				}
				decoded, err := jpeg.Decode(bytes.NewReader(got.Data))
				if err != nil {
					t.Fatalf("jpeg.Decode: %v", err)
				}
				// Verify orientation visually by checking where the red top-left corner landed.
				// Source red quadrant: x in [0..7], y in [0..3] (center at 2, 1).
				wantRedX, wantRedY := expectedCornerPoint(16, 8, orientation)
				r, g, b, _ := decoded.At(wantRedX, wantRedY).RGBA()
				if r>>8 < 180 || g>>8 > 80 || b>>8 > 80 {
					t.Errorf("orientation %d: expected red quadrant at (%d,%d), got rgb(%d,%d,%d)",
						orientation, wantRedX, wantRedY, r>>8, g>>8, b>>8)
				}
			})
		}
	}

	// Malformed EXIF payload should not break decoding; metadata is still stripped.
	t.Run("malformed EXIF still stripped", func(t *testing.T) {
		t.Parallel()
		badExif := jpegSegment(0xe1, append([]byte("Exif\x00\x00II\x2a\x00\xff\xff\xff\xff"), secretGPS...))
		dirty := append(append(slices.Clone(baseJPEG[:2]), badExif...), baseJPEG[2:]...)
		got, err := Validate(dirty, testLimits)
		if err != nil {
			t.Fatalf("Validate: %v", err)
		}
		if bytes.Contains(got.Data, []byte(secretGPS)) {
			t.Error("malformed EXIF secret survived")
		}
		if got.Width != 16 || got.Height != 8 {
			t.Errorf("dimensions = %dx%d, want 16x8", got.Width, got.Height)
		}
	})
}

func TestStripPNGMetadata(t *testing.T) {
	t.Parallel()

	const (
		secretEXIF    = "PNG_EXIF_GPS_LAT_7.7956_LON_110.3695"
		secretText    = "Author\x00SECRET_CAMERA_PHONE_USER"
		secretZTxt    = "Description\x00\x00SECRET_ZTXT_METADATA"
		secretITxt    = "XML:com.adobe.xmp\x00\x00\x00\x00\x00SECRET_ITXT_XMP"
		secretPrivate = "SECRET_PRIVATE_PNG_CHUNK"
		secretTrail   = "SECRET_TRAILING_AFTER_IEND"
	)

	cleanPNG := encodePNG(t, 8, 6)
	// Insert metadata chunks right before IEND (the last 12 bytes of cleanPNG).
	iendOffset := len(cleanPNG) - 12
	var dirty []byte
	dirty = append(dirty, cleanPNG[:iendOffset]...)
	dirty = append(dirty, pngChunk("sRGB", []byte{0})...) // safe rendering chunk: kept
	dirty = append(dirty, pngChunk("eXIf", []byte(secretEXIF))...)
	dirty = append(dirty, pngChunk("tEXt", []byte(secretText))...)
	dirty = append(dirty, pngChunk("zTXt", []byte(secretZTxt))...)
	dirty = append(dirty, pngChunk("iTXt", []byte(secretITxt))...)
	dirty = append(dirty, pngChunk("tIME", []byte{0x07, 0xea, 12, 20, 10, 30, 0})...)
	dirty = append(dirty, pngChunk("pRvt", []byte(secretPrivate))...)
	dirty = append(dirty, cleanPNG[iendOffset:]...)
	dirty = append(dirty, secretTrail...)

	originalCopy := slices.Clone(dirty)
	got, err := Validate(dirty, testLimits)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if !bytes.Equal(dirty, originalCopy) {
		t.Fatal("Validate mutated input slice")
	}

	for _, secret := range []string{secretEXIF, secretText, secretZTxt, secretITxt, secretPrivate, secretTrail} {
		if bytes.Contains(got.Data, []byte(secret)) {
			t.Errorf("cleaned PNG still contains metadata %q", secret)
		}
	}
	for _, forbiddenChunk := range []string{"eXIf", "tEXt", "zTXt", "iTXt", "tIME", "pRvt"} {
		if bytes.Contains(got.Data, []byte(forbiddenChunk)) {
			t.Errorf("cleaned PNG still contains chunk %q", forbiddenChunk)
		}
	}
	if !bytes.Contains(got.Data, []byte("sRGB")) {
		t.Error("cleaned PNG dropped safe sRGB rendering chunk")
	}

	cfg, dec, err := image.DecodeConfig(bytes.NewReader(got.Data))
	if err != nil || dec != "png" || cfg.Width != 8 || cfg.Height != 6 {
		t.Fatalf("DecodeConfig = (%+v, %q, %v), want png 8x6", cfg, dec, err)
	}
	decoded, err := png.Decode(bytes.NewReader(got.Data))
	if err != nil {
		t.Fatalf("png.Decode: %v", err)
	}
	if gotColor := color.RGBAModel.Convert(decoded.At(0, 0)); gotColor != (color.RGBA{R: 31, G: 78, B: 70, A: 255}) {
		t.Errorf("pixel(0,0) = %v, want {31 78 70 255}", gotColor)
	}

	// Corrupted CRC on a retained chunk must be rejected.
	corrupt := slices.Clone(cleanPNG)
	corrupt[len(corrupt)-1] ^= 0xff // flip last byte of IEND CRC
	if _, err := Validate(corrupt, testLimits); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("corrupt PNG CRC err = %v, want ErrValidation", err)
	}
}

func TestStripWebPMetadata(t *testing.T) {
	t.Parallel()

	const (
		// Odd-length payloads exercise RIFF chunk padding adjustments as well.
		secretEXIF  = "WEBP_EXIF_GPS_LAT_6.2088_LON_106.8456!"
		secretXMP   = "<x:xmpmeta>WEBP_SECRET_CAMERA_XMP</x:xmpmeta>"
		secretJunk  = "WEBP_UNKNOWN_METADATA_CHUNK"
		secretTrail = "WEBP_TRAILING_GARBAGE"
	)

	// Build a valid 1x1 VP8L extended WebP carrying VP8X (EXIF+XMP+Alpha flags),
	// a real decodable 1x1 lossless VP8L bitstream, plus EXIF, XMP, and JUNK chunks.
	vp8xPayload := make([]byte, 10)
	vp8xPayload[0] = webpFlagEXIF | webpFlagXMP | (1 << 4) // EXIF + XMP + Alpha
	// Canvas width=1, height=1 (stored as minus one -> 0, 0).
	vp8lPayload := realLossless1x1WebPPayload()

	dirty := riff(
		chunk("VP8X", vp8xPayload),
		chunk("VP8L", vp8lPayload),
		chunk("EXIF", []byte(secretEXIF)),
		chunk("XMP ", []byte(secretXMP)),
		chunk("JUNK", []byte(secretJunk)),
	)
	dirty = append(dirty, secretTrail...)

	originalCopy := slices.Clone(dirty)
	got, err := Validate(dirty, testLimits)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if !bytes.Equal(dirty, originalCopy) {
		t.Fatal("Validate mutated input slice")
	}

	for _, secret := range []string{secretEXIF, secretXMP, secretJunk, secretTrail} {
		if bytes.Contains(got.Data, []byte(secret)) {
			t.Errorf("cleaned WebP still contains metadata %q", secret)
		}
	}
	for _, forbiddenChunk := range []string{"EXIF", "XMP ", "JUNK"} {
		if bytes.Contains(got.Data, []byte(forbiddenChunk)) {
			t.Errorf("cleaned WebP still contains chunk %q", forbiddenChunk)
		}
	}

	// Verify RIFF size header matches exact output length minus 8.
	if gotSize, wantSize := binary.LittleEndian.Uint32(got.Data[4:8]), uint32(len(got.Data)-8); gotSize != wantSize {
		t.Errorf("RIFF size header = %d, want %d", gotSize, wantSize)
	}
	// Verify VP8X cleared EXIF (bit 3) and XMP (bit 2) flags while preserving Alpha (bit 4).
	if string(got.Data[12:16]) != "VP8X" {
		t.Fatalf("first chunk = %q, want VP8X", string(got.Data[12:16]))
	}
	gotFlags := got.Data[20]
	if gotFlags&(webpFlagEXIF|webpFlagXMP) != 0 {
		t.Errorf("VP8X flags = 0x%02x, EXIF/XMP bits were not cleared", gotFlags)
	}
	if gotFlags&(1<<4) == 0 {
		t.Errorf("VP8X flags = 0x%02x, Alpha bit was unexpectedly cleared", gotFlags)
	}

	cfg, dec, err := image.DecodeConfig(bytes.NewReader(got.Data))
	if err != nil || dec != "webp" || cfg.Width != 1 || cfg.Height != 1 {
		t.Fatalf("DecodeConfig = (%+v, %q, %v), want webp 1x1", cfg, dec, err)
	}
	decoded, err := webp.Decode(bytes.NewReader(got.Data))
	if err != nil {
		t.Fatalf("webp.Decode: %v", err)
	}
	if decoded.Bounds().Dx() != 1 || decoded.Bounds().Dy() != 1 {
		t.Errorf("decoded bounds = %v, want 1x1", decoded.Bounds())
	}
	if gotColor := color.RGBAModel.Convert(decoded.At(0, 0)); gotColor != (color.RGBA{R: 31, G: 78, B: 70, A: 255}) {
		t.Errorf("webp pixel(0,0) = %v, want {31 78 70 255}", gotColor)
	}
}

func TestValidateOutputRespectsMaxBytes(t *testing.T) {
	t.Parallel()

	// Encode a small valid JPEG at minimal quality and give MaxBytes equal to
	// a tiny limit smaller than any re-encoded JPEG output.
	var tiny bytes.Buffer
	if err := jpeg.Encode(&tiny, quadrantImage(16, 16), &jpeg.Options{Quality: 10}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	// Limit large enough for raw input? If re-encoded output exceeds MaxBytes,
	// Validate must refuse instead of returning an oversized payload.
	tight := Limits{MaxBytes: len(tiny.Bytes()), MaxDimension: 64}
	got, err := Validate(tiny.Bytes(), tight)
	if err == nil && len(got.Data) > tight.MaxBytes {
		t.Fatalf("Validate returned %d bytes exceeding MaxBytes %d", len(got.Data), tight.MaxBytes)
	}
	if err != nil && !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf("Validate err = %v, want ErrValidation or nil within limit", err)
	}
}

// ---- metadata fixture helpers ----

func quadrantImage(width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			switch {
			case x < width/2 && y < height/2:
				img.Set(x, y, color.RGBA{R: 220, G: 20, B: 20, A: 255}) // top-left: red
			case x >= width/2 && y < height/2:
				img.Set(x, y, color.RGBA{R: 20, G: 200, B: 20, A: 255}) // top-right: green
			case x < width/2 && y >= height/2:
				img.Set(x, y, color.RGBA{R: 20, G: 20, B: 220, A: 255}) // bottom-left: blue
			default:
				img.Set(x, y, color.RGBA{R: 220, G: 220, B: 20, A: 255}) // bottom-right: yellow
			}
		}
	}
	return img
}

func expectedCornerPoint(w, h int, orientation uint16) (int, int) {
	// Source sample well inside the top-left red quadrant.
	sx, sy := 2, 1
	switch orientation {
	case 2:
		return w - 1 - sx, sy
	case 3:
		return w - 1 - sx, h - 1 - sy
	case 4:
		return sx, h - 1 - sy
	case 5:
		return sy, sx
	case 6:
		return h - 1 - sy, sx
	case 7:
		return h - 1 - sy, w - 1 - sx
	case 8:
		return sy, w - 1 - sx
	default:
		return sx, sy
	}
}

func jpegSegment(marker byte, payload []byte) []byte {
	var out bytes.Buffer
	out.Write([]byte{0xff, marker})
	var lenBuf [2]byte
	binary.BigEndian.PutUint16(lenBuf[:], uint16(len(payload)+2))
	out.Write(lenBuf[:])
	out.Write(payload)
	return out.Bytes()
}

func buildEXIFPayload(bo binary.ByteOrder, orientation uint16, extraText string) []byte {
	var tiff bytes.Buffer
	if bo == binary.LittleEndian {
		tiff.WriteString("II")
	} else {
		tiff.WriteString("MM")
	}
	var u16 [2]byte
	var u32 [4]byte

	bo.PutUint16(u16[:], 0x002a)
	tiff.Write(u16[:])
	bo.PutUint32(u32[:], 8) // IFD0 offset
	tiff.Write(u32[:])

	// 2 entries: Make (0x010f) pointing to extraText, and Orientation (0x0112).
	bo.PutUint16(u16[:], 2)
	tiff.Write(u16[:])

	// Entry 1: ImageDescription (0x010e), ASCII (2), offset right after IFD0.
	textBytes := append([]byte(extraText), 0)
	textOffset := uint32(8 + 2 + 2*12 + 4)
	bo.PutUint16(u16[:], 0x010e)
	tiff.Write(u16[:])
	bo.PutUint16(u16[:], 2) // ASCII
	tiff.Write(u16[:])
	bo.PutUint32(u32[:], uint32(len(textBytes)))
	tiff.Write(u32[:])
	bo.PutUint32(u32[:], textOffset)
	tiff.Write(u32[:])

	// Entry 2: Orientation (0x0112), SHORT (3), count 1, inline value.
	bo.PutUint16(u16[:], 0x0112)
	tiff.Write(u16[:])
	bo.PutUint16(u16[:], 3) // SHORT
	tiff.Write(u16[:])
	bo.PutUint32(u32[:], 1)
	tiff.Write(u32[:])
	bo.PutUint16(u16[:], orientation)
	tiff.Write(u16[:])
	tiff.Write([]byte{0, 0})

	// Next IFD offset = 0
	tiff.Write([]byte{0, 0, 0, 0})
	// Extra ASCII text payload
	tiff.Write(textBytes)

	return append([]byte("Exif\x00\x00"), tiff.Bytes()...)
}

func pngChunk(chunkType string, payload []byte) []byte {
	var out bytes.Buffer
	var u32 [4]byte
	binary.BigEndian.PutUint32(u32[:], uint32(len(payload)))
	out.Write(u32[:])
	out.WriteString(chunkType)
	out.Write(payload)
	crc := crc32.ChecksumIEEE(append([]byte(chunkType), payload...))
	binary.BigEndian.PutUint32(u32[:], crc)
	out.Write(u32[:])
	return out.Bytes()
}

func hasJPEGMarker(data []byte, target byte) bool {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return false
	}
	pos := 2
	for pos < len(data) {
		if data[pos] != 0xff {
			return false
		}
		for pos < len(data) && data[pos] == 0xff {
			pos++
		}
		if pos >= len(data) {
			return false
		}
		marker := data[pos]
		pos++
		if marker == 0xd9 || marker == 0xda {
			return false
		}
		if marker == 0x00 || marker == 0x01 || (marker >= 0xd0 && marker <= 0xd8) {
			continue
		}
		if marker == target {
			return true
		}
		if pos+2 > len(data) {
			return false
		}
		segLen := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(data) {
			return false
		}
		pos += segLen
	}
	return false
}

// realLossless1x1WebPPayload is a complete, decodable 1x1 lossless VP8L bitstream
// encoding RGBA(31, 78, 70, 255) using 1-symbol simple Huffman trees.
func realLossless1x1WebPPayload() []byte {
	return []byte{
		0x2f, 0x00, 0x00, 0x00, 0x00,
		0xa8, 0x53, 0x3f, 0x6a, 0xd4, 0xff, 0x02, 0x00,
	}
}
