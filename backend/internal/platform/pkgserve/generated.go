package pkgserve

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// noConnections is the part of contentPolicy that keeps scripts from loading
// anything with fetch or XMLHttpRequest.
const noConnections = "connect-src 'none'"

// Generated is a file that the application adds to a package.
type Generated struct {
	Content     []byte
	ContentType string
	// Launched marks the page that the application frames. It is made anew for
	// every request, and nothing of it is cached.
	Launched bool
	// LoadsPackage lets the scripts of a launched page load the files served
	// below its own launch token, and nothing else, with fetch and
	// XMLHttpRequest.
	LoadsPackage bool
}

// GeneratingSource is a Source whose packages cannot be shown by themselves: it
// adds a player, and the page that starts it.
type GeneratingSource interface {
	Source
	// GeneratedFile returns the added file called name, or false if there is none
	// and the package has to provide it. basePath is the address of the package.
	GeneratedFile(ctx context.Context, claims Claims, basePath, name string) (Generated, bool, error)
}

func (h *Handler) serveGenerated(w http.ResponseWriter, r *http.Request, claims Claims, file Generated) {
	h.extendDeadline(r.Context(), w)
	header := w.Header()
	header.Set("Content-Type", file.ContentType)
	if file.Launched {
		if file.LoadsPackage {
			header.Set("Content-Security-Policy", connectTo(h.policy, r))
		}
	} else {
		allowPages(header)
		h.allowCaching(header, claims)
		sum := sha256.Sum256(file.Content)
		header.Set("ETag", `"`+hex.EncodeToString(sum[:16])+`"`)
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(file.Content))
}

// plainHost matches what can stand for a host in a policy: a name or an address
// and a port.
var plainHost = regexp.MustCompile(`^([A-Za-z0-9.-]+|\[[0-9A-Fa-f:.]+\])(:[0-9]{1,5})?$`)

// connectTo opens a policy to the files below the launch token of the request.
// 'self' would include the API. The host is the one the browser asked for; if a
// proxy hides it, the source matches nothing and the page loads less, not more.
func connectTo(policy string, r *http.Request) string {
	if !plainHost.MatchString(r.Host) {
		return policy
	}
	return strings.Replace(policy, noConnections, "connect-src "+r.Host+BasePath(tokenOf(r)), 1)
}
