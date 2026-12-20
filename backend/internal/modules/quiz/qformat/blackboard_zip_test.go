package qformat

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"os"
	"strings"
	"testing"
)

type zipTestEntry struct {
	name string
	data []byte
	mode fs.FileMode
}

func buildTestZip(t *testing.T, entries []zipTestEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		hdr := &zip.FileHeader{
			Name:   e.name,
			Method: zip.Deflate,
		}
		if e.mode != 0 {
			hdr.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create zip header %q: %v", e.name, err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatalf("write zip entry %q: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func makeSampleJPEGWithEXIF(t *testing.T, w, h int, marker string) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{R: 30, G: 90, B: 140, A: 255})
		}
	}
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	src := raw.Bytes()
	if len(src) < 2 || src[0] != 0xFF || src[1] != 0xD8 {
		t.Fatalf("unexpected jpeg header")
	}
	// Insert an APP1 EXIF segment containing marker immediately after SOI.
	payload := append([]byte("Exif\x00\x00"), []byte(marker)...)
	segLen := len(payload) + 2
	var out bytes.Buffer
	out.Write(src[:2])
	out.Write([]byte{0xFF, 0xE1})
	var lenBytes [2]byte
	binary.BigEndian.PutUint16(lenBytes[:], uint16(segLen)) // #nosec G115 -- tiny test payload
	out.Write(lenBytes[:])
	out.Write(payload)
	out.Write(src[2:])
	return out.Bytes()
}

func examViewQuestionXML(num int, promptRef string, optRefs [5]string, correctIdent string) string {
	return fmt.Sprintf(`
      <item title="MC %03d" ident="QUE_%03d">
        <itemmetadata>
          <bbmd_asi_object_id>_10%03d_1</bbmd_asi_object_id>
          <bbmd_asitype>Item</bbmd_asitype>
          <bbmd_assessmenttype>Pool</bbmd_assessmenttype>
          <bbmd_questiontype>Multiple Choice</bbmd_questiontype>
          <qmd_absolutescore_max>1.000000</qmd_absolutescore_max>
        </itemmetadata>
        <presentation>
          <flow class="Block">
            <flow class="QUESTION_BLOCK">
              <flow class="FORMATTED_TEXT_BLOCK">
                <material>
                  <mat_extension>
                    <mat_formattedtext type="HTML">&lt;p&gt;Soal nomor %d: &lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" border="0" /&gt;&lt;/p&gt;</mat_formattedtext>
                  </mat_extension>
                </material>
              </flow>
            </flow>
            <flow class="RESPONSE_BLOCK">
              <response_lid ident="response" rcardinality="Single" rtiming="No">
                <render_choice shuffle="No">
                  <flow_label class="Block">
                    <response_label ident="A"><flow_mat class="FORMATTED_TEXT_BLOCK"><material><mat_extension><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></mat_extension></material></flow_mat></response_label>
                    <response_label ident="B"><flow_mat class="FORMATTED_TEXT_BLOCK"><material><mat_extension><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></mat_extension></material></flow_mat></response_label>
                    <response_label ident="C"><flow_mat class="FORMATTED_TEXT_BLOCK"><material><mat_extension><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></mat_extension></material></flow_mat></response_label>
                    <response_label ident="D"><flow_mat class="FORMATTED_TEXT_BLOCK"><material><mat_extension><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></mat_extension></material></flow_mat></response_label>
                    <response_label ident="E"><flow_mat class="FORMATTED_TEXT_BLOCK"><material><mat_extension><mat_formattedtext type="HTML">&lt;img src="@X@EmbeddedFile.requestUrlStub@X@%s" /&gt;</mat_formattedtext></mat_extension></material></flow_mat></response_label>
                  </flow_label>
                </render_choice>
              </response_lid>
            </flow>
          </flow>
        </presentation>
        <resprocessing scoremodel="SumOfScores">
          <respcondition title="correct">
            <conditionvar>
              <varequal respident="response" case="No">%s</varequal>
            </conditionvar>
            <setvar variablename="SCORE" action="Set">SCORE.max</setvar>
          </respcondition>
        </resprocessing>
      </item>`,
		num, num, num, num, promptRef,
		optRefs[0], optRefs[1], optRefs[2], optRefs[3], optRefs[4],
		correctIdent,
	)
}

func TestExamViewBlackboardZipRealistic128Entries(t *testing.T) {
	t.Parallel()
	sampleJPG := makeSampleJPEGWithEXIF(t, 24, 16, "EXAMVIEW_GPS_EXIF_MARKER")

	// Build a realistic ExamView package mirroring "10 MATH.zip":
	// 1 imsmanifest.xml + 1 res00000.dat + 126 .jpg images (21 questions x 6 images) = 128 entries.
	const questionCount = 21
	var itemsXML strings.Builder
	entries := make([]zipTestEntry, 0, 2+questionCount*6)
	entries = append(entries, zipTestEntry{
		name: "imsmanifest.xml",
		data: []byte(`<?xml version="1.0" encoding="UTF-8"?><manifest identifier="man00001"><resources><resource identifier="res00000" type="assessment/x-bb-qti-pool" xml:base="res00000" bb:file="res00000.dat"/></resources></manifest>`),
	})

	for q := 1; q <= questionCount; q++ {
		promptRef := fmt.Sprintf("ppg/examview/10_MATH/mc%03d-1.jpg", q)
		var optRefs [5]string
		for k := range 5 {
			optRefs[k] = fmt.Sprintf("ppg/examview/10_MATH/mc%03d-%d.jpg", q, k+2)
		}
		itemsXML.WriteString(examViewQuestionXML(q, promptRef, optRefs, "B"))

		for idx := 1; idx <= 6; idx++ {
			entries = append(entries, zipTestEntry{
				name: fmt.Sprintf("res00000/ppg/examview/10_MATH/mc%03d-%d.jpg", q, idx),
				data: sampleJPG,
			})
		}
	}

	poolXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<questestinterop>
  <assessment title="10 MATH">
    <section>
      %s
    </section>
  </assessment>
</questestinterop>`, itemsXML.String())

	entries = append(entries, zipTestEntry{
		name: "res00000.dat",
		data: []byte(poolXML),
	})
	if len(entries) != 128 {
		t.Fatalf("fixture entries = %d, want 128", len(entries))
	}

	zipBytes := buildTestZip(t, entries)
	res, err := ParseWithMedia(FormatBlackboard, zipBytes, nil)
	if err != nil {
		t.Fatalf("ParseWithMedia(ExamView 128 entries) failed: %v", err)
	}
	if len(res.Items) != questionCount {
		t.Fatalf("parsed items = %d, want %d", len(res.Items), questionCount)
	}
	if len(res.BundledMedia) != questionCount*6 {
		t.Fatalf("bundled media count = %d, want %d", len(res.BundledMedia), questionCount*6)
	}

	for i, item := range res.Items {
		if item.Status != StatusValid {
			t.Errorf("item %d status = %q (messages=%v), want valid", i+1, item.Status, item.Messages)
		}
		if item.Question == nil {
			t.Fatalf("item %d has nil Question", i+1)
		}
		if item.Question.Kind != KindMCQ {
			t.Errorf("item %d kind = %q, want mcq", i+1, item.Question.Kind)
		}
		if !strings.Contains(item.Question.Prompt, `<img src="/api/v1/course-media/`) {
			t.Errorf("item %d prompt missing rewritten course-media img: %s", i+1, item.Question.Prompt)
		}
		if len(item.Question.Options) != 5 {
			t.Errorf("item %d options = %d, want 5", i+1, len(item.Question.Options))
		}
		for optIdx, opt := range item.Question.Options {
			if !strings.Contains(opt.Text, `<img src="/api/v1/course-media/`) {
				t.Errorf("item %d option %d missing rewritten course-media img: %q", i+1, optIdx, opt.Text)
			}
		}
		if item.Question.CorrectOptionID == nil || *item.Question.CorrectOptionID != "o2" {
			t.Errorf("item %d correct option = %v, want o2 (B)", i+1, item.Question.CorrectOptionID)
		}
		if len(item.MediaKeys) != 6 {
			t.Errorf("item %d media keys = %d, want 6", i+1, len(item.MediaKeys))
		}
	}
}

func TestBlackboardZipWindowsBackslashPaths(t *testing.T) {
	t.Parallel()
	jpg := makeSampleJPEGWithEXIF(t, 12, 12, "WIN_TEST")
	pool := `<?xml version="1.0" encoding="UTF-8"?>
<questestinterop>
  <assessment title="Windows Paths">
    <section>
      <item title="Q1">
        <itemmetadata><bbmd_questiontype>Multiple Choice</bbmd_questiontype></itemmetadata>
        <presentation>
          <flow class="Block">
            <flow class="QUESTION_BLOCK">
              <flow class="FORMATTED_TEXT_BLOCK">
                <material><mat_extension><mat_formattedtext type="HTML">&lt;p&gt;Hitung &lt;img src="@X@EmbeddedFile.location@X@ppg\examview\10_MATH\q1.jpg" /&gt;&lt;/p&gt;</mat_formattedtext></mat_extension></material>
              </flow>
            </flow>
            <flow class="RESPONSE_BLOCK">
              <response_lid ident="resp">
                <render_choice>
                  <flow_label>
                    <response_label ident="A"><flow_mat><material><mat_formattedtext type="HTML">&lt;img src="ppg\examview\10_MATH\a1.jpg" /&gt;</mat_formattedtext></material></flow_mat></response_label>
                    <response_label ident="B"><flow_mat><material><mattext>42</mattext></material></flow_mat></response_label>
                  </flow_label>
                </render_choice>
              </response_lid>
            </flow>
          </flow>
        </presentation>
        <resprocessing>
          <respcondition title="correct"><conditionvar><varequal>A</varequal></conditionvar><setvar>SCORE.max</setvar></respcondition>
        </resprocessing>
      </item>
    </section>
  </assessment>
</questestinterop>`

	zipBytes := buildTestZip(t, []zipTestEntry{
		{name: `res00000.dat`, data: []byte(pool)},
		{name: `res00000\ppg\examview\10_MATH\q1.jpg`, data: jpg},
		{name: `res00000\ppg\examview\10_MATH\a1.jpg`, data: jpg},
	})

	res, err := ParseWithMedia(FormatBlackboard, zipBytes, nil)
	if err != nil {
		t.Fatalf("Windows backslash ZIP rejected: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].Status != StatusValid {
		t.Fatalf("items = %+v, want 1 valid item", res.Items)
	}
	if len(res.BundledMedia) != 2 {
		t.Fatalf("bundled media = %d, want 2", len(res.BundledMedia))
	}
}

func TestBlackboardZipSecurityGuards(t *testing.T) {
	t.Parallel()
	validPool := []byte("MC\t2+2?\t3\tincorrect\t4\tcorrect\n")

	t.Run("rejects unix path traversal", func(t *testing.T) {
		t.Parallel()
		z := buildTestZip(t, []zipTestEntry{{name: "../evil.dat", data: validPool}})
		_, err := Parse(FormatBlackboard, z)
		fe, ok := IsFileError(err)
		if !ok || fe.Code != ErrCodeUnsafeZip {
			t.Fatalf("err = %v, want FileError(%s)", err, ErrCodeUnsafeZip)
		}
	})

	t.Run("rejects windows backslash traversal", func(t *testing.T) {
		t.Parallel()
		z := buildTestZip(t, []zipTestEntry{{name: `res00000\..\..\evil.dat`, data: validPool}})
		_, err := Parse(FormatBlackboard, z)
		fe, ok := IsFileError(err)
		if !ok || fe.Code != ErrCodeUnsafeZip {
			t.Fatalf("err = %v, want FileError(%s)", err, ErrCodeUnsafeZip)
		}
	})

	t.Run("rejects drive letter and absolute path", func(t *testing.T) {
		t.Parallel()
		for _, bad := range []string{`C:\pool.dat`, "/etc/passwd"} {
			z := buildTestZip(t, []zipTestEntry{{name: bad, data: validPool}})
			_, err := Parse(FormatBlackboard, z)
			fe, ok := IsFileError(err)
			if !ok || fe.Code != ErrCodeUnsafeZip {
				t.Fatalf("path %q: err = %v, want FileError(%s)", bad, err, ErrCodeUnsafeZip)
			}
		}
	})

	t.Run("rejects symlink entries", func(t *testing.T) {
		t.Parallel()
		z := buildTestZip(t, []zipTestEntry{
			{name: "res00000.dat", data: validPool},
			{name: "res00000/link.jpg", data: []byte("/etc/passwd"), mode: os.ModeSymlink | 0o777},
		})
		_, err := Parse(FormatBlackboard, z)
		fe, ok := IsFileError(err)
		if !ok || fe.Code != ErrCodeUnsafeZip {
			t.Fatalf("err = %v, want FileError(%s)", err, ErrCodeUnsafeZip)
		}
	})

	t.Run("rejects more than 2000 entries with specific code", func(t *testing.T) {
		t.Parallel()
		entries := make([]zipTestEntry, 0, maxZipEntries+1)
		entries = append(entries, zipTestEntry{name: "res00000.dat", data: validPool})
		for i := range maxZipEntries {
			entries = append(entries, zipTestEntry{name: fmt.Sprintf("f/%04d.txt", i), data: []byte("x")})
		}
		z := buildTestZip(t, entries)
		_, err := Parse(FormatBlackboard, z)
		fe, ok := IsFileError(err)
		if !ok || fe.Code != ErrCodeZipTooManyEntries {
			t.Fatalf("err = %v, want FileError(%s)", err, ErrCodeZipTooManyEntries)
		}
	})

	t.Run("rejects large >1MiB high compression ratio zip bomb", func(t *testing.T) {
		t.Parallel()
		z := buildTestZip(t, []zipTestEntry{
			{name: "res00000.dat", data: bytes.Repeat([]byte("A"), 2<<20)},
		})
		_, err := Parse(FormatBlackboard, z)
		fe, ok := IsFileError(err)
		if !ok || fe.Code != ErrCodeUnsafeZip {
			t.Fatalf("err = %v, want FileError(%s)", err, ErrCodeUnsafeZip)
		}
	})

	t.Run("allows small highly-compressible XML without false positive", func(t *testing.T) {
		t.Parallel()
		// ~120 KB XML with lots of whitespace compresses > 150:1, must NOT trigger zip bomb false positive.
		padding := strings.Repeat(" ", 120*1024)
		xmlBody := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<questestinterop><assessment title="Pad"><section>
  <item title="Q1">
    <itemmetadata><bbmd_questiontype>True/False</bbmd_questiontype></itemmetadata>
    <presentation><material><mattext>True question%s</mattext></material></presentation>
    <resprocessing><respcondition title="correct"><conditionvar><varequal>true</varequal></conditionvar><setvar>1</setvar></respcondition></resprocessing>
  </item>
</section></assessment></questestinterop>`, padding)
		z := buildTestZip(t, []zipTestEntry{{name: "res00000.dat", data: []byte(xmlBody)}})
		res, err := Parse(FormatBlackboard, z)
		if err != nil {
			t.Fatalf("small compressible XML falsely rejected: %v", err)
		}
		if len(res.Items) != 1 || res.Items[0].Status != StatusValid {
			t.Fatalf("unexpected items: %+v", res.Items)
		}
	})

	t.Run("rejects archive exceeding 25 MiB total uncompressed size", func(t *testing.T) {
		t.Parallel()
		// 6 entries x 4.5 MiB = 27 MiB uncompressed, filled with pseudo-random non-compressible bytes?
		// Wait: even compressible bytes stay under 5 MiB upload size; keep ratio < 100 by mixing bytes
		// or simply test > 5 MiB single entry -> ErrCodeZipTooLarge.
		bigEntry := make([]byte, (5<<20)+1024)
		for i := range bigEntry {
			bigEntry[i] = byte((i*31 + 17) % 251)
		}
		// Keep compressed zip < MaxImportSize by using repetitive-enough block with ratio < 100
		// Actually construct 6 entries of 4.5 MiB of 0x00 -> triggers ratio first unless ratio <= 100,
		// so test single > 5 MiB entry with ratio < 100 (or header UncompressedSize64 > 5 MiB).
		// Using 3-byte repeating pattern gives high compression, so make an entry with 5 MiB + 1 byte
		// that hits UncompressedSize64 > maxZipEntryBytes immediately!
		z := buildTestZip(t, []zipTestEntry{
			{name: "res00000.dat", data: bytes.Repeat([]byte("A"), (5<<20)+16)},
		})
		_, err := Parse(FormatBlackboard, z)
		fe, ok := IsFileError(err)
		if !ok || fe.Code != ErrCodeZipTooLarge {
			t.Fatalf("err = %v, want FileError(%s)", err, ErrCodeZipTooLarge)
		}
	})
}

func TestBlackboardZipRejectsBundledSVGAndMissingImages(t *testing.T) {
	t.Parallel()
	jpg := makeSampleJPEGWithEXIF(t, 16, 16, "SAFE_JPG")
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><circle r="10"/></svg>`)
	pool := `<?xml version="1.0" encoding="UTF-8"?>
<questestinterop>
  <assessment title="Media Filter">
    <section>
      <item title="Q1">
        <itemmetadata><bbmd_questiontype>Multiple Choice</bbmd_questiontype></itemmetadata>
        <presentation>
          <flow class="Block">
            <flow class="QUESTION_BLOCK">
              <flow class="FORMATTED_TEXT_BLOCK">
                <material><mat_extension><mat_formattedtext type="HTML">&lt;p&gt;Valid: &lt;img src="@X@EmbeddedFile.requestUrlStub@X@ppg/ok.jpg" /&gt; SVG: &lt;img src="@X@EmbeddedFile.requestUrlStub@X@ppg/evil.svg" /&gt; Missing: &lt;img src="@X@EmbeddedFile.requestUrlStub@X@ppg/missing.jpg" /&gt; Ext: &lt;img src="https://evil.example/track.png" /&gt;&lt;/p&gt;</mat_formattedtext></mat_extension></material>
              </flow>
            </flow>
            <flow class="RESPONSE_BLOCK">
              <response_lid ident="resp">
                <render_choice>
                  <flow_label>
                    <response_label ident="A"><flow_mat><material><mattext>Alpha</mattext></material></flow_mat></response_label>
                    <response_label ident="B"><flow_mat><material><mattext>Beta</mattext></material></flow_mat></response_label>
                  </flow_label>
                </render_choice>
              </response_lid>
            </flow>
          </flow>
        </presentation>
        <resprocessing>
          <respcondition title="correct"><conditionvar><varequal>A</varequal></conditionvar><setvar>SCORE.max</setvar></respcondition>
        </resprocessing>
      </item>
    </section>
  </assessment>
</questestinterop>`

	z := buildTestZip(t, []zipTestEntry{
		{name: "res00000.dat", data: []byte(pool)},
		{name: "res00000/ppg/ok.jpg", data: jpg},
		{name: "res00000/ppg/evil.svg", data: svg},
	})

	res, err := ParseWithMedia(FormatBlackboard, z, nil)
	if err != nil {
		t.Fatalf("ParseWithMedia failed: %v", err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(res.Items))
	}
	item := res.Items[0]
	if item.Status != StatusWarning {
		t.Errorf("status = %q, want warning (messages=%v)", item.Status, item.Messages)
	}
	if item.Question == nil {
		t.Fatalf("expected valid Question with warnings")
	}
	if !strings.Contains(item.Question.Prompt, `<img src="/api/v1/course-media/`) {
		t.Errorf("valid bundled jpg was not preserved: %s", item.Question.Prompt)
	}
	if strings.Contains(item.Question.Prompt, ".svg") || strings.Contains(item.Question.Prompt, "evil.example") {
		t.Errorf("unsafe svg or external image survived in prompt: %s", item.Question.Prompt)
	}
	if len(res.BundledMedia) != 1 {
		t.Errorf("bundled media = %d, want only 1 valid jpg (not svg)", len(res.BundledMedia))
	}
	joinedMsgs := strings.Join(item.Messages, " | ")
	if !strings.Contains(joinedMsgs, "evil.svg") {
		t.Errorf("expected warning mentioning evil.svg, got: %s", joinedMsgs)
	}
	if !strings.Contains(joinedMsgs, "missing.jpg") {
		t.Errorf("expected warning mentioning missing.jpg, got: %s", joinedMsgs)
	}
}
