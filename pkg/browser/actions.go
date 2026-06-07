package browser

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/input"
	"github.com/go-rod/rod/lib/proto"
)

// Click clicks an element by ref.
func (m *Manager) Click(ctx context.Context, targetID, ref string, opts ClickOpts) error {
	_, el, err := m.getPageAndResolve(ctx, targetID, ref)
	if err != nil {
		return err
	}

	button := proto.InputMouseButtonLeft
	if opts.Button == "right" {
		button = proto.InputMouseButtonRight
	} else if opts.Button == "middle" {
		button = proto.InputMouseButtonMiddle
	}

	clickCount := 1
	if opts.DoubleClick {
		clickCount = 2
	}

	return el.Click(button, clickCount)
}

// Type types text into an element by ref.
func (m *Manager) Type(ctx context.Context, targetID, ref, text string, opts TypeOpts) error {
	page, el, err := m.getPageAndResolve(ctx, targetID, ref)
	if err != nil {
		return err
	}

	// Focus the element first
	if err := el.Click(proto.InputMouseButtonLeft, 1); err != nil {
		return fmt.Errorf("focus element: %w", err)
	}
	time.Sleep(50 * time.Millisecond)

	if opts.Slowly {
		// Type character by character with delay
		for _, ch := range text {
			if err := el.Input(string(ch)); err != nil {
				return fmt.Errorf("type input: %w", err)
			}
			time.Sleep(50 * time.Millisecond)
		}
	} else {
		if err := el.Input(text); err != nil {
			return fmt.Errorf("type input: %w", err)
		}
	}

	if opts.Submit {
		time.Sleep(50 * time.Millisecond)
		_ = page.Keyboard.Press(input.Enter)
	}

	return nil
}

// Press presses a keyboard key.
func (m *Manager) Press(ctx context.Context, targetID, key string) error {
	tenantID := tenantIDFromCtx(ctx)
	m.mu.Lock()
	page, err := m.getPageForTenant(targetID, tenantID)
	m.mu.Unlock()
	if err != nil {
		return err
	}

	k := mapKey(key)
	return page.Keyboard.Press(k)
}

// Hover hovers over an element by ref.
func (m *Manager) Hover(ctx context.Context, targetID, ref string) error {
	_, el, err := m.getPageAndResolve(ctx, targetID, ref)
	if err != nil {
		return err
	}

	return el.Hover()
}

// Wait waits for a condition on a page.
func (m *Manager) Wait(ctx context.Context, targetID string, opts WaitOpts) error {
	if _, ok := ctx.Deadline(); !ok && m.actionTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, m.actionTimeout)
		defer cancel()
	}

	tenantID := tenantIDFromCtx(ctx)
	m.mu.Lock()
	page, err := m.getPageForTenant(targetID, tenantID)
	m.mu.Unlock()
	if err != nil {
		return err
	}

	// Simple time wait
	if opts.TimeMs > 0 {
		select {
		case <-time.After(time.Duration(opts.TimeMs) * time.Millisecond):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	// Wait for text to appear
	if opts.Text != "" {
		return waitForText(ctx, page, opts.Text)
	}

	// Wait for text to disappear
	if opts.TextGone != "" {
		return waitForTextGone(ctx, page, opts.TextGone)
	}

	// Wait for URL
	if opts.URL != "" {
		return waitForURL(ctx, page, opts.URL)
	}

	// Wait for a JavaScript predicate to become truthy.
	if opts.Fn != "" {
		return waitForJS(ctx, page, opts.Fn)
	}

	// Default: wait for page to stabilize
	waitStable(page)
	return nil
}

// Evaluate runs JavaScript on a page.
func (m *Manager) Evaluate(ctx context.Context, targetID, js string) (string, error) {
	tenantID := tenantIDFromCtx(ctx)
	m.mu.Lock()
	page, err := m.getPageForTenant(targetID, tenantID)
	m.mu.Unlock()
	if err != nil {
		return "", err
	}

	result, err := page.Eval(js)
	if err != nil {
		return "", fmt.Errorf("evaluate: %w", err)
	}

	return result.Value.String(), nil
}

// mapKey converts a key name string to a Rod keyboard key.
func mapKey(key string) input.Key {
	switch key {
	case "Enter":
		return input.Enter
	case "Tab":
		return input.Tab
	case "Escape":
		return input.Escape
	case "Backspace":
		return input.Backspace
	case "Delete":
		return input.Delete
	case "ArrowUp":
		return input.ArrowUp
	case "ArrowDown":
		return input.ArrowDown
	case "ArrowLeft":
		return input.ArrowLeft
	case "ArrowRight":
		return input.ArrowRight
	case "Home":
		return input.Home
	case "End":
		return input.End
	case "PageUp":
		return input.PageUp
	case "PageDown":
		return input.PageDown
	case "Space":
		return input.Space
	default:
		// Try single character
		if len(key) == 1 {
			return input.Key(key[0])
		}
		return input.Enter
	}
}

func waitForText(ctx context.Context, page *rod.Page, text string) error {
	pattern := regexp.QuoteMeta(text)
	return waitUntil(ctx, 250*time.Millisecond, func() (bool, error) {
		el, err := page.ElementR("*", pattern)
		if err != nil || el == nil {
			return false, nil
		}
		return true, nil
	})
}

func waitForTextGone(ctx context.Context, page *rod.Page, text string) error {
	pattern := regexp.QuoteMeta(text)
	return waitUntil(ctx, 250*time.Millisecond, func() (bool, error) {
		el, err := page.ElementR("*", pattern)
		if err != nil || el == nil {
			return true, nil
		}
		return false, nil
	})
}

func waitForURL(ctx context.Context, page *rod.Page, want string) error {
	return waitUntil(ctx, 250*time.Millisecond, func() (bool, error) {
		info, err := page.Info()
		if err != nil || info == nil {
			return false, nil
		}
		current := info.URL
		return current == want || strings.Contains(current, want), nil
	})
}

func waitForJS(ctx context.Context, page *rod.Page, js string) error {
	return waitUntil(ctx, 250*time.Millisecond, func() (bool, error) {
		res, err := page.Eval(js)
		if err != nil || res == nil {
			return false, nil
		}
		return res.Value.Bool(), nil
	})
}

func waitUntil(ctx context.Context, interval time.Duration, condition func() (bool, error)) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		ok, err := condition()
		if err != nil {
			return err
		}
		if ok {
			return nil
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
