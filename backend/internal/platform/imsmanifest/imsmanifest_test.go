package imsmanifest_test

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip/pkgziptest"
)

type (
	entry = pkgziptest.Entry
	item  = imsmanifest.Item
)

func read(t *testing.T, manifest string, files ...string) (imsmanifest.Manifest, error) {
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
	return imsmanifest.Read(archive)
}

func TestReadBuildsTheTree(t *testing.T) {
	t.Parallel()
	got, err := read(t, `<?xml version="1.0" encoding="UTF-8"?>
<manifest identifier="M" xmlns="http://www.imsglobal.org/xsd/imscp_v1p1" xmlns:adlcp="http://www.adlnet.org/xsd/adlcp_rootv1p2" xml:base="content/">
  <metadata><schema>IMS Content</schema></metadata>
  <organizations default="second">
    <organization identifier="first"><title>Not this one</title><item identifier="x" identifierref="R1"><title>X</title></item></organization>
    <organization identifier="second">
      <title>  Fotosintesis
        dasar </title>
      <item identifier="unit1"><title>Unit 1</title>
        <item identifier="p1" identifierref="R1" parameters="?mode=a&amp;b=1"><title>Pengantar</title></item>
        <item identifier="hidden" isvisible="false"><title>Hidden</title>
          <item identifier="p2" identifierref="R2" parameters="#bagian"><title>Übung</title></item>
        </item>
        <item identifier="p1" identifierref="R1"><title></title></item>
      </item>
      <item identifier="empty"><title>Nothing below</title></item>
      <item identifierref="R3"><title>No identifier</title></item>
    </organization>
  </organizations>
  <resources xml:base="unit/">
    <resource identifier="R1" type="webcontent" href="Page%201.html"><file href="Page%201.html"/><file href="css/s.css"/></resource>
    <resource identifier="R2" type="webcontent" xml:base="deep" href="Übung.html?q=1#top"/>
    <resource identifier="R3" type="webcontent" adlcp:scormtype="sco" href="IMG.PNG"/>
  </resources>
</manifest>`, "content/unit/Page 1.html", "content/unit/css/s.css", "content/unit/deep/Übung.html", "content/unit/img.png")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	want := imsmanifest.Manifest{
		Title: "Fotosintesis dasar",
		Entry: "content/unit/Page%201.html?mode=a&b=1",
		Items: []item{
			{ID: "unit1", Title: "Unit 1", Items: []item{
				{ID: "p1", Title: "Pengantar", Href: "content/unit/Page%201.html?mode=a&b=1", Items: []item{}},
				{ID: "p2", Title: "Übung", Href: "content/unit/deep/%C3%9Cbung.html?q=1#bagian", Items: []item{}},
				{ID: "p1-2", Title: "Page 1.html", Href: "content/unit/Page%201.html", Items: []item{}},
			}},
			{ID: "item", Title: "No identifier", Href: "content/unit/img.png", Items: []item{}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Read =\n%+v\nwant\n%+v", got, want)
	}
	if pages := imsmanifest.Pages(got.Items); len(pages) != 4 || pages[1].ID != "p2" || pages[3].ID != "item" {
		t.Errorf("Pages = %+v", pages)
	}
}

func TestReadListsPagesWithoutOrganization(t *testing.T) {
	t.Parallel()
	got, err := read(t, `<manifest><metadata><lom><general><title><langstring>Judul</langstring></title></general></lom></metadata><organizations/>
<resources><resource identifier="a" href="a.html"/><resource identifier="s" href="s.css"/><resource identifier="b" href="b.html"/></resources></manifest>`,
		"a.html", "b.html", "s.css")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	want := imsmanifest.Manifest{Title: "Judul", Entry: "a.html", Items: []item{
		{ID: "a", Title: "a.html", Href: "a.html"}, {ID: "b", Title: "b.html", Href: "b.html"},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v, want %+v", got, want)
	}
}

func TestReadRejects(t *testing.T) {
	t.Parallel()
	const page = `<item identifier="i" identifierref="R"><title>Page</title></item>`
	resource := func(href string) string {
		return pkgziptest.Manifest("T", page, `<resource identifier="R" href="`+href+`"/>`)
	}
	for name, tt := range map[string]struct{ manifest, code string }{
		"missing file":        {resource("missing.html"), pkgzip.CodeBrokenReference},
		"javascript":          {resource("javascript:alert(1)"), pkgzip.CodeBrokenReference},
		"javascript in case":  {resource(" JaVaScRiPt:alert(1)"), pkgzip.CodeBrokenReference},
		"data":                {resource("data:text/html,x"), pkgzip.CodeBrokenReference},
		"https":               {resource("https://example.com/a.html"), pkgzip.CodeBrokenReference},
		"other host":          {resource("//example.com/a.html"), pkgzip.CodeBrokenReference},
		"traversal":           {resource("../a.html"), pkgzip.CodeUnsafePath},
		"escaped traversal":   {resource("%2e%2e/a.html"), pkgzip.CodeUnsafePath},
		"escaped backslash":   {resource("..%5Ca.html"), pkgzip.CodeUnsafePath},
		"absolute":            {resource("/a.html"), pkgzip.CodeUnsafePath},
		"type not shown":      {resource("a.xsd"), pkgzip.CodeBrokenReference},
		"base outside":        {strings.Replace(resource("a.html"), "<resources>", `<resources xml:base="https://example.com/">`, 1), pkgzip.CodeBrokenReference},
		"base traversal":      {strings.Replace(resource("a.html"), "<resources>", `<resources xml:base="../x/">`, 1), pkgzip.CodeUnsafePath},
		"missing listed file": {pkgziptest.Manifest("T", page, `<resource identifier="R" href="a.html"><file href="gone.png"/></resource>`), pkgzip.CodeBrokenReference},
		"missing resource":    {pkgziptest.Manifest("T", page, ``), pkgzip.CodeBrokenReference},
		"no entry":            {pkgziptest.Manifest("T", `<item identifier="i"><title>Heading</title></item>`, ``), pkgzip.CodeNoEntry},
		"empty":               {`<manifest/>`, pkgzip.CodeNoEntry},
		"other root":          {`<html/>`, pkgzip.CodeManifestInvalid},
		"doctype":             {`<!DOCTYPE manifest [<!ENTITY x SYSTEM "file:///etc/passwd">]>` + resource("a.html"), pkgzip.CodeUnsafeXML},
		"nested too deeply": {
			pkgziptest.Manifest("T", strings.Repeat(`<item identifier="i">`, 25)+strings.Repeat(`</item>`, 25), ``), pkgzip.CodeManifestInvalid,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := read(t, tt.manifest, "a.html", "a.xsd")
			var invalid *apperr.ValidationError
			if !errors.As(err, &invalid) || invalid.Code != tt.code {
				t.Errorf("err = %v, want code %s", err, tt.code)
			}
		})
	}
}

func TestReadNeedsAManifestAtTheRoot(t *testing.T) {
	t.Parallel()
	raw := pkgziptest.Zip(t, entry{Name: "course/imsmanifest.xml", Body: "<manifest/>"}, entry{Name: "course/a.html", Body: "x"})
	archive, err := pkgzip.Open(bytes.NewReader(raw), int64(len(raw)), pkgzip.DefaultLimits(25<<20))
	if err != nil {
		t.Fatalf("pkgzip.Open: %v", err)
	}
	_, err = imsmanifest.Read(archive)
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) || invalid.Code != pkgzip.CodeManifestMissing {
		t.Errorf("err = %v, want code %s", err, pkgzip.CodeManifestMissing)
	}
}
