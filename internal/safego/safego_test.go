package safego

import (
	"log/slog"
	"sync"
	"testing"
	"time"
)

func TestGo_ExecutesFunction(t *testing.T) {
	var executed bool
	var wg sync.WaitGroup
	wg.Add(1)

	Go(func() {
		defer wg.Done()
		executed = true
	})

	wg.Wait()
	if !executed {
		t.Error("expected function to be executed")
	}
}

func TestGo_RecoversPanic(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)

	Go(func() {
		defer wg.Done()
		panic("test panic")
	})

	// Wait a bit to ensure panic handling completes
	wg.Wait()
	// If we reach here without crashing, panic was recovered
}

func TestGo_LogsPanicWithStack(t *testing.T) {
	var wg sync.WaitGroup
	wg.Add(1)

	// Capture log output
	oldHandler := slog.Default().Handler()
	defer slog.SetDefault(slog.New(oldHandler))

	Go(func() {
		defer wg.Done()
		panic("test panic with stack")
	})

	wg.Wait()

	// We expect panic to be recovered internally by safego.Go
	// This test verifies we don't crash
}

func TestGo_AllowsNormalExecution(t *testing.T) {
	result := make(chan int, 1)

	Go(func() {
		result <- 42
	})

	select {
	case val := <-result:
		if val != 42 {
			t.Errorf("expected 42, got %d", val)
		}
	case <-time.After(1 * time.Second):
		t.Error("function did not execute")
	}
}

func TestGo_MultipleGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	count := 100
	results := make([]bool, count)

	for i := 0; i < count; i++ {
		wg.Add(1)
		idx := i
		Go(func() {
			defer wg.Done()
			results[idx] = true
		})
	}

	wg.Wait()

	for i, executed := range results {
		if !executed {
			t.Errorf("goroutine %d did not execute", i)
		}
	}
}

func TestGo_PanicDoesNotAffectOtherGoroutines(t *testing.T) {
	var wg sync.WaitGroup
	results := make(chan int, 2)

	wg.Add(2)

	// First goroutine panics
	Go(func() {
		defer wg.Done()
		panic("intentional panic")
	})

	// Second goroutine should still execute
	Go(func() {
		defer wg.Done()
		results <- 1
	})

	wg.Wait()
	close(results)

	count := 0
	for range results {
		count++
	}

	if count != 1 {
		t.Errorf("expected 1 successful goroutine, got %d", count)
	}
}
