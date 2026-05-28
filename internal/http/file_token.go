package http

import (
	"crypto/hmac"
	crypto_rand "crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// FileTokenTTL is the default TTL for signed file tokens.
const FileTokenTTL = 5 * time.Minute

var (
	fileSigningKey     string
	fileSigningKeyOnce sync.Once
)

var workspaceRelativePrefixes = []string{
	"system/",
	"generated/",
	"ws/",
	"teams/",
	"tenants/",
	".uploads/",
	"_system/",
}

// FileSigningKey returns a random 32-byte key for HMAC file token signing.
// Generated once at startup, lives in memory only. Tokens expire on restart
// which is acceptable for the short TTL — clients re-fetch signed URLs on reconnect.
func FileSigningKey() string {
	fileSigningKeyOnce.Do(func() {
		b := make([]byte, 32)
		crypto_rand.Read(b)
		fileSigningKey = base64.RawURLEncoding.EncodeToString(b)
	})
	return fileSigningKey
}

// SignFileToken creates a short-lived HMAC token for file access.
// Token format: {base64url_hmac_32bytes}.{unix_expiry}.
// The path is bound into the signature so tokens can't be reused for other files.
func SignFileToken(path, secret string, ttl time.Duration) string {
	expiry := time.Now().Add(ttl).Unix()
	sig := fileTokenHMAC(path, secret, expiry)
	return fmt.Sprintf("%s.%d", sig, expiry)
}

// VerifyFileToken validates a signed file token against a path and secret.
// Returns true if the HMAC matches and the token has not expired.
func VerifyFileToken(token, path, secret string) bool {
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 {
		return false
	}
	expiry, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().Unix() > expiry {
		return false
	}
	expected := fileTokenHMAC(path, secret, expiry)
	return hmac.Equal([]byte(parts[0]), []byte(expected))
}

// fileTokenHMAC computes the HMAC signature component.
func fileTokenHMAC(path, secret string, expiry int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(fmt.Appendf(nil, "%s:%d", path, expiry))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// SignMediaPath converts a media ref path to a signed /v1/files/ URL.
// Handles legacy data where paths may already contain /v1/files/ prefixes
// and stale ?ft= tokens from prior signing bugs.
func SignMediaPath(rawPath, secret string) string {
	return SignMediaPathWithWorkspace(rawPath, "", secret)
}

// SignMediaPathWithWorkspace converts a workspace-relative or absolute media path
// to a signed /v1/files/ URL using the provided workspace root as the base for
// relative paths. Relative paths are resolved against workspace before signing.
func SignMediaPathWithWorkspace(rawPath, workspace, secret string) string {
	if rawPath == "" {
		return ""
	}
	absPath, ok := resolveFilePath(rawPath, workspace)
	if !ok {
		return ""
	}
	urlPath := canonicalFileURLPath(absPath)
	ft := SignFileToken(urlPath, secret, FileTokenTTL)
	return urlPath + "?ft=" + ft
}

// fileURLRe matches /v1/files/... and /v1/media/... URLs in markdown and plain text.
// Captures the full URL path (stops at whitespace, closing paren, quote, or angle bracket).
var fileURLRe = regexp.MustCompile(`(/v1/(?:files|media)/[^\s)"'<>]+)`)

// SignFileURLs finds all /v1/files/ and /v1/media/ URLs in content and appends
// a signed ?ft= token. Used at delivery time (WS events, HTTP responses) to avoid
// persisting tokens in session messages. Also heals legacy data issues:
//   - Strips stale ?ft= tokens and re-signs with fresh tokens
//   - Fixes double /v1/files/v1/files/ prefix from old media mutation bug
//   - Cleans ?ft= from markdown link display text [name?ft=xxx](url) → [name](url)
func SignFileURLs(content, secret string) string {
	return SignFileURLsWithWorkspace(content, "", secret)
}

// SignFileURLsWithWorkspace finds file URLs and workspace-relative file links
// in content and appends a signed ?ft= token. Relative links are resolved
// against the provided workspace root before signing.
func SignFileURLsWithWorkspace(content, workspace, secret string) string {
	if content == "" {
		return content
	}
	// Heal legacy: deduplicate /v1/files/v1/files/ → /v1/files/ and /v1/media/v1/media/ → /v1/media/
	content = strings.ReplaceAll(content, "/v1/files/v1/files/", "/v1/files/")
	content = strings.ReplaceAll(content, "/v1/files/v1/media/", "/v1/media/")
	content = strings.ReplaceAll(content, "/v1/media/v1/media/", "/v1/media/")
	// Heal legacy: convert bare absolute paths in markdown links to /v1/files/ URLs.
	// Agent text may embed ![img](/app/workspace/...) — these need the /v1/files/ prefix to be served.
	content = barePathInLinkRe.ReplaceAllString(content, "](/v1/files$1)")
	// Heal legacy: clean ?ft=... from markdown link display text [name?ft=xxx](...) → [name](...)
	content = linkTextFtRe.ReplaceAllString(content, "[$1]")
	// Sign URLs
	content = fileURLRe.ReplaceAllStringFunc(content, func(url string) string {
		signed := SignMediaPathWithWorkspace(url, workspace, secret)
		if signed == "" {
			return url
		}
		return signed
	})

	content = relativeFileLinkRe.ReplaceAllStringFunc(content, func(match string) string {
		url := strings.TrimPrefix(match, "](")
		url = strings.TrimSuffix(url, ")")
		if !looksLikeRelativeFileLink(url) {
			return match
		}
		signed := SignMediaPathWithWorkspace(url, workspace, secret)
		if signed == "" {
			return match
		}
		return "](" + signed + ")"
	})

	if workspace != "" {
		content = workspaceSlashLinkRe.ReplaceAllStringFunc(content, func(match string) string {
			url := strings.TrimPrefix(match, "](")
			url = strings.TrimSuffix(url, ")")
			if !looksLikeWorkspaceRelativeLink(url) {
				return match
			}
			signed := SignMediaPathWithWorkspace(url, workspace, secret)
			if signed == "" {
				return match
			}
			return "](" + signed + ")"
		})
	}
	return content
}

// linkTextFtRe matches markdown link text containing ?ft=... e.g. [filename.md?ft=xxx](...)
// Captures the clean name before ?ft= for replacement.
var linkTextFtRe = regexp.MustCompile(`\[([^\]\s?]+)\?ft=[^\]]*\]`)

// barePathInLinkRe matches markdown link URLs that are bare absolute paths (not /v1/ URLs).
// Captures the absolute path so we can prepend /v1/files. Only matches inside ](...)
// to avoid false positives in prose text.
var barePathInLinkRe = regexp.MustCompile(`\]\((/(?:app|home|tmp|opt|data|workspace)[^\s)"'<>]*)\)`)

// staleTokenRe matches ?ft=... or &ft=... query parameter (greedy to end of URL segment).
var staleTokenRe = regexp.MustCompile(`[?&]ft=[^\s)"'<>&]*`)

// relativeFileLinkRe matches markdown links whose URL may be a workspace-relative
// path. Filtering is done in code so we can keep the regex broad and stable.
var relativeFileLinkRe = regexp.MustCompile(`\]\(([^)\s"'<>]+)\)`)

// workspaceSlashLinkRe matches markdown links that start with a leading slash
// but are still workspace-relative logical paths such as /system/foo.md.
var workspaceSlashLinkRe = regexp.MustCompile(`\]\((/(?:system|generated|ws|teams|tenants|\.uploads|_system)/[^)\s"'<>]+)\)`)

// stripFileToken removes any ft= query parameter from a URL, cleaning up
// legacy session data that may have persisted signed tokens.
func stripFileToken(url string) string {
	cleaned := staleTokenRe.ReplaceAllString(url, "")
	// If we stripped ?ft=... (the only param), a trailing "?" might remain — remove it.
	cleaned = strings.TrimRight(cleaned, "?&")
	return cleaned
}

// resolveFilePath normalizes a raw file reference into an absolute filesystem path.
// Relative paths are resolved against workspace when provided.
func resolveFilePath(rawPath, workspace string) (string, bool) {
	path := stripFileToken(rawPath)
	path = strings.TrimSpace(path)
	path = strings.Trim(path, "\"'")
	if path == "" {
		return "", false
	}

	// Strip any file-serving prefixes from legacy data.
	for strings.Contains(path, "/v1/files/") {
		path = strings.Replace(path, "/v1/files/", "/", 1)
	}
	for strings.Contains(path, "/v1/media/") {
		path = strings.Replace(path, "/v1/media/", "/", 1)
	}

	// Query / fragment suffixes are not part of filesystem paths.
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}

	// Defense-in-depth: reject traversal markers up front.
	if strings.Contains(path, "..") {
		return "", false
	}

	cleaned := filepath.Clean(path)
	if cleaned == "." || cleaned == string(filepath.Separator) {
		return "", false
	}

	if workspace != "" && looksLikeWorkspaceRelativePath(cleaned) {
		joined := filepath.Clean(filepath.Join(workspace, strings.TrimPrefix(cleaned, string(filepath.Separator))))
		if !isWithinRoot(joined, workspace) {
			return "", false
		}
		return joined, true
	}

	if filepath.IsAbs(cleaned) || isWindowsDrivePath(cleaned) {
		return cleaned, true
	}
	if workspace == "" {
		return "", false
	}
	joined := filepath.Clean(filepath.Join(workspace, cleaned))
	if !isWithinRoot(joined, workspace) {
		return "", false
	}
	return joined, true
}

// canonicalFileURLPath converts an absolute filesystem path into the canonical
// /v1/files/... URL path used by the file server.
func canonicalFileURLPath(absPath string) string {
	clean := filepath.Clean(absPath)
	if clean == "." {
		return "/v1/files/"
	}
	// Preserve Windows drive-letter prefixes. The file server accepts them verbatim.
	if isWindowsDrivePath(clean) {
		return "/v1/files/" + filepath.ToSlash(clean)
	}
	return "/v1/files/" + strings.TrimPrefix(filepath.ToSlash(clean), "/")
}

func isWithinRoot(path, root string) bool {
	if path == "" || root == "" {
		return false
	}
	sep := string(filepath.Separator)
	rootClean := filepath.Clean(root)
	pathClean := filepath.Clean(path)
	return pathClean == rootClean || strings.HasPrefix(pathClean, rootClean+sep)
}

func isWindowsDrivePath(path string) bool {
	return len(path) >= 2 && path[1] == ':'
}

func looksLikeRelativeFileLink(href string) bool {
	if href == "" {
		return false
	}
	if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") ||
		strings.HasPrefix(href, "mailto:") || strings.HasPrefix(href, "data:") ||
		strings.HasPrefix(href, "/") {
		return false
	}
	return strings.Contains(href, "/") || filepath.Ext(href) != ""
}

func looksLikeWorkspaceRelativePath(path string) bool {
	if path == "" {
		return false
	}
	path = strings.TrimPrefix(path, string(filepath.Separator))
	for _, prefix := range workspaceRelativePrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func looksLikeWorkspaceRelativeLink(href string) bool {
	if !strings.HasPrefix(href, "/") {
		return false
	}
	return looksLikeWorkspaceRelativePath(href)
}
