//go:build !linux

package sandbox

import "context"

// CheckNativeSandboxAvailable is unavailable on non-Linux platforms.
func CheckNativeSandboxAvailable(ctx context.Context) error {
	return ErrSandboxDisabled
}

// NewNativeManager returns a disabled manager on non-Linux platforms.
func NewNativeManager(cfg Config) Manager {
	return &disabledNativeManager{}
}

type disabledNativeManager struct{}

func (m *disabledNativeManager) Get(ctx context.Context, key string, workspace string, cfgOverride *Config) (Sandbox, error) {
	return nil, ErrSandboxDisabled
}

func (m *disabledNativeManager) Release(ctx context.Context, key string) error { return nil }
func (m *disabledNativeManager) ReleaseAll(ctx context.Context) error          { return nil }
func (m *disabledNativeManager) Stop()                                         {}
func (m *disabledNativeManager) Stats() map[string]any {
	return map[string]any{"mode": "off", "active": 0}
}
