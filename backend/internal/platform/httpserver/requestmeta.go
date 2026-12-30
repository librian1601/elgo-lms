package httpserver

import "context"

// RequestMeta tells where a request came from. UserAgent, and RequestID behind a
// proxy, are whatever the client sent.
type RequestMeta struct {
	ClientIP  string
	UserAgent string
	RequestID string
}

type requestMetaKey struct{}

// WithRequestMeta stores meta in ctx. NewRouter does so for every request.
func WithRequestMeta(ctx context.Context, meta RequestMeta) context.Context {
	return context.WithValue(ctx, requestMetaKey{}, meta)
}

// RequestMetaFrom returns the origin of the request that ctx descends from. It
// is empty for work that no request started, such as a background job.
func RequestMetaFrom(ctx context.Context) RequestMeta {
	meta, ok := ctx.Value(requestMetaKey{}).(RequestMeta)
	if !ok {
		return RequestMeta{}
	}
	return meta
}
