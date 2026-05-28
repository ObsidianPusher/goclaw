package skills

import (
	"context"
	"errors"
	"fmt"
)

var errPipUnavailable = errors.New("python pip is unavailable")

// resolvePipCommand is intentionally disabled. GoClaw no longer uses pip for
// runtime installation or package management.
func resolvePipCommand(ctx context.Context) ([]string, error) {
	_ = ctx
	return nil, errPipUnavailable
}

// pipCommandString formats a user-facing error when pip is unavailable.
func pipCommandString() string {
	return "pip is disabled"
}

// runPipCommand executes the preferred pip invocation with the provided args.
func runPipCommand(ctx context.Context, args ...string) ([]byte, error) {
	_ = ctx
	_ = args
	return nil, errPipUnavailable
}

// runPipVersion returns the detected pip version for runtime checks.
func runPipVersion(ctx context.Context) (string, error) {
	_ = ctx
	return "", fmt.Errorf("pip is disabled")
}
