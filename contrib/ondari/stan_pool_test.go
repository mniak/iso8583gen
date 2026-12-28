package ondari_test

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/mniak/iso8583gen/contrib/ondari"
	"github.com/mniak/ondari/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func acquire(t *testing.T, pool mux.TagPool) string {
	t.Helper()
	tag, err := pool.Acquire()
	require.NoError(t, err)
	return tag
}

func TestSTANPoolWidth(t *testing.T) {
	tests := map[string]struct {
		options []ondari.Option
		first   string
		second  string
	}{
		"default width": {
			first:  "000001",
			second: "000002",
		},
		"width 1": {
			options: []ondari.Option{ondari.STANWidth(1)},
			first:   "1",
			second:  "2",
		},
		"width 3": {
			options: []ondari.Option{ondari.STANWidth(3)},
			first:   "001",
			second:  "002",
		},
		"width 6": {
			options: []ondari.Option{ondari.STANWidth(6)},
			first:   "000001",
			second:  "000002",
		},
		"width 12": {
			options: []ondari.Option{ondari.STANWidth(12)},
			first:   "000000000001",
			second:  "000000000002",
		},
		"nil options are ignored": {
			options: []ondari.Option{nil, ondari.STANWidth(2), nil},
			first:   "01",
			second:  "02",
		},
		"the last width wins": {
			options: []ondari.Option{ondari.STANWidth(8), ondari.STANWidth(4)},
			first:   "0001",
			second:  "0002",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			pool := ondari.STANPool(test.options...)
			assert.Equal(t, test.first, acquire(t, pool))
			assert.Equal(t, test.second, acquire(t, pool))
		})
	}
}

func TestSTANPoolWrapsAround(t *testing.T) {
	tests := map[string]struct {
		width   int
		highest uint64
	}{
		"width 1":  {width: 1, highest: 9},
		"width 3":  {width: 3, highest: 999},
		"width 6":  {width: 6, highest: 999999},
		"width 12": {width: 12, highest: 999999999999},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			pool := ondari.STANPool(ondari.STANWidth(test.width), ondari.FirstSTAN(test.highest))
			highest := strconv.FormatUint(test.highest, 10)
			require.Len(t, highest, test.width)

			assert.Equal(t, highest, acquire(t, pool))

			wrapped := acquire(t, pool)
			assert.Len(t, wrapped, test.width, "the width survives the wrap-around")
			assert.Equal(t, uint64(1), mustParse(t, wrapped))
		})
	}
}

func TestSTANPoolSkipsTagsInFlight(t *testing.T) {
	pool := ondari.STANPool(ondari.STANWidth(1))

	first := acquire(t, pool)
	require.Equal(t, "1", first)
	for range 8 {
		pool.Release(acquire(t, pool))
	}

	assert.Equal(t, "2", acquire(t, pool), "1 wrapped around but is still in flight")
}

func TestSTANPoolRunsOutOfTags(t *testing.T) {
	pool := ondari.STANPool(ondari.STANWidth(1))
	for range 9 {
		acquire(t, pool)
	}

	_, err := pool.Acquire()
	assert.ErrorIs(t, err, mux.ErrNoFreeTag)
}

func TestSTANPoolRelease(t *testing.T) {
	t.Run("a released tag is handed out again", func(t *testing.T) {
		pool := ondari.STANPool(ondari.STANWidth(1))
		tags := make([]string, 0, 9)
		for range 9 {
			tags = append(tags, acquire(t, pool))
		}
		require.Len(t, tags, 9)

		pool.Release(tags[4])
		assert.Equal(t, tags[4], acquire(t, pool))
	})

	t.Run("an exhausted pool recovers", func(t *testing.T) {
		pool := ondari.STANPool(ondari.STANWidth(1))
		for range 9 {
			acquire(t, pool)
		}
		_, err := pool.Acquire()
		require.ErrorIs(t, err, mux.ErrNoFreeTag)

		pool.Release("7")
		assert.Equal(t, "7", acquire(t, pool))
	})

	t.Run("unknown tags are ignored", func(t *testing.T) {
		pool := ondari.STANPool(ondari.STANWidth(1))
		pool.Release("unknown")
		pool.Release("1")
		pool.Abandon("unknown")

		assert.Equal(t, "1", acquire(t, pool))
	})
}

func TestSTANPoolAbandonFreesTheTagAtOnce(t *testing.T) {
	t.Run("the tag is free before the late response", func(t *testing.T) {
		pool := ondari.STANPool(ondari.STANWidth(1))
		abandoned := acquire(t, pool)
		pool.Abandon(abandoned)
		for range 8 {
			pool.Release(acquire(t, pool))
		}

		assert.Equal(t, abandoned, acquire(t, pool), "the counter needed a full cycle to reach it")
	})

	t.Run("an abandoned tag does not exhaust the pool", func(t *testing.T) {
		pool := ondari.STANPool(ondari.STANWidth(1))
		for range 9 {
			pool.Abandon(acquire(t, pool))
		}

		assert.Equal(t, "1", acquire(t, pool))
	})

	t.Run("quarantine holds abandoned tags back", func(t *testing.T) {
		pool := mux.Quarantine(ondari.STANPoolFactory(ondari.STANWidth(1)), time.Hour).NewPool()
		for range 9 {
			pool.Abandon(acquire(t, pool))
		}

		_, err := pool.Acquire()
		assert.ErrorIs(t, err, mux.ErrNoFreeTag)
	})
}

func TestSTANPoolFactoryPoolsAreIndependent(t *testing.T) {
	factory := ondari.STANPoolFactory(ondari.STANWidth(4))
	first, second := factory.NewPool(), factory.NewPool()

	assert.Equal(t, "0001", acquire(t, first))
	assert.Equal(t, "0002", acquire(t, first))
	assert.Equal(t, "0001", acquire(t, second), "each pool counts on its own")
}

func TestSTANPoolFirstSTAN(t *testing.T) {
	t.Run("starts at the given number", func(t *testing.T) {
		pool := ondari.STANPool(ondari.FirstSTAN(999998))
		assert.Equal(t, "999998", acquire(t, pool))
		assert.Equal(t, "999999", acquire(t, pool))
		assert.Equal(t, "000001", acquire(t, pool))
	})

	t.Run("every pool of the factory starts there", func(t *testing.T) {
		factory := ondari.STANPoolFactory(ondari.FirstSTAN(4242))
		assert.Equal(t, "004242", acquire(t, factory.NewPool()))
		assert.Equal(t, "004242", acquire(t, factory.NewPool()))
	})

	t.Run("overrides a random start", func(t *testing.T) {
		pool := ondari.STANPool(ondari.RandomFirstSTAN(), ondari.FirstSTAN(7))
		assert.Equal(t, "000007", acquire(t, pool))
	})
}

func TestSTANPoolRandomFirstSTAN(t *testing.T) {
	t.Run("stays inside the cycle", func(t *testing.T) {
		pool := ondari.STANPool(ondari.STANWidth(3), ondari.RandomFirstSTAN())
		for range 100 {
			tag := acquire(t, pool)
			pool.Release(tag)
			assert.Len(t, tag, 3)
			value := mustParse(t, tag)
			assert.GreaterOrEqual(t, value, uint64(1))
			assert.LessOrEqual(t, value, uint64(999))
		}
	})

	t.Run("pools do not all start at the same number", func(t *testing.T) {
		factory := ondari.STANPoolFactory(ondari.RandomFirstSTAN())
		seen := map[string]bool{}
		for range 20 {
			seen[acquire(t, factory.NewPool())] = true
		}
		assert.Greater(t, len(seen), 1)
	})

	t.Run("overrides the given first number", func(t *testing.T) {
		pool := ondari.STANPool(ondari.STANWidth(1), ondari.FirstSTAN(3), ondari.RandomFirstSTAN())
		assert.Len(t, acquire(t, pool), 1)
	})
}

func TestSTANPoolInvalidOptions(t *testing.T) {
	tests := map[string][]ondari.Option{
		"width zero":         {ondari.STANWidth(0)},
		"negative width":     {ondari.STANWidth(-1)},
		"width above 12":     {ondari.STANWidth(13)},
		"no busy tags":       {ondari.MaxBusySTANs(0)},
		"negative busy":      {ondari.MaxBusySTANs(-3)},
		"first STAN zero":    {ondari.FirstSTAN(0)},
		"first STAN too big": {ondari.STANWidth(2), ondari.FirstSTAN(100)},
	}

	for name, options := range tests {
		t.Run(name, func(t *testing.T) {
			pool := ondari.STANPool(options...)
			_, err := pool.Acquire()
			require.Error(t, err)
			assert.NotErrorIs(t, err, mux.ErrNoFreeTag, "a misconfigured pool is not an exhausted one")

			_, err = ondari.STANPoolFactory(options...).NewPool().Acquire()
			assert.Error(t, err, "every pool of the factory fails the same way")
		})
	}
}

func TestSTANPoolMaxBusySTANs(t *testing.T) {
	pool := ondari.STANPool(ondari.STANWidth(2), ondari.MaxBusySTANs(1))
	first := acquire(t, pool)
	for range 98 {
		pool.Release(acquire(t, pool))
	}

	_, err := pool.Acquire()
	assert.ErrorIs(t, err, mux.ErrNoFreeTag, "the single attempt landed on the tag in flight")
	pool.Release(first)
	assert.Equal(t, "02", acquire(t, pool))
}

func TestSTANPoolIsSafeForConcurrentUse(t *testing.T) {
	pool := ondari.STANPool()

	var mu sync.Mutex
	inFlight := map[string]bool{}
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 500 {
				tag, err := pool.Acquire()
				if !assert.NoError(t, err) {
					return
				}
				assert.Len(t, tag, 6)

				mu.Lock()
				duplicate := inFlight[tag]
				inFlight[tag] = true
				mu.Unlock()
				assert.False(t, duplicate, "STAN %s handed out twice while in flight", tag)

				mu.Lock()
				delete(inFlight, tag)
				mu.Unlock()

				if i%2 == 0 {
					pool.Release(tag)
				} else {
					pool.Abandon(tag)
				}
			}
		}()
	}
	wg.Wait()
}

func mustParse(t *testing.T, tag string) uint64 {
	t.Helper()
	value, err := strconv.ParseUint(tag, 10, 64)
	require.NoError(t, err)
	return value
}
