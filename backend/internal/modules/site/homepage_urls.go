package site

import (
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"

	"github.com/librian1601/elgo-lms/backend/internal/platform/imagecheck"
)

// The addresses a home page layout may hold. Each function returns the form to
// store, or false. Browsers drop tabs and line breaks from a URL and read a
// backslash as a slash, so neither is ever accepted.

const maxURLLen = 500

var (
	anchorHref = regexp.MustCompile(`^#[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	youTubeID  = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	vimeoID    = regexp.MustCompile(`^[0-9]{1,12}$`)
	// vimeoHash opens an unlisted video.
	vimeoHash = regexp.MustCompile(`^[0-9a-f]{6,40}$`)
)

// Players of the allowed video hosts. The Content-Security-Policy of the web
// interface (internal/webui/spa.go) names the same two.
const (
	youTubePlayer = "https://www.youtube-nocookie.com/embed/"
	vimeoPlayer   = "https://player.vimeo.com/video/"
)

func safeURLText(raw string) bool {
	return raw != "" && len(raw) <= maxURLLen && !strings.ContainsFunc(raw, func(r rune) bool {
		return r == '\\' || unicode.IsSpace(r) || unicode.IsControl(r)
	})
}

// webURL parses an absolute http or https address. One with a user name is
// refused: it looks like it leads to another site.
func webURL(raw string) (*url.URL, bool) {
	if !safeURLText(raw) {
		return nil, false
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") ||
		parsed.Hostname() == "" || parsed.User != nil || parsed.Opaque != "" {
		return nil, false
	}
	return parsed, true
}

// normalizeHref accepts a path of the portal such as /courses, an anchor of the
// page, or an absolute http(s) address.
func normalizeHref(raw string) (string, bool) {
	switch {
	case strings.HasPrefix(raw, "#"):
		return raw, anchorHref.MatchString(raw)
	case strings.HasPrefix(raw, "/"):
		// "//host" leads to another site, and so may a path with dot segments.
		if !safeURLText(raw) || strings.HasPrefix(raw, "//") {
			return "", false
		}
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Host != "" || parsed.Scheme != "" {
			return "", false
		}
		clean := path.Clean(parsed.Path)
		return raw, parsed.Path == clean || parsed.Path == clean+"/"
	}
	parsed, ok := webURL(raw)
	if !ok {
		return "", false
	}
	return parsed.String(), true
}

// normalizeMediaURL accepts an image uploaded for the home page, or an https
// address.
func normalizeMediaURL(raw string) (string, bool) {
	if name, internal := strings.CutPrefix(raw, HomepageMediaURLPrefix); internal {
		_, ok := imagecheck.ParseObjectName(name)
		return raw, ok
	}
	parsed, ok := webURL(raw)
	if !ok || parsed.Scheme != "https" {
		return "", false
	}
	return parsed.String(), true
}

// normalizeVideoURL turns the address of a YouTube or Vimeo video, as copied
// from the browser, the share button or an embed code, into that of its player.
// The result is built from the video's id alone: nothing else of raw is kept.
func normalizeVideoURL(raw string) (string, bool) {
	parsed, ok := webURL(raw)
	if !ok || parsed.Port() != "" {
		return "", false
	}
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	switch strings.ToLower(parsed.Hostname()) {
	case "youtu.be":
		return youTubeEmbed(segments[0], len(segments) == 1)
	case "youtube.com", "www.youtube.com", "m.youtube.com", "youtube-nocookie.com", "www.youtube-nocookie.com":
		if len(segments) == 1 && segments[0] == "watch" {
			return youTubeEmbed(parsed.Query().Get("v"), true)
		}
		if len(segments) == 2 {
			kind := segments[0]
			return youTubeEmbed(segments[1], kind == "embed" || kind == "shorts" || kind == "live")
		}
	case "vimeo.com", "www.vimeo.com":
		switch len(segments) {
		case 1:
			return vimeoEmbed(segments[0], parsed.Query().Get("h"))
		case 2:
			return vimeoEmbed(segments[0], segments[1])
		}
	case "player.vimeo.com":
		if len(segments) == 2 && segments[0] == "video" {
			return vimeoEmbed(segments[1], parsed.Query().Get("h"))
		}
	}
	return "", false
}

func youTubeEmbed(id string, known bool) (string, bool) {
	if !known || !youTubeID.MatchString(id) {
		return "", false
	}
	return youTubePlayer + id, true
}

func vimeoEmbed(id, hash string) (string, bool) {
	if !vimeoID.MatchString(id) || (hash != "" && !vimeoHash.MatchString(hash)) {
		return "", false
	}
	if hash != "" {
		return vimeoPlayer + id + "?h=" + hash, true
	}
	return vimeoPlayer + id, true
}
