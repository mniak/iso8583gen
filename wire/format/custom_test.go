package format

import (
	"encoding/binary"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// riskScore is a small Custom implementation: a big-endian uint16 score.
type riskScore struct{}

func (riskScore) Encode(v any) ([]byte, error) {
	n, ok := v.(uint16)
	if !ok {
		return nil, fmt.Errorf("riskScore: want uint16, got %T", v)
	}
	return binary.BigEndian.AppendUint16(nil, n), nil
}

func (riskScore) Decode(data []byte) (any, int, error) {
	if len(data) < 2 {
		return nil, 0, truncated("riskScore", 2, len(data))
	}
	return binary.BigEndian.Uint16(data), 2, nil
}

func TestRegistryRegisterAndLookup(t *testing.T) {
	var r Registry // the zero value must be usable
	assert.Equal(t, 0, r.Len())
	assert.False(t, r.Has("acme.RiskScore"))

	require.NoError(t, r.Register("acme.RiskScore", riskScore{}))
	assert.True(t, r.Has("acme.RiskScore"))
	assert.Equal(t, 1, r.Len())

	got, err := r.Lookup("acme.RiskScore")
	require.NoError(t, err)

	wire, err := got.Encode(uint16(4242))
	require.NoError(t, err)
	assert.Equal(t, []byte{0x10, 0x92}, wire)

	value, consumed, err := got.Decode(append(wire, 0xFF))
	require.NoError(t, err)
	assert.Equal(t, uint16(4242), value)
	assert.Equal(t, 2, consumed)
}

func TestRegistryUnknownKey(t *testing.T) {
	r := NewRegistry()
	_, err := r.Lookup("acme.Missing")
	require.ErrorIs(t, err, ErrUnknownCustomFormat)
	assert.Contains(t, err.Error(), `"acme.Missing"`)
}

func TestRegistryDuplicateKey(t *testing.T) {
	r := NewRegistry()
	require.NoError(t, r.Register("k", riskScore{}))

	err := r.Register("k", riskScore{})
	require.ErrorIs(t, err, ErrDuplicateCustomFormat)

	require.NoError(t, r.Replace("k", CustomFuncs{}))
	got, err := r.Lookup("k")
	require.NoError(t, err)
	assert.IsType(t, CustomFuncs{}, got)
}

func TestRegistryReplaceOnEmptyRegistry(t *testing.T) {
	var r Registry
	require.NoError(t, r.Replace("k", riskScore{}))
	assert.True(t, r.Has("k"))
}

func TestRegistryRejectsEmptyKeyAndNilFormat(t *testing.T) {
	r := NewRegistry()
	require.ErrorIs(t, r.Register("", riskScore{}), ErrUnknownCustomFormat)
	require.ErrorIs(t, r.Register("k", nil), ErrUnknownCustomFormat)
	require.ErrorIs(t, r.Replace("", riskScore{}), ErrUnknownCustomFormat)
	require.ErrorIs(t, r.Replace("k", nil), ErrUnknownCustomFormat)
	assert.Equal(t, 0, r.Len())
}

func TestRegistryUnregisterAndKeys(t *testing.T) {
	r := NewRegistry()
	require.NoError(t, r.Register("b", riskScore{}))
	require.NoError(t, r.Register("a", riskScore{}))
	require.NoError(t, r.Register("c", riskScore{}))

	assert.Equal(t, []string{"a", "b", "c"}, r.Keys())
	assert.True(t, r.Unregister("b"))
	assert.False(t, r.Unregister("b"))
	assert.Equal(t, []string{"a", "c"}, r.Keys())
	assert.Empty(t, NewRegistry().Keys())
}

func TestDefaultRegistryIsUsable(t *testing.T) {
	const key = "iso8583gen.test.DefaultRegistry"
	require.NoError(t, DefaultRegistry.Register(key, riskScore{}))
	t.Cleanup(func() { DefaultRegistry.Unregister(key) })

	got, err := DefaultRegistry.Lookup(key)
	require.NoError(t, err)
	assert.NotNil(t, got)
}

// TestRegistryConcurrentAccess exercises the registry from many goroutines so
// `go test -race` can prove the locking is sound.
func TestRegistryConcurrentAccess(t *testing.T) {
	r := NewRegistry()
	const workers = 16
	const rounds = 200

	var wg sync.WaitGroup
	wg.Add(4 * workers)

	for w := range workers {
		go func() {
			defer wg.Done()
			for i := range rounds {
				_ = r.Register(fmt.Sprintf("writer-%d-%d", w, i), riskScore{})
			}
		}()
		go func() {
			defer wg.Done()
			for i := range rounds {
				_ = r.Replace(fmt.Sprintf("shared-%d", i%8), riskScore{})
			}
		}()
		go func() {
			defer wg.Done()
			for i := range rounds {
				_, _ = r.Lookup(fmt.Sprintf("writer-%d-%d", w, i))
				_ = r.Has(fmt.Sprintf("shared-%d", i%8))
				_ = r.Len()
			}
		}()
		go func() {
			defer wg.Done()
			for i := range rounds {
				_ = r.Keys()
				r.Unregister(fmt.Sprintf("shared-%d", i%8))
			}
		}()
	}
	wg.Wait()

	for w := range workers {
		for i := range rounds {
			assert.True(t, r.Has(fmt.Sprintf("writer-%d-%d", w, i)))
		}
	}
}

func TestCustomFuncs(t *testing.T) {
	c := CustomFuncs{
		EncodeFunc: func(v any) ([]byte, error) { return []byte(v.(string)), nil },
		DecodeFunc: func(data []byte) (any, int, error) { return string(data), len(data), nil },
	}

	wire, err := c.Encode("hello")
	require.NoError(t, err)
	assert.Equal(t, "hello", string(wire))

	value, consumed, err := c.Decode([]byte("hello"))
	require.NoError(t, err)
	assert.Equal(t, "hello", value)
	assert.Equal(t, 5, consumed)
}

func TestCustomFuncsZeroValue(t *testing.T) {
	var c CustomFuncs
	_, err := c.Encode("x")
	require.ErrorIs(t, err, ErrUnknownCustomFormat)

	_, _, err = c.Decode(nil)
	require.ErrorIs(t, err, ErrUnknownCustomFormat)
}

// Custom must be satisfiable by both a named type and CustomFuncs.
var (
	_ Custom = riskScore{}
	_ Custom = CustomFuncs{}
)
