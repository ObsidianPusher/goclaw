package skills

import (
	"context"
	"fmt"
	"regexp"
	"strings"
)

var pipPackageNormalizeRe = regexp.MustCompile(`[-_.]+`)

// pipPackageInstalled is intentionally disabled.
func pipPackageInstalled(ctx context.Context, spec string) (installed bool, version string) {
	_, _ = ctx, spec
	return false, ""
}

// pipPackageAvailableInIndex is intentionally disabled.
func pipPackageAvailableInIndex(ctx context.Context, spec string) (bool, error) {
	_, _ = ctx, spec
	return false, fmt.Errorf("pip is disabled")
}

// pipInstallCandidates returns package name variants to check before install.
// It includes the raw install spec, the import name, and any import-to-pip
// alias mapping we know about.
func pipInstallCandidates(spec string) []string {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil
	}

	importName, installSpec := splitPipSpec(spec)
	candidates := make([]string, 0, 3)
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		for _, existing := range candidates {
			if strings.EqualFold(existing, name) {
				return
			}
		}
		candidates = append(candidates, name)
	}

	add(installSpec)
	add(importName)
	if mapped := importToPipName(importName); mapped != "" {
		add(mapped)
	}
	return candidates
}

// The remaining helpers stay only so older callers compile, but they are
// deliberately inert.
func pipSourceCandidates(spec string) []string { _ = spec; return nil }
func pipSimpleIndexURL(pkg string) string     { _ = pkg; return "" }
func normalizePipPackageName(name string) string { return strings.TrimSpace(strings.ToLower(name)) }
func parsePipShowVersion(out string) string   { _ = out; return "" }
