package ondari

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"sync"

	"github.com/mniak/ondari/mux"
)

// DefaultSTANWidth is how many digits a System Trace Audit Number has unless
// [STANWidth] says otherwise. It is the width of ISO 8583 field 11.
const DefaultSTANWidth = 6

// MinSTANWidth and MaxSTANWidth are the smallest and largest widths accepted
// by [STANWidth].
const (
	MinSTANWidth = 1
	MaxSTANWidth = 12
)

// DefaultMaxBusySTANs is how many numbers in flight in a row [STANPool] skips
// before Acquire gives up, unless [MaxBusySTANs] says otherwise.
const DefaultMaxBusySTANs = 16

// Option configures [STANPool] and [STANPoolFactory]. A nil Option is
// ignored, and the last option of a kind wins.
type Option func(*stanConfig)

type stanConfig struct {
	width       int
	maxBusy     int
	first       uint64
	randomFirst bool
}

// STANWidth sets how many digits each number has, so n is the length of every
// tag the pool hands out. It defaults to [DefaultSTANWidth] and must be
// between [MinSTANWidth] and [MaxSTANWidth]; any other width makes Acquire
// fail with an error that does not match [mux.ErrNoFreeTag], instead of
// panicking.
func STANWidth(n int) Option {
	return func(c *stanConfig) { c.width = n }
}

// MaxBusySTANs sets how many consecutive numbers still in flight Acquire
// skips before it fails with [mux.ErrNoFreeTag]. It defaults to
// [DefaultMaxBusySTANs] and must be positive; zero or less makes Acquire fail
// with an error that does not match [mux.ErrNoFreeTag], instead of panicking.
func MaxBusySTANs(n int) Option {
	return func(c *stanConfig) { c.maxBusy = n }
}

// FirstSTAN sets the first number the pool hands out. It defaults to 1 and
// must be between 1 and the largest number of the configured width, that is
// 999999 at the default width; any other value makes Acquire fail with an
// error that does not match [mux.ErrNoFreeTag], instead of panicking. It
// overrides [RandomFirstSTAN].
func FirstSTAN(n uint64) Option {
	return func(c *stanConfig) {
		c.first = n
		c.randomFirst = false
	}
}

// RandomFirstSTAN starts each pool at a point of the cycle drawn from
// crypto/rand when the pool is created, instead of at 1. It is what several
// clients sharing one acquirer link want, so that restarting them does not
// have them all trace the same numbers again. A draw that fails makes Acquire
// fail with that error. It overrides [FirstSTAN].
func RandomFirstSTAN() Option {
	return func(c *stanConfig) { c.randomFirst = true }
}

// STANPool returns one pool of ISO 8583 System Trace Audit Numbers, a
// [mux.TagPool] whose tags are zero-padded decimal strings of the configured
// width: "000001", "000002", and so on up to "999999", then back to "000001".
// See [STANPoolFactory] for the behaviour of the pool and [Option] for the
// options.
func STANPool(opts ...Option) mux.TagPool {
	return newSTANPool(opts)
}

// STANPoolFactory returns a tag pool factory whose pools hand out ISO 8583
// System Trace Audit Numbers, as zero-padded decimal strings of the
// configured width: "000001", "000002", and so on up to "999999", then back
// to "000001". Each pool counts on its own, starting at 1 or where
// [RandomFirstSTAN] and [FirstSTAN] say, and wraps around, skipping numbers
// still in flight; after [DefaultMaxBusySTANs] numbers in flight in a row,
// Acquire fails with [mux.ErrNoFreeTag] wrapped in an error naming the pool.
//
// Abandon releases the number at once, as [mux.SequentialTags] does, since
// the counter only reaches it again after a full cycle, which is 999999
// requests at the default width. Wrap the factory with [mux.Quarantine] to
// keep abandoned numbers out of use for a fixed duration instead, for a peer
// that answers a trace number long after the request was given up on.
//
// Invalid options do not panic; they make every Acquire of every pool fail
// with an error describing them, which does not match [mux.ErrNoFreeTag]. The
// pools are safe for concurrent use.
func STANPoolFactory(opts ...Option) mux.TagPoolFactory {
	return mux.TagPoolFactoryFunc(func() mux.TagPool {
		return newSTANPool(opts)
	})
}

type stanPool struct {
	width   int
	maxBusy int
	highest uint64
	err     error

	mu       sync.Mutex
	counter  uint64
	inFlight map[string]struct{}
}

func newSTANPool(opts []Option) *stanPool {
	cfg := stanConfig{
		width:   DefaultSTANWidth,
		maxBusy: DefaultMaxBusySTANs,
		first:   1,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	pool := &stanPool{inFlight: make(map[string]struct{})}
	if cfg.width < MinSTANWidth || cfg.width > MaxSTANWidth {
		pool.err = fmt.Errorf("iso8583gen/contrib/ondari: STAN width must be between %d and %d, got %d",
			MinSTANWidth, MaxSTANWidth, cfg.width)
		return pool
	}
	if cfg.maxBusy < 1 {
		pool.err = fmt.Errorf("iso8583gen/contrib/ondari: the number of busy STANs to skip must be positive, got %d",
			cfg.maxBusy)
		return pool
	}

	pool.width = cfg.width
	pool.maxBusy = cfg.maxBusy
	pool.highest = pow10(cfg.width) - 1

	switch {
	case cfg.randomFirst:
		n, err := rand.Int(rand.Reader, new(big.Int).SetUint64(pool.highest))
		if err != nil {
			pool.err = fmt.Errorf("iso8583gen/contrib/ondari: random first STAN: %w", err)
			return pool
		}
		pool.counter = n.Uint64()
	case cfg.first < 1 || cfg.first > pool.highest:
		pool.err = fmt.Errorf("iso8583gen/contrib/ondari: first STAN must be between 1 and %d, got %d",
			pool.highest, cfg.first)
	default:
		pool.counter = cfg.first - 1
	}
	return pool
}

// Acquire returns the next System Trace Audit Number that is not in flight.
func (p *stanPool) Acquire() (string, error) {
	if p.err != nil {
		return "", p.err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for range p.maxBusy {
		p.counter++
		if p.counter > p.highest {
			p.counter = 1
		}
		tag := formatSTAN(p.counter, p.width)
		if _, busy := p.inFlight[tag]; !busy {
			p.inFlight[tag] = struct{}{}
			return tag, nil
		}
	}
	return "", fmt.Errorf("iso8583gen/contrib/ondari: %d STANs in flight in a row: %w", p.maxBusy, mux.ErrNoFreeTag)
}

// Release makes tag available again. A tag the pool never handed out, or
// already took back, is ignored.
func (p *stanPool) Release(tag string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.inFlight, tag)
}

// Abandon releases tag at once, since the counter only reaches it again after
// a full cycle.
func (p *stanPool) Abandon(tag string) {
	p.Release(tag)
}

func formatSTAN(value uint64, width int) string {
	digits := make([]byte, width)
	for i := width - 1; i >= 0; i-- {
		digits[i] = '0' + byte(value%10)
		value /= 10
	}
	return string(digits)
}

func pow10(n int) uint64 {
	result := uint64(1)
	for range n {
		result *= 10
	}
	return result
}
