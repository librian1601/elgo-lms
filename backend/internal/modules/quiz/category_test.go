package quiz

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestQuestionRichTextSanitization(t *testing.T) {
	t.Parallel()

	mediaURL := "/api/v1/course-media/" + uuid.NewString() + ".png"

	t.Run("strips xss and keeps safe html and course media", func(t *testing.T) {
		t.Parallel()
		rawPrompt := `<p>Observe <img src="` + mediaURL + `" alt="diagram" onerror="alert(1)"></p><script>alert('xss')</script><img src="https://evil.example/a.png"><img src="/api/v1/course-media/` + uuid.NewString() + `.svg">`
		rawExplanation := `<p>Because <strong>2 + 2 = 4</strong>.</p><script>evil()</script><a href="javascript:alert(1)">bad</a>`

		got, err := normalizeQuestion(Question{
			Kind:          KindTrueFalse,
			Prompt:        rawPrompt,
			Payload:       Payload{CorrectAnswer: ptr(true), Explanation: ptr(rawExplanation)},
			DefaultPoints: 1,
		})
		if err != nil {
			t.Fatalf("normalizeQuestion failed: %v", err)
		}
		if strings.Contains(got.Prompt, "<script") || strings.Contains(got.Prompt, "onerror") {
			t.Errorf("prompt retained XSS: %q", got.Prompt)
		}
		if strings.Contains(got.Prompt, "evil.example") || strings.Contains(got.Prompt, ".svg") {
			t.Errorf("prompt retained forbidden image: %q", got.Prompt)
		}
		if !strings.Contains(got.Prompt, mediaURL) {
			t.Errorf("prompt dropped safe course media %q: %q", mediaURL, got.Prompt)
		}
		if got.Payload.Explanation == nil {
			t.Fatal("explanation was unexpectedly dropped")
		}
		exp := *got.Payload.Explanation
		if strings.Contains(exp, "<script") || strings.Contains(exp, "javascript:") {
			t.Errorf("explanation retained XSS: %q", exp)
		}
		if !strings.Contains(exp, "<strong>2 + 2 = 4</strong>") {
			t.Errorf("explanation lost safe formatting: %q", exp)
		}
	})

	t.Run("rejects prompt that sanitizes to blank", func(t *testing.T) {
		t.Parallel()
		_, err := normalizeQuestion(Question{
			Kind:          KindTrueFalse,
			Prompt:        `<script>alert(1)</script><p>   </p>`,
			Payload:       Payload{CorrectAnswer: ptr(true)},
			DefaultPoints: 1,
		})
		if field := invalidField(err); field != "prompt" {
			t.Fatalf("invalidField = %q (%v), want prompt", field, err)
		}
	})

	t.Run("drops blank sanitized explanation", func(t *testing.T) {
		t.Parallel()
		got, err := normalizeQuestion(Question{
			Kind:          KindTrueFalse,
			Prompt:        "Plain markdown **prompt**",
			Payload:       Payload{CorrectAnswer: ptr(false), Explanation: ptr("<script>alert(1)</script>")},
			DefaultPoints: 2,
		})
		if err != nil {
			t.Fatalf("normalizeQuestion failed: %v", err)
		}
		if got.Prompt != "Plain markdown **prompt**" {
			t.Errorf("legacy markdown prompt altered: %q", got.Prompt)
		}
		if got.Payload.Explanation != nil {
			t.Errorf("blank sanitized explanation should be nil, got %q", *got.Payload.Explanation)
		}
	})

	t.Run("explanation stays hidden during active attempt and appears when revealed", func(t *testing.T) {
		t.Parallel()
		q := Question{
			ID:     uuid.New(),
			Kind:   KindTrueFalse,
			Prompt: "<p>Is Go compiled?</p>",
			Payload: Payload{
				CorrectAnswer: ptr(true),
				Explanation:   ptr("<p>Yes, Go compiles to native machine code.</p>"),
			},
		}
		slot := Slot{QuestionID: q.ID, Points: 5}

		hidden := attemptQuestion(q, slot, false, false)
		if hidden.AnswerKey != nil {
			t.Fatalf("AnswerKey leaked during active attempt: %+v", hidden.AnswerKey)
		}
		revealed := attemptQuestion(q, slot, true, false)
		if revealed.AnswerKey == nil || revealed.AnswerKey.Explanation == nil {
			t.Fatalf("Explanation missing when results are revealed: %+v", revealed.AnswerKey)
		}
		if *revealed.AnswerKey.Explanation != "<p>Yes, Go compiles to native machine code.</p>" {
			t.Errorf("unexpected explanation: %q", *revealed.AnswerKey.Explanation)
		}
	})
}

func TestQuestionCategoryValidation(t *testing.T) {
	t.Parallel()

	if name, err := normalizeCategoryName("  Aljabar Linear  "); err != nil || name != "Aljabar Linear" {
		t.Fatalf("normalizeCategoryName = %q, %v", name, err)
	}
	if _, err := normalizeCategoryName("   "); invalidField(err) != "name" {
		t.Fatalf("blank name error field = %q", invalidField(err))
	}
	if _, err := normalizeCategoryName("bad\nname"); invalidField(err) != "name" {
		t.Fatalf("control char name error field = %q", invalidField(err))
	}
	if err := checkCategoryPosition(-1); invalidField(err) != "position" {
		t.Fatalf("negative position error field = %q", invalidField(err))
	}
	desc, err := normalizeCategoryDescription(`<p>Bab 1</p><script>alert(1)</script>`)
	if err != nil {
		t.Fatalf("normalizeCategoryDescription failed: %v", err)
	}
	if strings.Contains(desc, "<script") || !strings.Contains(desc, "<p>Bab 1</p>") {
		t.Errorf("unexpected sanitized description: %q", desc)
	}
}
