package safego

import (
	"fmt"
	"log/slog"
	"runtime/debug"
)

// Go launches a goroutine with panic recovery.
// Any panic in fn will be logged with stack trace instead of crashing the process.
func Go(fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("goroutine.panic",
					"panic", r,
					"stack", string(debug.Stack()),
				)
			}
		}()
		fn()
	}()
}

// GoWithName launches a goroutine with panic recovery and a descriptive name for logging.
func GoWithName(name string, fn func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("goroutine.panic",
					"name", name,
					"panic", r,
					"stack", string(debug.Stack()),
				)
			}
		}()
		fn()
	}()
}

// Try executes fn and returns any panic as an error instead of propagating it.
// Useful for converting panic-based APIs to error-based code.
func Try(fn func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v\nstack:\n%s", r, debug.Stack())
		}
	}()
	fn()
	return nil
}
