package calendar

import (
	"bytes"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	icsProdID     = "-//elgo-lms//Academic Calendar//EN"
	icsTimeFormat = "20060102T150405Z"
	icsMaxOctets  = 75
	icsCRLF       = "\r\n"
)

// RenderICS formats events into an RFC 5545 compliant iCalendar document using
// CRLF line endings, UTF-8-safe 75-octet line folding, RFC 5545 text escaping,
// UTC timestamps, and deterministic per-event UIDs.
func RenderICS(calName string, frontendOrigin string, now time.Time, events []Event) []byte {
	name := strings.TrimSpace(calName)
	if name == "" {
		name = "elgo-lms Academic Calendar"
	} else {
		name = name + " — Academic Calendar"
	}
	origin := strings.TrimRight(strings.TrimSpace(frontendOrigin), "/")
	stamp := now.UTC().Format(icsTimeFormat)

	var buf bytes.Buffer
	writeICSLine(&buf, "BEGIN:VCALENDAR")
	writeICSLine(&buf, "VERSION:2.0")
	writeICSLine(&buf, "PRODID:"+icsProdID)
	writeICSLine(&buf, "CALSCALE:GREGORIAN")
	writeICSLine(&buf, "METHOD:PUBLISH")
	writeICSLine(&buf, "X-WR-CALNAME:"+escapeICSText(name))

	for _, ev := range events {
		writeICSLine(&buf, "BEGIN:VEVENT")
		writeICSLine(&buf, "UID:"+buildEventUID(ev.ID))
		writeICSLine(&buf, "DTSTAMP:"+stamp)
		writeICSLine(&buf, "DTSTART:"+ev.StartsAt.UTC().Format(icsTimeFormat))
		if ev.EndsAt != nil && !ev.EndsAt.Before(ev.StartsAt) {
			writeICSLine(&buf, "DTEND:"+ev.EndsAt.UTC().Format(icsTimeFormat))
		}
		summary := ev.Title
		if ev.CourseTitle != "" {
			if ev.CourseCode != "" {
				summary = fmt.Sprintf("[%s] %s", ev.CourseCode, ev.Title)
			} else {
				summary = fmt.Sprintf("[%s] %s", ev.CourseTitle, ev.Title)
			}
		}
		writeICSLine(&buf, "SUMMARY:"+escapeICSText(summary))

		descParts := make([]string, 0, 2)
		if ev.CourseTitle != "" {
			descParts = append(descParts, ev.CourseTitle)
		}
		if strings.TrimSpace(ev.Description) != "" {
			descParts = append(descParts, strings.TrimSpace(ev.Description))
		}
		if len(descParts) > 0 {
			writeICSLine(&buf, "DESCRIPTION:"+escapeICSText(strings.Join(descParts, "\n")))
		}
		writeICSLine(&buf, "CATEGORIES:"+escapeICSText(string(ev.SourceType)))
		if origin != "" && strings.HasPrefix(ev.LinkURL, "/") {
			writeICSLine(&buf, "URL:"+escapeICSURI(origin+ev.LinkURL))
		}
		writeICSLine(&buf, "END:VEVENT")
	}

	writeICSLine(&buf, "END:VCALENDAR")
	return buf.Bytes()
}

// buildEventUID turns a stable event ID into an RFC 5545 safe deterministic UID.
func buildEventUID(id string) string {
	var b strings.Builder
	b.Grow(len(id) + len("@elgo-lms"))
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		case r == ':':
			b.WriteByte('-')
		}
	}
	if b.Len() == 0 {
		b.WriteString("event")
	}
	b.WriteString("@elgo-lms")
	return b.String()
}

// escapeICSText applies RFC 5545 §3.3.11 escaping (\, ;, ,, newlines) and strips
// unsafe ASCII control characters so no caller can inject forged iCalendar lines.
func escapeICSText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	var b strings.Builder
	b.Grow(len(s) + 8)
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case ';':
			b.WriteString(`\;`)
		case ',':
			b.WriteString(`\,`)
		case '\n':
			b.WriteString(`\n`)
		default:
			if r < 0x20 || r == 0x7f {
				continue
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

// escapeICSURI strips control chars and whitespace to prevent CRLF injection.
func escapeICSURI(u string) string {
	var b strings.Builder
	b.Grow(len(u))
	for _, r := range u {
		if r <= 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// writeICSLine folds line to at most 75 octets per RFC 5545 §3.1 without ever
// splitting a multi-byte UTF-8 rune, terminating each line with CRLF.
func writeICSLine(buf *bytes.Buffer, line string) {
	if len(line) <= icsMaxOctets {
		buf.WriteString(line)
		buf.WriteString(icsCRLF)
		return
	}
	remaining := line
	first := true
	for len(remaining) > 0 {
		limit := icsMaxOctets
		if !first {
			// Continuation lines start with a single space octet (0x20).
			buf.WriteByte(' ')
			limit = icsMaxOctets - 1
		}
		if len(remaining) <= limit {
			buf.WriteString(remaining)
			buf.WriteString(icsCRLF)
			return
		}
		cut := 0
		for i := range remaining {
			_, size := utf8.DecodeRuneInString(remaining[i:])
			if cut+size > limit {
				break
			}
			cut += size
		}
		if cut == 0 {
			// Defensive: even a 4-byte rune fits in limit (74), but guard anyway.
			_, cut = utf8.DecodeRuneInString(remaining)
		}
		buf.WriteString(remaining[:cut])
		buf.WriteString(icsCRLF)
		remaining = remaining[cut:]
		first = false
	}
}
