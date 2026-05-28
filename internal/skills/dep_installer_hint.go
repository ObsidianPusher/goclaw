package skills

// dependencyBuildFailHint is intentionally disabled. GoClaw no longer tries to
// suggest or auto-install runtime dependencies from shell output.
func dependencyBuildFailHint(pkg, combinedOutput string) string {
	_, _ = pkg, combinedOutput
	return ""
}
