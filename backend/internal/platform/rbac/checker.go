package rbac

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	// CacheTTL bounds how long a grant can stay stale if invalidation is lost.
	CacheTTL = 2 * time.Minute
	// cacheTimeout keeps an unreachable cache from stalling permission checks.
	cacheTimeout = 250 * time.Millisecond
)

// Store is the source of truth for grants. It returns the contexts in which the
// user holds capability, and none for inactive or deleted users.
type Store interface {
	ListCapabilityScopes(ctx context.Context, userID uuid.UUID, capability string) ([]ContextRef, error)
}

// Cache is the part of a key-value store the checker needs.
type Cache interface {
	// Get returns false and a nil error when the key does not exist.
	Get(ctx context.Context, key string) (string, bool, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
	Incr(ctx context.Context, key string) error
}

// Checker answers permission questions. It is safe for concurrent use.
type Checker struct {
	store    Store
	cache    Cache
	resolver ContextResolver
	logger   *slog.Logger
}

// NewChecker creates a Checker. A nil resolver means NoAncestors.
func NewChecker(store Store, cache Cache, resolver ContextResolver, logger *slog.Logger) *Checker {
	if resolver == nil {
		resolver = NoAncestors{}
	}
	return &Checker{store: store, cache: cache, resolver: resolver, logger: logger}
}

// Can reports whether the user holds capability in the context, directly or
// through an ancestor. contextID must be nil for the system context only. On
// error the answer is always false.
func (c *Checker) Can(ctx context.Context, userID uuid.UUID, capability string, contextType ContextType, contextID *uuid.UUID) (bool, error) {
	target, err := NewContextRef(contextType, contextID)
	if err != nil {
		return false, fmt.Errorf("rbac.Can: %w", err)
	}

	scopes, err := c.scopes(ctx, userID, capability)
	if err != nil {
		return false, fmt.Errorf("rbac.Can: %w", err)
	}
	if len(scopes) == 0 {
		return false, nil
	}
	if slices.Contains(scopes, ContextRef{Type: ContextSystem}) || slices.Contains(scopes, target) {
		return true, nil
	}
	if target.Type == ContextSystem {
		return false, nil
	}

	ancestors, err := c.resolver.ResolveAncestors(ctx, target.Type, target.ID)
	if err != nil {
		return false, fmt.Errorf("rbac.Can: resolve ancestors: %w", err)
	}
	return slices.ContainsFunc(ancestors, func(ancestor ContextRef) bool {
		return slices.Contains(scopes, ancestor)
	}), nil
}

// Require is Can for callers that only need to stop: it returns an
// apperr.ErrForbidden when the capability is missing.
func (c *Checker) Require(ctx context.Context, userID uuid.UUID, capability string, contextType ContextType, contextID *uuid.UUID) error {
	allowed, err := c.Can(ctx, userID, capability, contextType, contextID)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("rbac: missing %s: %w", capability, apperr.ErrForbidden)
	}
	return nil
}

// Scopes returns the contexts in which the user holds capability, without their
// descendants. Use it to filter listings; use Can to decide about one context.
func (c *Checker) Scopes(ctx context.Context, userID uuid.UUID, capability string) ([]ContextRef, error) {
	scopes, err := c.scopes(ctx, userID, capability)
	if err != nil {
		return nil, fmt.Errorf("rbac.Scopes: %w", err)
	}
	return scopes, nil
}

// InvalidateUser discards the cached grants of a user by moving to a new
// generation, in constant time. Call it after the change has been committed.
func (c *Checker) InvalidateUser(ctx context.Context, userID uuid.UUID) error {
	// The change is already committed, so a cancelled request must not skip this.
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cacheTimeout)
	defer cancel()

	if err := c.cache.Incr(cacheCtx, generationKey(userID)); err != nil {
		return fmt.Errorf("rbac.InvalidateUser: %w", err)
	}
	return nil
}

// scopes reads through the cache and falls back to the store when it fails.
func (c *Checker) scopes(ctx context.Context, userID uuid.UUID, capability string) ([]ContextRef, error) {
	// The generation is read before the store, so that a concurrent
	// invalidation leaves anything stale under the old generation.
	key, cached, found := c.lookup(ctx, userID, capability)
	if found {
		return cached, nil
	}

	scopes, err := c.store.ListCapabilityScopes(ctx, userID, capability)
	if err != nil {
		return nil, err
	}
	if key != "" {
		c.remember(ctx, key, scopes)
	}
	return scopes, nil
}

// lookup returns the cache key of the current generation, empty when the cache
// cannot be used, and the cached scopes if there are any.
func (c *Checker) lookup(ctx context.Context, userID uuid.UUID, capability string) (string, []ContextRef, bool) {
	cacheCtx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()

	generation, ok, err := c.cache.Get(cacheCtx, generationKey(userID))
	if err != nil {
		c.warn(ctx, "read generation", err)
		return "", nil, false
	}
	if !ok {
		generation = "0"
	}
	key := "rbac:s:" + userID.String() + ":" + generation + ":" + capability

	raw, ok, err := c.cache.Get(cacheCtx, key)
	if err != nil {
		c.warn(ctx, "read scopes", err)
		return "", nil, false
	}
	if !ok {
		return key, nil, false
	}
	var scopes []ContextRef
	if err := json.Unmarshal([]byte(raw), &scopes); err != nil {
		c.warn(ctx, "decode scopes", err)
		return key, nil, false
	}
	return key, scopes, true
}

func (c *Checker) remember(ctx context.Context, key string, scopes []ContextRef) {
	raw, err := json.Marshal(scopes)
	if err != nil {
		c.warn(ctx, "encode scopes", err)
		return
	}
	cacheCtx, cancel := context.WithTimeout(ctx, cacheTimeout)
	defer cancel()
	if err := c.cache.Set(cacheCtx, key, string(raw), CacheTTL); err != nil {
		c.warn(ctx, "write scopes", err)
	}
}

func (c *Checker) warn(ctx context.Context, operation string, err error) {
	c.logger.WarnContext(ctx, "rbac cache unavailable, using the database",
		slog.String("operation", operation), slog.Any("error", err))
}

func generationKey(userID uuid.UUID) string {
	return "rbac:v:" + userID.String()
}
