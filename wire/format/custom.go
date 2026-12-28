package format

import (
	"fmt"
	"slices"
	"sync"
)

// Custom is a caller-supplied codec for a schema custom type.
//
// Decode is given the remaining input and reports how many bytes it consumed,
// so a custom format can frame itself. Implementations must be safe for
// concurrent use, must not retain or mutate data, and must report an error
// rather than consume more bytes than they were given.
type Custom interface {
	// Encode converts a value into its wire representation.
	Encode(v any) ([]byte, error)
	// Decode reads a value from the front of data, returning the value and
	// the number of bytes it consumed.
	Decode(data []byte) (value any, consumed int, err error)
}

// Registry maps the string keys of schema custom types to their
// implementations.
//
// The zero value is an empty registry, ready to use. All methods are safe for
// concurrent use by multiple goroutines.
type Registry struct {
	mu      sync.RWMutex
	formats map[string]Custom
}

// NewRegistry returns an empty registry. The zero Registry works just as well;
// this constructor exists for callers that prefer an explicit one.
func NewRegistry() *Registry { return &Registry{} }

// DefaultRegistry is the registry used when a caller does not supply one.
var DefaultRegistry = NewRegistry()

// Register adds c under key.
//
// It reports an error wrapping ErrUnknownCustomFormat when key is empty or c is
// nil, and one wrapping ErrDuplicateCustomFormat when key is already
// registered. Use Replace to overwrite an existing entry.
func (r *Registry) Register(key string, c Custom) error {
	if err := validCustom(key, c); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.formats[key]; ok {
		return fmt.Errorf("%w: %q", ErrDuplicateCustomFormat, key)
	}
	if r.formats == nil {
		r.formats = make(map[string]Custom)
	}
	r.formats[key] = c
	return nil
}

// Replace adds c under key, overwriting any existing entry.
func (r *Registry) Replace(key string, c Custom) error {
	if err := validCustom(key, c); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.formats == nil {
		r.formats = make(map[string]Custom)
	}
	r.formats[key] = c
	return nil
}

// Unregister removes key and reports whether it was present.
func (r *Registry) Unregister(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.formats[key]; !ok {
		return false
	}
	delete(r.formats, key)
	return true
}

// Lookup returns the format registered under key, or an error wrapping
// ErrUnknownCustomFormat when there is none.
func (r *Registry) Lookup(key string) (Custom, error) {
	r.mu.RLock()
	c, ok := r.formats[key]
	r.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownCustomFormat, key)
	}
	return c, nil
}

// Has reports whether key is registered.
func (r *Registry) Has(key string) bool {
	r.mu.RLock()
	_, ok := r.formats[key]
	r.mu.RUnlock()
	return ok
}

// Keys returns the registered keys in lexical order.
func (r *Registry) Keys() []string {
	r.mu.RLock()
	keys := make([]string, 0, len(r.formats))
	for k := range r.formats {
		keys = append(keys, k)
	}
	r.mu.RUnlock()
	slices.Sort(keys)
	return keys
}

// Len returns the number of registered formats.
func (r *Registry) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.formats)
}

func validCustom(key string, c Custom) error {
	if key == "" {
		return fmt.Errorf("%w: empty key", ErrUnknownCustomFormat)
	}
	if c == nil {
		return fmt.Errorf("%w: nil format for key %q", ErrUnknownCustomFormat, key)
	}
	return nil
}

// CustomFuncs adapts a pair of functions to the Custom interface, so a simple
// format needs no named type.
type CustomFuncs struct {
	// EncodeFunc converts a value into its wire representation.
	EncodeFunc func(v any) ([]byte, error)
	// DecodeFunc reads a value from the front of data.
	DecodeFunc func(data []byte) (any, int, error)
}

// Encode implements Custom. It reports an error wrapping
// ErrUnknownCustomFormat when EncodeFunc is nil.
func (f CustomFuncs) Encode(v any) ([]byte, error) {
	if f.EncodeFunc == nil {
		return nil, fmt.Errorf("%w: no encode function", ErrUnknownCustomFormat)
	}
	return f.EncodeFunc(v)
}

// Decode implements Custom. It reports an error wrapping
// ErrUnknownCustomFormat when DecodeFunc is nil.
func (f CustomFuncs) Decode(data []byte) (any, int, error) {
	if f.DecodeFunc == nil {
		return nil, 0, fmt.Errorf("%w: no decode function", ErrUnknownCustomFormat)
	}
	return f.DecodeFunc(data)
}
