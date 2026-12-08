package realtime

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

// DeliverFunc hands a published message to the local subscribers of room. It
// must not block.
type DeliverFunc func(room string, data []byte)

// Broker carries published messages between server instances.
type Broker interface {
	// Publish sends data to every running subscriber, including this process.
	Publish(ctx context.Context, room string, data []byte) error
	// Run delivers published messages until ctx is cancelled, reconnecting as
	// needed. It calls ready whenever a subscription is established.
	Run(ctx context.Context, ready func(), deliver DeliverFunc) error
}

// InMemoryBroker connects hubs within one process, for tests and single-node use.
type InMemoryBroker struct {
	mu   sync.RWMutex
	subs map[*DeliverFunc]struct{}
}

// NewInMemoryBroker creates an InMemoryBroker.
func NewInMemoryBroker() *InMemoryBroker {
	return &InMemoryBroker{subs: make(map[*DeliverFunc]struct{})}
}

// Publish delivers data to the running subscribers on the calling goroutine.
func (b *InMemoryBroker) Publish(ctx context.Context, room string, data []byte) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("realtime.InMemoryBroker.Publish: %w", err)
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for sub := range b.subs {
		(*sub)(room, data)
	}
	return nil
}

// Run subscribes deliver until ctx is cancelled.
func (b *InMemoryBroker) Run(ctx context.Context, ready func(), deliver DeliverFunc) error {
	b.mu.Lock()
	b.subs[&deliver] = struct{}{}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		delete(b.subs, &deliver)
	}()

	ready()
	<-ctx.Done()
	return nil
}

const (
	channelPrefix = "elgo:rt:"

	minBackoff = 200 * time.Millisecond
	maxBackoff = 10 * time.Second
	// healthInterval is how long a silent subscription is trusted before it is
	// pinged, and then how long the pong may take.
	healthInterval = 15 * time.Second
)

// RedisBroker publishes on the channel "elgo:rt:<room>". Each instance holds a
// single pattern subscription and drops the rooms it has no connections for, so
// joining and leaving rooms costs Redis nothing.
type RedisBroker struct {
	client *redis.Client
	logger *slog.Logger
}

// NewRedisBroker creates a RedisBroker. The client stays owned by the caller and
// must outlive the hub.
func NewRedisBroker(client *redis.Client, logger *slog.Logger) *RedisBroker {
	return &RedisBroker{client: client, logger: logger}
}

// Publish sends data to the subscribed instances.
func (b *RedisBroker) Publish(ctx context.Context, room string, data []byte) error {
	if err := b.client.Publish(ctx, channelPrefix+room, data).Err(); err != nil {
		return fmt.Errorf("realtime.RedisBroker.Publish: %w", err)
	}
	return nil
}

// Run keeps a subscription alive until ctx is cancelled, backing off between
// attempts. Messages published while it is down are lost.
func (b *RedisBroker) Run(ctx context.Context, ready func(), deliver DeliverFunc) error {
	backoff := minBackoff
	for ctx.Err() == nil {
		err := b.receive(ctx, func() {
			backoff = minBackoff
			ready()
		}, deliver)
		// An error caused by stopping is not worth a warning or a retry.
		if ctx.Err() == nil {
			b.logger.WarnContext(ctx, "realtime: redis subscription lost, reconnecting",
				slog.Duration("backoff", backoff), slog.Any("error", err))
			select {
			case <-ctx.Done():
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, maxBackoff)
		}
	}
	return nil
}

// receive consumes one subscription until it fails or ctx is cancelled.
func (b *RedisBroker) receive(ctx context.Context, ready func(), deliver DeliverFunc) (err error) {
	sub := b.client.PSubscribe(ctx, channelPrefix+"*")

	// Cancelling ctx does not interrupt a blocked socket read; closing does.
	closed := make(chan error, 1)
	stop := context.AfterFunc(ctx, func() { closed <- sub.Close() })
	defer func() {
		var closeErr error
		if stop() {
			closeErr = sub.Close()
		} else {
			closeErr = <-closed
		}
		if closeErr != nil && !errors.Is(closeErr, goredis.ErrClosed) && ctx.Err() == nil {
			err = errors.Join(err, fmt.Errorf("close subscription: %w", closeErr))
		}
	}()

	awaitingPong := false
	for {
		reply, receiveErr := sub.ReceiveTimeout(ctx, healthInterval)
		if receiveErr != nil {
			var netErr net.Error
			if !awaitingPong && errors.As(receiveErr, &netErr) && netErr.Timeout() {
				if pingErr := sub.Ping(ctx); pingErr != nil {
					return fmt.Errorf("ping subscription: %w", pingErr)
				}
				awaitingPong = true
				continue
			}
			return fmt.Errorf("receive: %w", receiveErr)
		}
		awaitingPong = false

		switch reply := reply.(type) {
		case *goredis.Subscription:
			ready()
		case *goredis.Message:
			if room, ok := strings.CutPrefix(reply.Channel, channelPrefix); ok {
				deliver(room, []byte(reply.Payload))
			}
		}
	}
}
