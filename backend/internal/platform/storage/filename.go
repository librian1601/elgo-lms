package storage

import (
	"mime"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxFilenameRunes = 150
	maxExtRunes      = 20
	fallbackFilename = "download"
)

// SanitizeFilename reduces a client-supplied name to its last path element
// without control or invisible formatting characters, such as the ones that
// reverse the display order of an extension. It returns "" if nothing is left.
func SanitizeFilename(name string) string {
	name = strings.ToValidUTF8(name, "")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "." || name == ".." {
		return ""
	}
	return truncate(name)
}

// truncate shortens a name while keeping a reasonable extension.
func truncate(name string) string {
	if utf8.RuneCountInString(name) <= maxFilenameRunes {
		return name
	}
	extension := path.Ext(name)
	if utf8.RuneCountInString(extension) > maxExtRunes {
		extension = ""
	}
	stem := []rune(strings.TrimSuffix(name, extension))
	return string(stem[:maxFilenameRunes-utf8.RuneCountInString(extension)]) + extension
}

// ContentDisposition makes browsers save a download under filename. It never
// asks for inline display, so uploaded markup is not rendered by this origin.
func ContentDisposition(filename string) string {
	name := SanitizeFilename(filename)
	if name == "" {
		name = fallbackFilename
	}
	// Non-ASCII names are encoded as filename*.
	if value := mime.FormatMediaType("attachment", map[string]string{"filename": name}); value != "" {
		return value
	}
	return "attachment"
}
