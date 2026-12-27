package pkgserve

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"unicode/utf8"

	"golang.org/x/text/encoding/unicode"

	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
)

// maxPrologue is how far into a page its <head> is looked for.
const maxPrologue = 64 << 10

// Runtime is a script of the application that runs in the pages of a package
// before any script of their own. SCORM content expects to find an API in reach,
// and the sandbox keeps it away from the window of the application.
type Runtime struct {
	// ScriptName is served in place of a file of that name in the package.
	ScriptName string
	Script     []byte
	// StateID is the id of the element with the state of the page, as JSON.
	StateID string
}

// Page is what a ScriptedSource says of one page.
type Page struct {
	// State is handed to the script as JSON.
	State any
	// Launched marks the page that the application frames. Pages that the
	// package frames in turn cannot carry frame-ancestors: their ancestors have
	// opaque origins, which no source expression matches, so that browsers would
	// refuse all of them.
	Launched bool
}

// ScriptedSource is a Source whose pages get a Runtime. The pages of any other
// Source are served as they were uploaded.
type ScriptedSource interface {
	Source
	Runtime() Runtime
	// RuntimePage returns the state of a page that PackageFile found.
	RuntimePage(ctx context.Context, claims Claims, name string) (Page, error)
}

func (h *Handler) serveScript(w http.ResponseWriter, r *http.Request, runtime Runtime) {
	header := w.Header()
	header.Set("Content-Type", "text/javascript; charset=utf-8")
	header.Set("Content-Length", strconv.Itoa(len(runtime.Script)))
	allowPages(header)
	h.write(w, r, bytes.NewReader(runtime.Script))
}

// serveScripted sends a page with the runtime and its state put first into its
// head. The state changes from one request to the next, so nothing is cached.
func (h *Handler) serveScripted(w http.ResponseWriter, r *http.Request, claims Claims, source ScriptedSource, name string, file pkgzip.StoredFile) error {
	ctx := r.Context()
	page, err := source.RuntimePage(ctx, claims, name)
	if err != nil {
		return err
	}
	runtime := source.Runtime()
	inserted, err := runtimeElements(runtime, page.State, BasePath(tokenOf(r)))
	if err != nil {
		return err
	}
	stored, _, err := h.open(ctx, file)
	if err != nil {
		return err
	}
	defer h.finish(ctx, claims, stored)

	var content io.Reader = stored
	size := file.Size + int64(len(inserted))
	buffered := bufio.NewReaderSize(content, maxPrologue)
	if start, peekErr := buffered.Peek(2); peekErr == nil && isUTF16(start) {
		// The runtime is ASCII, which such a page would not be read as.
		decoded := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Reader(buffered)
		buffered, size = bufio.NewReaderSize(decoded, maxPrologue), 0
	}
	prologue, err := buffered.Peek(maxPrologue)
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("pkgserve: read page: %w", err)
	}
	at := headOffset(prologue)

	h.extendDeadline(ctx, w)
	header := w.Header()
	header.Set("Content-Type", file.ContentType)
	if !page.Launched {
		header.Set("Content-Security-Policy", contentPolicy)
	}
	if size > 0 {
		header.Set("Content-Length", strconv.FormatInt(size, 10))
	}
	h.write(w, r, io.MultiReader(io.LimitReader(buffered, int64(at)), bytes.NewReader(inserted), buffered))
	return nil
}

// write sends a body whose headers are set. By now the status is out, so that a
// failure can only be logged.
func (h *Handler) write(w http.ResponseWriter, r *http.Request, body io.Reader) {
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := io.Copy(w, body); err != nil && r.Context().Err() == nil {
		h.logger.WarnContext(r.Context(), "send package page", slog.Any("error", err))
	}
}

func runtimeElements(runtime Runtime, state any, basePath string) ([]byte, error) {
	// json.Marshal writes <, > and & as escapes, so that no value can end the
	// element, and the result is valid in XHTML too.
	raw, err := json.Marshal(state)
	if err != nil {
		return nil, fmt.Errorf("pkgserve: encode page state: %w", err)
	}
	var out bytes.Buffer
	out.WriteString(`<script type="application/json" id="` + html.EscapeString(runtime.StateID) + `">`)
	out.Write(asciiJSON(raw))
	out.WriteString(`</script><script src="` + html.EscapeString(basePath+runtime.ScriptName) + `"></script>`)
	return out.Bytes(), nil
}

// asciiJSON escapes everything beyond ASCII, whatever encoding the page turns
// out to be read in.
func asciiJSON(raw []byte) []byte {
	out := make([]byte, 0, len(raw))
	for len(raw) > 0 {
		if raw[0] < utf8.RuneSelf {
			out = append(out, raw[0])
			raw = raw[1:]
			continue
		}
		r, size := utf8.DecodeRune(raw)
		raw = raw[size:]
		if r >= 0x10000 {
			r -= 0x10000
			out = fmt.Appendf(out, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
			continue
		}
		out = fmt.Appendf(out, `\u%04x`, r)
	}
	return out
}

func isUTF16(start []byte) bool {
	return bytes.Equal(start, []byte{0xFF, 0xFE}) || bytes.Equal(start, []byte{0xFE, 0xFF})
}

// headOffset returns where to insert into a page so that a script is the first
// thing in its head: after <head>, or where the head begins if that tag is left
// out. Never before the doctype, without which browsers change the layout.
func headOffset(page []byte) int {
	at := 0
	if bytes.HasPrefix(page, []byte{0xEF, 0xBB, 0xBF}) {
		at = 3
	}
	for {
		at += len(page[at:]) - len(bytes.TrimLeft(page[at:], " \t\r\n\f"))
		rest := page[at:]
		length := 0
		switch {
		case bytes.HasPrefix(rest, []byte("<!--")):
			// "<!-->" is a complete comment as well.
			length = end(rest, 2, "-->")
		case bytes.HasPrefix(rest, []byte("<!")), bytes.HasPrefix(rest, []byte("<?")):
			length = end(rest, 2, ">")
		case isTag(rest, "html"):
			length = tagLength(rest)
		case isTag(rest, "head"):
			return at + tagLength(rest)
		}
		if length == 0 {
			return at
		}
		at += length
	}
}

// end returns the length of rest up to and including mark, or 0 without one.
func end(rest []byte, from int, mark string) int {
	found := bytes.Index(rest[from:], []byte(mark))
	if found < 0 {
		return 0
	}
	return from + found + len(mark)
}

func isTag(rest []byte, name string) bool {
	if len(rest) < len(name)+2 || rest[0] != '<' || !bytes.EqualFold(rest[1:1+len(name)], []byte(name)) {
		return false
	}
	return bytes.IndexByte([]byte(" \t\r\n\f/>"), rest[1+len(name)]) >= 0
}

// tagLength returns the length of the tag that rest starts with, or 0 if it does
// not end. A ">" inside a quoted attribute does not end it.
func tagLength(rest []byte) int {
	quote := byte(0)
	for i, c := range rest {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return i + 1
		}
	}
	return 0
}
