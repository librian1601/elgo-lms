package pkgserve

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const (
	// Route is where the handler is mounted, outside /api/v1.
	Route = httpserver.PackagePathPrefix + "{token}/*"

	// transferTimeout replaces the server's write timeout for media.
	transferTimeout = 5 * time.Minute
	// maxCacheAge bounds how long a browser shows a file without asking again.
	maxCacheAge = 10 * time.Minute

	// contentPolicy confines a package to itself. sandbox repeats the sandbox
	// of the frame, so that a package address opened directly in a tab does not
	// run with the origin of the application either.
	contentPolicy = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:; media-src 'self' blob:; font-src 'self' data:; " + noConnections + "; " +
		"object-src 'none'; base-uri 'self'; form-action 'none'; sandbox allow-scripts allow-forms"
	// framedBy goes on every page the application frames.
	framedBy = "; frame-ancestors 'self'"
)

// Source finds the files of one kind of package. It returns apperr.ErrNotFound
// if the file does not exist, or if the claims name a revision that has been
// replaced or an activity that was deleted.
type Source interface {
	PackageFile(ctx context.Context, claims Claims, name string) (pkgzip.StoredFile, error)
}

// Options configures a Handler.
type Options struct {
	Signer *Signer
	// Sources maps an activity kind to its files.
	Sources map[string]Source
	Files   storage.Store
	// FrontendOrigin may frame packages too, if it is not the origin of the API.
	FrontendOrigin string
	Logger         *slog.Logger
}

// Handler serves GET /pkg/{token}/{path}. The token is the only credential:
// the frame has an opaque origin, so it sends neither cookies nor a Bearer
// token that could be relied on.
type Handler struct {
	signer  *Signer
	sources map[string]Source
	files   storage.Store
	policy  string
	logger  *slog.Logger
	now     func() time.Time
}

// NewHandler creates a Handler.
func NewHandler(options Options) *Handler {
	policy := contentPolicy + framedBy
	if options.FrontendOrigin != "" {
		policy += " " + options.FrontendOrigin
	}
	return &Handler{
		signer: options.Signer, sources: options.Sources, files: options.Files,
		policy: policy, logger: options.Logger, now: time.Now,
	}
}

// BasePath returns the address below which a token serves its package.
func BasePath(token string) string { return httpserver.PackagePathPrefix + token + "/" }

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.secure(w.Header())

	// Read from the decoded path: the router matches the escaped one.
	token, name := splitPath(r)
	claims, err := h.signer.Verify(token, h.now())
	if err != nil {
		refuse(w, http.StatusForbidden, "This link has expired or is not valid. Open the activity again.")
		return
	}
	err = h.respond(w, r, claims, name)
	if errors.Is(err, apperr.ErrNotFound) || errors.Is(err, apperr.ErrValidation) {
		refuse(w, http.StatusNotFound, "This page is not part of the package.")
		return
	}
	if err != nil {
		h.logger.ErrorContext(r.Context(), "serve package file",
			slog.String("activity_id", claims.ActivityID.String()), slog.Any("error", err))
		refuse(w, http.StatusInternalServerError, "The page could not be loaded.")
	}
}

// respond serves the file called name. It returns an error only as long as
// nothing was sent.
func (h *Handler) respond(w http.ResponseWriter, r *http.Request, claims Claims, name string) error {
	source := h.sources[claims.Kind]
	if generating, ok := source.(GeneratingSource); ok {
		file, found, err := generating.GeneratedFile(r.Context(), claims, BasePath(tokenOf(r)), name)
		if err != nil {
			return err
		}
		if found {
			h.serveGenerated(w, r, claims, file)
			return nil
		}
	}
	scripted, hasRuntime := source.(ScriptedSource)
	if hasRuntime && name == scripted.Runtime().ScriptName {
		h.serveScript(w, r, scripted.Runtime())
		return nil
	}
	file, err := h.find(r.Context(), claims, name)
	if err != nil {
		return err
	}
	if hasRuntime && pkgzip.IsDocument(file.ContentType) {
		return h.serveScripted(w, r, claims, scripted, name, file)
	}
	return h.serve(w, r, claims, file)
}

func splitPath(r *http.Request) (token, name string) {
	token, name, _ = strings.Cut(strings.TrimPrefix(r.URL.Path, httpserver.PackagePathPrefix), "/")
	return token, name
}

func tokenOf(r *http.Request) string {
	token, _ := splitPath(r)
	return token
}

// secure sets the headers of every response, errors included.
func (h *Handler) secure(header http.Header) {
	header.Set("Content-Security-Policy", h.policy)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cross-Origin-Resource-Policy", "same-origin")
	header.Set("Cache-Control", "no-store")
	// Set by the CORS middleware for the application's own origin. Packages
	// never take credentials.
	header.Del("Access-Control-Allow-Origin")
	header.Del("Access-Control-Allow-Credentials")
}

func refuse(w http.ResponseWriter, status int, message string) {
	http.Error(w, message, status)
}

func (h *Handler) find(ctx context.Context, claims Claims, name string) (pkgzip.StoredFile, error) {
	clean, err := pkgzip.CleanPath(name)
	if err != nil {
		return pkgzip.StoredFile{}, err
	}
	// Another spelling of a path would resolve relative links differently.
	if clean != name {
		return pkgzip.StoredFile{}, fmt.Errorf("pkgserve: unclean path: %w", apperr.ErrNotFound)
	}
	source, found := h.sources[claims.Kind]
	if !found {
		return pkgzip.StoredFile{}, fmt.Errorf("pkgserve: no source for kind %q: %w", claims.Kind, apperr.ErrNotFound)
	}
	return source.PackageFile(ctx, claims, name)
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request, claims Claims, file pkgzip.StoredFile) error {
	ctx := r.Context()
	content, info, err := h.open(ctx, file)
	if err != nil {
		return err
	}
	defer h.finish(ctx, claims, content)
	h.extendDeadline(ctx, w)

	header := w.Header()
	header.Set("Content-Type", file.ContentType)
	if !pkgzip.IsDocument(file.ContentType) {
		allowPages(header)
	}
	h.allowCaching(header, claims)
	sum := sha256.Sum256([]byte(file.Key))
	header.Set("ETag", `"`+hex.EncodeToString(sum[:16])+`"`)
	http.ServeContent(w, r, "", info.ModifiedAt, content)
	return nil
}

func (h *Handler) allowCaching(header http.Header, claims Claims) {
	age := min(maxCacheAge, claims.ExpiresAt.Sub(h.now()))
	header.Set("Cache-Control", fmt.Sprintf("private, max-age=%d", int(age.Seconds())))
}

// allowPages lets the pages of a package load a file. A page in a sandboxed
// frame has an opaque origin, so its own style sheets, scripts and images are
// cross-origin requests, and fonts and module scripts need CORS on top.
// "same-origin" would block them all. Whoever knows the token may read the file
// anyway.
func allowPages(header http.Header) {
	header.Set("Cross-Origin-Resource-Policy", "cross-origin")
	header.Set("Access-Control-Allow-Origin", "*")
}

func (h *Handler) finish(ctx context.Context, claims Claims, content io.Closer) {
	// A browser that stops loading a video is not worth a warning.
	if err := content.Close(); err != nil && ctx.Err() == nil {
		h.logger.WarnContext(ctx, "send package file",
			slog.String("activity_id", claims.ActivityID.String()), slog.Any("error", err))
	}
}

func (h *Handler) extendDeadline(ctx context.Context, w http.ResponseWriter) {
	err := http.NewResponseController(w).SetWriteDeadline(h.now().Add(transferTimeout))
	// Test recorders have no connection to set deadlines on.
	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.logger.WarnContext(ctx, "extend package deadline", slog.Any("error", err))
	}
}

type readSeekCloser interface {
	io.ReadSeeker
	io.Closer
}

// open returns the content in a form that supports range requests, without
// which some browsers do not play audio and video.
func (h *Handler) open(ctx context.Context, file pkgzip.StoredFile) (readSeekCloser, storage.ObjectInfo, error) {
	if ranged, ok := h.files.(storage.RangeOpener); ok {
		return &remoteFile{ctx: ctx, files: ranged, key: file.Key, size: file.Size}, storage.ObjectInfo{}, nil
	}
	content, info, err := h.files.Open(ctx, file.Key)
	if err != nil {
		return nil, storage.ObjectInfo{}, fmt.Errorf("pkgserve: open file: %w", err)
	}
	seeker, ok := content.(readSeekCloser)
	if !ok {
		return nil, storage.ObjectInfo{}, errors.Join(errors.New("pkgserve: the object store cannot seek"), content.Close())
	}
	return seeker, info, nil
}

// remoteFile reads an object from wherever it was last positioned. Nothing is
// requested before the first Read, as http.ServeContent seeks to learn the size.
type remoteFile struct {
	ctx    context.Context // of the request, which the file does not outlive
	files  storage.RangeOpener
	key    string
	size   int64
	offset int64
	body   io.ReadCloser
	// err is the first failed read, which http.ServeContent does not report.
	err error
}

func (f *remoteFile) Read(p []byte) (int, error) {
	if f.offset >= f.size {
		return 0, io.EOF
	}
	if f.body == nil {
		body, err := f.files.OpenRange(f.ctx, f.key, f.offset)
		if err != nil {
			f.err = err
			return 0, err
		}
		f.body = body
	}
	n, err := f.body.Read(p)
	f.offset += int64(n)
	if err != nil && !errors.Is(err, io.EOF) {
		f.err = err
	}
	return n, err
}

func (f *remoteFile) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += f.offset
	case io.SeekEnd:
		offset += f.size
	}
	if offset < 0 {
		return 0, errors.New("pkgserve: negative position")
	}
	if offset != f.offset {
		if err := f.release(); err != nil {
			return 0, err
		}
		f.offset = offset
	}
	return offset, nil
}

// Close releases the object and returns the read error, if there was one.
func (f *remoteFile) Close() error { return errors.Join(f.err, f.release()) }

func (f *remoteFile) release() error {
	if f.body == nil {
		return nil
	}
	body := f.body
	f.body = nil
	return body.Close()
}
