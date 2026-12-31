package pkg

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

func TestTokenBucketLimiterConcurrentAllow(t *testing.T) {
	const (
		tools        = 20
		callsPerTool = 20
		burst        = 5
	)

	// With no refill, each tool lets exactly burst calls through.
	limiter := NewTokenBucketLimiter(Rate{Limit: 0, Burst: burst})

	allowed := make([]int64, tools)
	start := make(chan struct{})

	var wg sync.WaitGroup
	for i := 0; i < tools*callsPerTool; i++ {
		tool := i % tools
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if limiter.Allow(fmt.Sprintf("tool-%d", tool)) {
				atomic.AddInt64(&allowed[tool], 1)
			}
		}()
	}
	close(start)
	wg.Wait()

	for tool, got := range allowed {
		if got != burst {
			t.Errorf("tool-%d: %d calls allowed, want %d", tool, got, burst)
		}
	}
}
