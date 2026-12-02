package raster

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTypesetterPool(t *testing.T) {
	t.Run("a caller beyond the limit waits for a release instead of loading another font set", func(t *testing.T) {
		r, err := New()
		require.NoError(t, err)
		held := make([]*typesetter, 0, r.typesetters.limit)
		for i := 0; i < r.typesetters.limit; i++ {
			ts, err := r.typesetters.acquire()
			require.NoError(t, err)
			held = append(held, ts)
		}
		got := make(chan *typesetter)
		go func() {
			ts, _ := r.typesetters.acquire()
			got <- ts
		}()
		select {
		case <-got:
			t.Fatal("acquire returned while every font set was in use")
		case <-time.After(100 * time.Millisecond):
		}
		r.typesetters.release(held[0])
		select {
		case ts := <-got:
			assert.Same(t, held[0], ts)
		case <-time.After(2 * time.Second):
			t.Fatal("acquire did not return after a release")
		}
		assert.Equal(t, r.typesetters.limit, r.typesetters.created)
	})
}
