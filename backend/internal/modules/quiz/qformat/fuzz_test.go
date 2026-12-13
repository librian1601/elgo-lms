package qformat

import (
	"os"
	"path/filepath"
	"testing"
)

func seedFixture(f *testing.F, name string) {
	f.Helper()
	if raw, err := os.ReadFile(filepath.Join("testdata", name)); err == nil {
		f.Add(raw)
	}
}

func checkFuzzParse(t *testing.T, format string, data []byte) {
	t.Helper()
	res, err := Parse(format, data)
	if err != nil {
		return
	}
	for _, item := range res.Items {
		if item.Status != StatusError && item.Question == nil {
			t.Fatalf("%s item %d has status %s with nil Question", format, item.ItemNumber, item.Status)
		}
	}
}

func FuzzParseAiken(f *testing.F) {
	seedFixture(f, "aiken.txt")
	f.Add([]byte("Q?\nA. 1\nB. 2\nANSWER: A\n"))
	f.Add([]byte("Malformed without answer"))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkFuzzParse(t, FormatAiken, data)
	})
}

func FuzzParseBlackboard(f *testing.F) {
	seedFixture(f, "blackboard.txt")
	seedFixture(f, "blackboard_pool.xml")
	f.Add([]byte("MC\tQ\tA\tcorrect\tB\tincorrect"))
	f.Add([]byte("PK\x03\x04corruptzip"))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkFuzzParse(t, FormatBlackboard, data)
	})
}

func FuzzParseGIFT(f *testing.F) {
	seedFixture(f, "gift.gift")
	f.Add([]byte("::T::Q {=A ~B}"))
	f.Add([]byte("Unclosed {=A"))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkFuzzParse(t, FormatGIFT, data)
	})
}

func FuzzParseElgoXML(f *testing.F) {
	seedFixture(f, "moodle.xml")
	f.Add([]byte(`<!DOCTYPE x><quiz/>`))
	f.Add([]byte(`<elgoquiz version="1"><question type="essay"><prompt>Hi</prompt></question></elgoquiz>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkFuzzParse(t, FormatElgoXML, data)
	})
}

func FuzzParseMissingWord(f *testing.F) {
	seedFixture(f, "missing_word.txt")
	f.Add([]byte("Hello {=world ~mars}!"))
	f.Add([]byte("No braces here"))
	f.Fuzz(func(t *testing.T, data []byte) {
		checkFuzzParse(t, FormatMissingWord, data)
	})
}
