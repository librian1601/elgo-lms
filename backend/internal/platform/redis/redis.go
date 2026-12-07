// Package redis wraps the Redis client used for cache, rate limiting and Pub/Sub.
package redis

import (
	"context"
	"fmt"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"
)

type slogAdapter struct{ logger *slog.Logger }

func (a slogAdapter) Printf(ctx context.Context, format string, v ...any) {
	a.logger.WarnContext(ctx, fmt.Sprintf(format, v...), slog.String("component", "go-redis"))
}

// SetLogger routes the internal messages of go-redis to logger. The setting is
// process-wide, so call it once at startup.
func SetLogger(logger *slog.Logger) {
	goredis.SetLogger(slogAdapter{logger: logger})
}

// Options configures a Client.
type Options struct {
	Addr     string
	Password string
	DB       int
}

// Client is a Redis client. The embedded go-redis client exposes all commands.
type Client struct {
	*goredis.Client
}

// New creates a client. Connections are established lazily; use HealthCheck to
// check connectivity.
func New(opts Options) *Client {
	return &Client{Client: goredis.NewClient(&goredis.Options{
		Addr:     opts.Addr,
		Password: opts.Password,
		DB:       opts.DB,
		// Without this, context deadlines do not bound socket reads and writes.
		ContextTimeoutEnabled: true,
	})}
}

// HealthCheck pings the server.
func (c *Client) HealthCheck(ctx context.Context) error {
	if err := c.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("redis.HealthCheck: %w", err)
	}
	return nil
}
