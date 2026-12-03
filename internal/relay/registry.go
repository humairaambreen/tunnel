package relay

import (
	"errors"
	"sync"
	"time"
)

// holdFor is how long a name stays reserved for its owner after they drop,
// so a flaky Wi-Fi reconnect doesn't lose your URL to a stranger.
const holdFor = 10 * time.Minute

var errTaken = errors.New("name is taken")

type hold struct {
	key   [32]byte
	until time.Time
}

// Registry maps names to live tunnels and remembers recently freed names.
type Registry struct {
	mu   sync.RWMutex
	live map[string]*Tunnel
	held map[string]hold
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{live: map[string]*Tunnel{}, held: map[string]hold{}}
}

// Get returns the live tunnel with this name, or nil.
func (r *Registry) Get(name string) *Tunnel {
	if name == "" {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.live[name]
}

// Claim registers t under its name. If the same owner already has a live
// tunnel with that name (a reconnect), the old one is returned so the caller
// can close it. A different owner gets errTaken.
func (r *Registry) Claim(t *Tunnel) (replaced *Tunnel, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	r.sweep(now)

	if cur, ok := r.live[t.Name]; ok {
		if cur.key != t.key {
			return nil, errTaken
		}
		r.live[t.Name] = t
		return cur, nil
	}
	if h, ok := r.held[t.Name]; ok && h.key != t.key && h.until.After(now) {
		return nil, errTaken
	}
	delete(r.held, t.Name)
	r.live[t.Name] = t
	return nil, nil
}

// Release removes t (if it is still the current owner of its name) and keeps
// the name reserved for its owner for a while.
func (r *Registry) Release(t *Tunnel) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.live[t.Name] != t {
		return // already replaced by a reconnect
	}
	delete(r.live, t.Name)
	r.held[t.Name] = hold{key: t.key, until: time.Now().Add(holdFor)}
}

// Count returns how many tunnels are live.
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.live)
}

// sweep drops expired holds. Cheap, and only does work when the map is big.
func (r *Registry) sweep(now time.Time) {
	if len(r.held) < 256 {
		return
	}
	for name, h := range r.held {
		if h.until.Before(now) {
			delete(r.held, name)
		}
	}
}
