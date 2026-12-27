package imsmanifest_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip/pkgziptest"
)

func readSCORM(t *testing.T, manifest string, files ...string) (imsmanifest.SCORMManifest, error) {
	t.Helper()
	entries := []entry{{Name: imsmanifest.FileName, Body: manifest}}
	for _, name := range files {
		entries = append(entries, entry{Name: name, Body: "x"})
	}
	raw := pkgziptest.Zip(t, entries...)
	archive, err := pkgzip.Open(bytes.NewReader(raw), int64(len(raw)), pkgzip.DefaultLimits(25<<20))
	if err != nil {
		t.Fatalf("pkgzip.Open: %v", err)
	}
	return imsmanifest.ReadSCORM(archive)
}

func ptr[T any](v T) *T { return &v }

func TestReadSCORM12(t *testing.T) {
	t.Parallel()
	got, err := readSCORM(t, `<?xml version="1.0" encoding="ISO-8859-1"?>
<manifest identifier="M" version="1.1" xmlns="http://www.imsproject.org/xsd/imscp_rootv1p1p2"
  xmlns:adlcp="http://www.adlnet.org/xsd/adlcp_rootv1p2">
  <metadata><schema>ADL SCORM</schema><schemaversion>1.2</schemaversion></metadata>
  <organizations default="O"><organization identifier="O"><title>Keselamatan Lab</title>
    <item identifier="unit"><title>Unit 1</title>
      <item identifier="intro" identifierref="ASSET"><title>Pengantar</title></item>
      <item identifier="quiz" identifierref="SCO"><title>Kuis</title>
        <adlcp:masteryscore> 80 </adlcp:masteryscore>
        <adlcp:maxtimeallowed>00:30:00</adlcp:maxtimeallowed>
        <adlcp:timelimitaction>Exit,No Message</adlcp:timelimitaction>
        <adlcp:datafromlms>level=2&amp;x=&lt;/script&gt;</adlcp:datafromlms>
      </item>
      <item identifier="odd" identifierref="SCO"><title>Aneh</title>
        <adlcp:masteryscore>banyak</adlcp:masteryscore><adlcp:timelimitaction>explode</adlcp:timelimitaction>
      </item>
      <item identifier="pdf" identifierref="PDF"><title>Lembar</title></item>
    </item>
  </organization></organizations>
  <resources>
    <resource identifier="ASSET" type="webcontent" adlcp:scormtype="asset" href="intro.html"/>
    <resource identifier="SCO" type="webcontent" adlcp:scormtype="sco" href="quiz/index.html?m=1"><file href="quiz/index.html"/></resource>
    <resource identifier="PDF" type="webcontent" adlcp:scormtype="sco" href="lembar.pdf"/>
  </resources>
</manifest>`, "intro.html", "quiz/index.html", "lembar.pdf")
	if err != nil {
		t.Fatalf("ReadSCORM: %v", err)
	}
	none := []imsmanifest.SCORMItem{}
	want := imsmanifest.SCORMManifest{Version: "1.2", Title: "Keselamatan Lab", Items: []imsmanifest.SCORMItem{
		{ID: "unit", Title: "Unit 1", Items: []imsmanifest.SCORMItem{
			{ID: "intro", Title: "Pengantar", Href: "intro.html", Items: none},
			{ID: "quiz", Title: "Kuis", Href: "quiz/index.html?m=1", Items: none, SCO: &imsmanifest.SCO{
				LaunchData: "level=2&x=</script>", MasteryScore: ptr(80.0), MaxTimeAllowed: "00:30:00", TimeLimitAction: "exit,no message",
			}},
			{ID: "odd", Title: "Aneh", Href: "quiz/index.html?m=1", Items: none, SCO: &imsmanifest.SCO{}},
			// A PDF cannot reach the runtime, whatever the manifest says of it.
			{ID: "pdf", Title: "Lembar", Href: "lembar.pdf", Items: none},
		}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ReadSCORM =\n%+v\nwant\n%+v", got, want)
	}
	if scos := imsmanifest.SCOs(got.Items); len(scos) != 2 || scos[0].ID != "quiz" || scos[1].ID != "odd" {
		t.Errorf("SCOs = %+v", scos)
	}
	if pages := imsmanifest.Launchable(got.Items); len(pages) != 4 || pages[0].ID != "intro" {
		t.Errorf("Launchable = %+v", pages)
	}

	// The tree is stored as JSON.
	raw, err := json.Marshal(got.Items)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var stored []imsmanifest.SCORMItem
	if err = json.Unmarshal(raw, &stored); err != nil || len(imsmanifest.SCOs(stored)) != 2 {
		t.Errorf("stored tree = %+v, %v", stored, err)
	}
}

// scorm2004 is a manifest with one item that opens index.html.
func scorm2004(version, item string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<manifest identifier="M" xmlns="http://www.imsglobal.org/xsd/imscp_v1p1" xmlns:adlcp="http://www.adlnet.org/xsd/adlcp_v1p3"
  xmlns:adlseq="http://www.adlnet.org/xsd/adlseq_v1p3" xmlns:imsss="http://www.imsglobal.org/xsd/imsss">
  <metadata><schema>ADL SCORM</schema>` + version + `</metadata>
  <organizations default="O"><organization identifier="O"><title>Paket</title>
    <item identifier="sco" identifierref="R"><title>SCO</title>` + item + `</item></organization></organizations>
  <resources><resource identifier="R" type="webcontent" adlcp:scormType="sco" href="index.html"/></resources>
</manifest>`
}

func TestReadSCORM2004(t *testing.T) {
	t.Parallel()
	const (
		third  = `<schemaversion>2004 3rd Edition</schemaversion>`
		fourth = `<schemaversion>2004 4th Edition</schemaversion>`
	)
	sequencing := func(objective string) string {
		return `<imsss:sequencing><imsss:limitConditions attemptAbsoluteDurationLimit="PT30M"/><imsss:objectives>` +
			objective + `</imsss:objectives></imsss:sequencing>`
	}
	for name, tt := range map[string]struct {
		version, item string
		want          imsmanifest.SCO
	}{
		"3rd Edition": {third, `<adlcp:dataFromLMS>tahap=1</adlcp:dataFromLMS><adlcp:timeLimitAction>continue,message</adlcp:timeLimitAction>
			<adlcp:completionThreshold>0.75</adlcp:completionThreshold>` +
			sequencing(`<imsss:primaryObjective objectiveID="P" satisfiedByMeasure="true"><imsss:minNormalizedMeasure>0.6</imsss:minNormalizedMeasure></imsss:primaryObjective>`),
			imsmanifest.SCO{
				LaunchData: "tahap=1", PassingScore: ptr(0.6), CompletionThreshold: ptr(0.75),
				MaxTimeAllowed: "PT30M", TimeLimitAction: "continue,message",
			}},
		"4th Edition": {fourth, `<adlcp:completionThreshold completedByMeasure="true" minProgressMeasure="0.5"/>` +
			sequencing(`<imsss:primaryObjective satisfiedByMeasure="1"/>`),
			imsmanifest.SCO{PassingScore: ptr(1.0), CompletionThreshold: ptr(0.5), MaxTimeAllowed: "PT30M"}},
		"not by measure": {fourth, `<adlcp:completionThreshold completedByMeasure="false" minProgressMeasure="0.5"/>` +
			sequencing(`<imsss:primaryObjective satisfiedByMeasure="false"><imsss:minNormalizedMeasure>0.6</imsss:minNormalizedMeasure></imsss:primaryObjective>`),
			imsmanifest.SCO{MaxTimeAllowed: "PT30M"}},
		"CAM 1.3":         {`<schemaversion>CAM 1.3</schemaversion>`, "", imsmanifest.SCO{}},
		"by namespace":    {"", "", imsmanifest.SCO{}},
		"out of range":    {third, `<adlcp:completionThreshold>7</adlcp:completionThreshold>`, imsmanifest.SCO{}},
		"unknown edition": {`<schemaversion>5.0</schemaversion>`, "", imsmanifest.SCO{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := readSCORM(t, scorm2004(tt.version, tt.item), "index.html")
			if err != nil {
				t.Fatalf("ReadSCORM: %v", err)
			}
			scos := imsmanifest.SCOs(got.Items)
			if got.Version != "2004" || len(scos) != 1 || !reflect.DeepEqual(*scos[0].SCO, tt.want) {
				t.Errorf("ReadSCORM = %s %+v, want %+v", got.Version, scos, tt.want)
			}
		})
	}
}

func TestReadSCORMRefuses(t *testing.T) {
	t.Parallel()
	valid := scorm2004(`<schemaversion>2004 4th Edition</schemaversion>`, "")
	for name, tt := range map[string]struct {
		manifest, code string
		files          []string
	}{
		"plain content package": {
			pkgziptest.Manifest("IMS", `<item identifier="a" identifierref="R"/>`, `<resource identifier="R" href="index.html"/>`),
			pkgzip.CodeNotSCORM, []string{"index.html"},
		},
		"only assets": {strings.Replace(valid, `scormType="sco"`, `scormType="asset"`, 1), pkgzip.CodeNoSCO, []string{"index.html"}},
		"no type":     {strings.Replace(valid, `adlcp:scormType="sco"`, "", 1), pkgzip.CodeNoSCO, []string{"index.html"}},
		"not a page":  {strings.Replace(valid, `href="index.html"`, `href="film.mp4"`, 1), pkgzip.CodeNoSCO, []string{"film.mp4"}},
		"no page":     {strings.Replace(valid, `href="index.html"`, "", 1), pkgzip.CodeNoSCO, []string{"index.html"}},
		"no items": {
			strings.Replace(valid, `identifierref="R"`, "", 1), pkgzip.CodeNoSCO, []string{"index.html"},
		},
		"missing entry":  {valid, pkgzip.CodeBrokenReference, []string{"other.html"}},
		"outside":        {strings.Replace(valid, `href="index.html"`, `href="https://example.com/sco.html"`, 1), pkgzip.CodeBrokenReference, []string{"index.html"}},
		"above the root": {strings.Replace(valid, `href="index.html"`, `href="../index.html"`, 1), pkgzip.CodeUnsafePath, []string{"index.html"}},
		"external entity": {
			strings.Replace(valid, `<manifest `, `<!DOCTYPE manifest [<!ENTITY x SYSTEM "file:///etc/passwd">]><manifest `, 1),
			pkgzip.CodeUnsafeXML, []string{"index.html"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := readSCORM(t, tt.manifest, tt.files...)
			var invalid *apperr.ValidationError
			if !errors.As(err, &invalid) || invalid.Code != tt.code || invalid.Fields["file"] == "" {
				t.Errorf("ReadSCORM = %v, want code %s on the field file", err, tt.code)
			}
		})
	}
}
