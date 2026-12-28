package coursetransfer

import (
	"slices"
	"strings"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
)

// urlRewriter replaces old inline course-media URLs or portable elgo-media://
// placeholders with new target URLs in one pass.
type urlRewriter struct {
	replacer *strings.Replacer
}

func newURLRewriter(mapping map[string]string) urlRewriter {
	if len(mapping) == 0 {
		return urlRewriter{}
	}
	keys := make([]string, 0, len(mapping))
	for k := range mapping {
		keys = append(keys, k)
	}
	// Deterministic ordering; longest first avoids prefix ambiguity.
	slices.SortFunc(keys, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	pairs := make([]string, 0, len(keys)*2)
	for _, k := range keys {
		pairs = append(pairs, k, mapping[k])
	}
	return urlRewriter{replacer: strings.NewReplacer(pairs...)}
}

func (r urlRewriter) replace(s string) string {
	if r.replacer == nil || s == "" {
		return s
	}
	return r.replacer.Replace(s)
}

func (r urlRewriter) replacePtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := r.replace(*p)
	return &v
}

// rewriteQuizPayload rewrites media URLs across all rich-text fields inside a
// quiz question payload (options, explanation, guidance, rubric).
func (r urlRewriter) rewriteQuizPayload(p quiz.Payload) quiz.Payload {
	if r.replacer == nil {
		return p
	}
	out := p
	if len(p.Options) > 0 {
		out.Options = make([]quiz.Option, len(p.Options))
		for i, opt := range p.Options {
			opt.Text = r.replace(opt.Text)
			out.Options[i] = opt
		}
	}
	out.Explanation = r.replacePtr(p.Explanation)
	out.Guidance = r.replacePtr(p.Guidance)
	out.Rubric = r.replacePtr(p.Rubric)
	return out
}

func mediaURL(filename string) string {
	return activity.CourseMediaURLPrefix + filename
}

func mediaPlaceholder(key string) string {
	return MediaPlaceholderPrefix + key
}
