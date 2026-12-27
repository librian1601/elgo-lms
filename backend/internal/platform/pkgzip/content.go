package pkgzip

import (
	"path"
	"slices"
	"strings"
)

// contentTypes lists what a package may serve. The type comes from here and
// never from the package or from sniffing.
var contentTypes = map[string]string{
	".html":  "text/html; charset=utf-8",
	".htm":   "text/html; charset=utf-8",
	".xhtml": "application/xhtml+xml; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".json":  "application/json; charset=utf-8",
	".xml":   "text/xml; charset=utf-8",
	".txt":   "text/plain; charset=utf-8",
	".csv":   "text/csv; charset=utf-8",
	".vtt":   "text/vtt; charset=utf-8",
	".srt":   "text/plain; charset=utf-8",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".jpeg":  "image/jpeg",
	".gif":   "image/gif",
	".webp":  "image/webp",
	".avif":  "image/avif",
	".bmp":   "image/bmp",
	".ico":   "image/x-icon",
	".svg":   "image/svg+xml",
	".mp3":   "audio/mpeg",
	".m4a":   "audio/mp4",
	".wav":   "audio/wav",
	".ogg":   "audio/ogg",
	".oga":   "audio/ogg",
	".mp4":   "video/mp4",
	".m4v":   "video/mp4",
	".webm":  "video/webm",
	".ogv":   "video/ogg",
	".woff":  "font/woff",
	".woff2": "font/woff2",
	".ttf":   "font/ttf",
	".otf":   "font/otf",
	".eot":   "application/vnd.ms-fontobject",
	".pdf":   "application/pdf",
}

// documentTypes are the content types a browser opens as a page of its own.
var documentTypes = []string{contentTypes[".html"], contentTypes[".xhtml"]}

// executables are files a web server or an operating system might run. They
// have no place in learning content, so a package with one is refused.
var executables = map[string]struct{}{
	".php": {}, ".php3": {}, ".php4": {}, ".php5": {}, ".php7": {}, ".php8": {}, ".phtml": {}, ".phar": {}, ".phps": {},
	".asp": {}, ".aspx": {}, ".ascx": {}, ".ashx": {}, ".asmx": {}, ".cshtml": {}, ".jsp": {}, ".jspx": {}, ".jspf": {},
	".cgi": {}, ".fcgi": {}, ".pl": {}, ".pm": {}, ".py": {}, ".pyc": {}, ".rb": {}, ".lua": {}, ".cfm": {}, ".cfc": {},
	".shtml": {}, ".shtm": {}, ".stm": {}, ".sh": {}, ".bash": {}, ".zsh": {}, ".ksh": {}, ".csh": {},
	".exe": {}, ".dll": {}, ".so": {}, ".dylib": {}, ".com": {}, ".scr": {}, ".msi": {}, ".bat": {}, ".cmd": {},
	".ps1": {}, ".psm1": {}, ".vbs": {}, ".vbe": {}, ".wsf": {}, ".wsh": {}, ".hta": {}, ".jar": {}, ".war": {},
	".apk": {}, ".app": {}, ".deb": {}, ".rpm": {},
}

// serverConfigs are files that change how a web server treats its folder.
var serverConfigs = map[string]struct{}{
	".htaccess": {}, ".htpasswd": {}, ".user.ini": {}, "web.config": {},
}

func extension(name string) string { return strings.ToLower(path.Ext(name)) }

// ContentType returns the content type a package file is served with, or ""
// if files of that kind are not served.
func ContentType(name string) string { return contentTypes[extension(name)] }

// IsDocument reports whether a content type of this package is a web page.
func IsDocument(contentType string) bool { return slices.Contains(documentTypes, contentType) }

// isExecutable judges by the last extension only: messages.pl.js is a Polish
// translation, not Perl.
func isExecutable(name string) bool {
	if _, found := serverConfigs[strings.ToLower(path.Base(name))]; found {
		return true
	}
	_, found := executables[extension(name)]
	return found
}
