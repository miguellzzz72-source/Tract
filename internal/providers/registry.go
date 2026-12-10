package providers

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

var (
	// ErrUnknownProvider reports a provider name that was never registered.
	ErrUnknownProvider = errors.New("unknown payment provider")
	// ErrProviderNotConfigured reports a registry without a usable default.
	ErrProviderNotConfigured = errors.New("payment provider is not configured")
)

// Registry maps provider names to implementations.
//
// It is meant to be populated at startup and then shared by the HTTP server and
// every worker. Register is safe to call concurrently with Resolve and Names,
// but a provider registered after traffic started only becomes visible to new
// lookups: nothing re-reads the provider a run has already resolved.
type Registry struct {
	mu          sync.RWMutex
	byName      map[string]Provider
	defaultName string
}

// NewRegistry returns an empty registry whose default provider is defaultName.
// Names are normalized the same way Register and Resolve do: trimmed and
// lowercase, so "AbacatePay" and " abacatepay " address the same entry.
func NewRegistry(defaultName string) *Registry {
	return &Registry{
		byName:      make(map[string]Provider),
		defaultName: normalizeProviderName(defaultName),
	}
}

// Register adds p under name. Empty names, nil providers, and duplicate names
// are refused: a duplicate is a wiring mistake, not an override, and silently
// replacing a provider would make the effective payment rail depend on
// initialization order.
func (r *Registry) Register(name string, p Provider) error {
	if r == nil {
		return errors.New("provider registry is nil")
	}
	name = normalizeProviderName(name)
	if name == "" {
		return errors.New("provider name must not be empty")
	}
	if p == nil {
		return fmt.Errorf("provider %q is nil", name)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.byName[name]; exists {
		return fmt.Errorf("provider %q is already registered", name)
	}
	r.byName[name] = p
	return nil
}

// Resolve returns the provider registered under name. An empty name resolves to
// the registry default. A default that was never registered is reported as
// ErrProviderNotConfigured, not ErrUnknownProvider: the caller asked for the
// default, and the deployment failed to provide one.
func (r *Registry) Resolve(name string) (Provider, error) {
	if r == nil {
		return nil, ErrProviderNotConfigured
	}
	name = normalizeProviderName(name)

	r.mu.RLock()
	defer r.mu.RUnlock()

	if name == "" {
		if r.defaultName == "" {
			return nil, ErrProviderNotConfigured
		}
		p, ok := r.byName[r.defaultName]
		if !ok {
			return nil, fmt.Errorf("%w: default provider %q is not registered", ErrProviderNotConfigured, r.defaultName)
		}
		return p, nil
	}

	p, ok := r.byName[name]
	if !ok {
		// Names are listed because a typo in a workflow node is the most common
		// way to get here, and the list is what turns "unknown provider" into a
		// one-line fix.
		registered := r.namesLocked()
		if len(registered) == 0 {
			return nil, fmt.Errorf("%w: %q (no providers registered)", ErrUnknownProvider, name)
		}
		return nil, fmt.Errorf("%w: %q (registered: %s)", ErrUnknownProvider, name, strings.Join(registered, ", "))
	}
	return p, nil
}

// Default resolves the registry default. It is a convenience alias for Resolve("").
func (r *Registry) Default() (Provider, error) {
	return r.Resolve("")
}

// DefaultName returns the normalized name that Resolve("") addresses, or "" when
// the registry has no default. Callers use it to label results that were routed
// to the default without an explicit name.
func (r *Registry) DefaultName() string {
	if r == nil {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.defaultName
}

// Names returns the registered provider names, sorted, as a copy the caller may
// mutate.
func (r *Registry) Names() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.namesLocked()
}

// namesLocked returns a sorted copy of the registered names. The caller must
// hold r.mu.
func (r *Registry) namesLocked() []string {
	names := make([]string, 0, len(r.byName))
	for name := range r.byName {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func normalizeProviderName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
