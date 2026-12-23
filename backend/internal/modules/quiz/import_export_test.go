package quiz

import (
	"strings"
	"testing"
)

func TestExplanationPreview(t *testing.T) {
	t.Parallel()
	const placeholder = "/api/v1/course-media/00000000-0000-4000-8000-000000000001.jpg"
	names := map[string]string{placeholder: "mc003-3.jpg"}
	stored := "/api/v1/course-media/01950000-0000-7000-8000-000000000001.png"

	tests := []struct{ name, explanation, want string }{
		{"text", "<p>Karena <b>5</b> &gt; 3</p><p>Selesai</p>", "Karena 5 > 3 Selesai"},
		{"image only", `<img src="` + placeholder + `" alt="">`, "[mc003-3.jpg]"},
		{"text and image", `Lihat:<img src="` + placeholder + `">`, "Lihat: [mc003-3.jpg]"},
		{"an image that is stored already", `<img src="` + stored + `">`, "[01950000-0000-7000-8000-000000000001.png]"},
		{"long text", strings.Repeat("a", 300), strings.Repeat("a", 239) + "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := explanationPreview(&tt.explanation, names); got != tt.want {
				t.Errorf("explanationPreview() = %q, want %q", got, tt.want)
			}
		})
	}
	if got := explanationPreview(nil, names); got != "" {
		t.Errorf("explanationPreview(nil) = %q, want empty", got)
	}
}
