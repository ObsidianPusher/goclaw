package webdavmount

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

const mountRoot = "/mnt"

// Config describes a mounted WebDAV server stored inside MCP server settings.
type Config struct {
	IP        string `json:"ip"`
	Port      int    `json:"port"`
	DAVSuffix string `json:"dav_suffix"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	MountName string `json:"mount_name"`
}

// Settings wraps shared MCP settings plus the WebDAV mount config.
type Settings struct {
	RequireUserCredentials bool    `json:"require_user_credentials,omitempty"`
	WebDAV                 *Config `json:"webdav,omitempty"`
}

// MountInfo is the prompt/runtime representation of an active mount.
type MountInfo struct {
	ServerID    uuid.UUID
	ServerName  string
	DisplayName string
	MountName   string
	Path        string
	BaseURL     string
	Username    string
	Password    string
	IP          string
	Port        int
	DAVSuffix   string
}

// Entry represents a WebDAV directory listing item.
type Entry struct {
	Name  string
	IsDir bool
	Size  int64
}

// ValidateSettings validates a server settings blob for WebDAV mode.
func ValidateSettings(raw json.RawMessage) error {
	cfg, err := ParseSettings(raw)
	if err != nil {
		return err
	}
	if cfg.WebDAV == nil {
		return fmt.Errorf("webdav settings are required")
	}
	return cfg.WebDAV.Validate()
}

// ParseSettings decodes the server settings blob.
func ParseSettings(raw json.RawMessage) (*Settings, error) {
	if len(raw) == 0 {
		return &Settings{}, nil
	}
	var cfg Settings
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("decode settings: %w", err)
	}
	return &cfg, nil
}

// Validate checks that the config is usable for a WebDAV mount.
func (c *Config) Validate() error {
	if c == nil {
		return fmt.Errorf("webdav config is required")
	}
	if net.ParseIP(strings.TrimSpace(c.IP)) == nil {
		return fmt.Errorf("invalid webdav ip")
	}
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid webdav port")
	}
	if strings.TrimSpace(c.DAVSuffix) == "" {
		return fmt.Errorf("dav_suffix is required")
	}
	if !strings.HasPrefix(c.DAVSuffix, "/") {
		return fmt.Errorf("dav_suffix must start with /")
	}
	if strings.TrimSpace(c.Username) == "" {
		return fmt.Errorf("username is required")
	}
	if strings.TrimSpace(c.Password) == "" {
		return fmt.Errorf("password is required")
	}
	return nil
}

// IsEnabledTransport reports whether the transport string represents a mounted WebDAV source.
func IsEnabledTransport(transport string) bool {
	return strings.EqualFold(strings.TrimSpace(transport), "webdav")
}

// BaseURL returns the HTTP base URL for the mount.
func (c *Config) BaseURL() (string, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}
	suffix := strings.TrimSpace(c.DAVSuffix)
	if !strings.HasPrefix(suffix, "/") {
		suffix = "/" + suffix
	}
	return (&url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(strings.TrimSpace(c.IP), strconv.Itoa(c.Port)),
		Path:   path.Clean(suffix),
	}).String(), nil
}

// MountPath returns the local virtual path that represents the mount.
func MountPath(name string) string {
	return filepath.Join(mountRoot, name)
}

// RelPath converts an absolute mount path to the remote relative path.
// The second return value is false when path does not belong to the mount.
func RelPath(absPath, mountName string) (string, bool) {
	root := MountPath(mountName)
	clean := filepath.Clean(absPath)
	cleanRoot := filepath.Clean(root)
	if clean != cleanRoot && !strings.HasPrefix(clean, cleanRoot+string(filepath.Separator)) {
		return "", false
	}
	rel := strings.TrimPrefix(clean, cleanRoot)
	rel = strings.TrimPrefix(rel, string(filepath.Separator))
	return filepath.ToSlash(rel), true
}

// BuildMountInfos extracts enabled WebDAV mounts from MCP server records.
func BuildMountInfos(servers []store.MCPServerData) ([]MountInfo, error) {
	out := make([]MountInfo, 0, len(servers))
	seen := make(map[string]struct{})
	for _, srv := range servers {
		if !srv.Enabled || !strings.EqualFold(srv.Transport, "webdav") {
			continue
		}
		settings, err := ParseSettings(srv.Settings)
		if err != nil {
			continue
		}
		if settings.WebDAV == nil {
			continue
		}
		if err := settings.WebDAV.Validate(); err != nil {
			continue
		}
		if !isSlug(strings.TrimSpace(settings.WebDAV.MountName)) {
			continue
		}
		if _, dup := seen[settings.WebDAV.MountName]; dup {
			continue
		}
		baseURL, err := settings.WebDAV.BaseURL()
		if err != nil {
			continue
		}
		seen[settings.WebDAV.MountName] = struct{}{}
		out = append(out, MountInfo{
			ServerID:    srv.ID,
			ServerName:  srv.Name,
			DisplayName: srv.DisplayName,
			MountName:   settings.WebDAV.MountName,
			Path:        MountPath(settings.WebDAV.MountName),
			BaseURL:     baseURL,
			Username:    settings.WebDAV.Username,
			Password:    settings.WebDAV.Password,
			IP:          settings.WebDAV.IP,
			Port:        settings.WebDAV.Port,
			DAVSuffix:   settings.WebDAV.DAVSuffix,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MountName == out[j].MountName {
			return out[i].ServerName < out[j].ServerName
		}
		return out[i].MountName < out[j].MountName
	})
	return out, nil
}

// MountSummary formats mount infos for prompt injection.
func MountSummary(mounts []MountInfo) string {
	if len(mounts) == 0 {
		return ""
	}
	var b strings.Builder
	for _, m := range mounts {
		label := m.ServerName
		if m.DisplayName != "" {
			label = fmt.Sprintf("%s (%s)", m.DisplayName, m.ServerName)
		}
		fmt.Fprintf(&b, "- %s -> %s [WebDAV: %s]\n", m.Path, label, m.BaseURL)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// ListMountInfos queries the store and returns active WebDAV mounts.
func ListMountInfos(ctx context.Context, s store.MCPServerStore) ([]MountInfo, error) {
	if s == nil {
		return nil, nil
	}
	servers, err := s.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	return BuildMountInfos(servers)
}

// Client performs basic WebDAV operations against a mounted server.
type Client struct {
	cfg      Config
	baseURL  *url.URL
	identity string
	client   *http.Client
}

// NewClient creates a WebDAV client for the provided config.
func NewClient(cfg Config) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	baseURL, err := cfg.BaseURL()
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	return &Client{
		cfg:     cfg,
		baseURL: parsed,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
	}, nil
}

// ReadFile fetches a file over GET.
func (c *Client) ReadFile(ctx context.Context, relPath string) ([]byte, error) {
	u := c.resourceURL(relPath, false)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, os.ErrNotExist
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("webdav GET %s: %s: %s", relPath, resp.Status, strings.TrimSpace(string(body)))
	}
	return io.ReadAll(resp.Body)
}

// CopyToTemp downloads a file to a temporary local path.
func (c *Client) CopyToTemp(ctx context.Context, relPath string) (string, error) {
	data, err := c.ReadFile(ctx, relPath)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp("", "goclaw-webdav-*-"+filepath.Base(relPath))
	if err != nil {
		return "", err
	}
	defer tmp.Close()
	if _, err := tmp.Write(data); err != nil {
		return "", err
	}
	return tmp.Name(), nil
}

// ListFiles performs a PROPFIND Depth:1 and returns the direct children.
func (c *Client) ListFiles(ctx context.Context, relPath string) ([]Entry, error) {
	u := c.resourceURL(relPath, true)
	body := strings.NewReader(`<?xml version="1.0" encoding="utf-8" ?>
<propfind xmlns="DAV:">
  <prop>
    <displayname/>
    <resourcetype/>
    <getcontentlength/>
  </prop>
</propfind>`)
	req, err := http.NewRequestWithContext(ctx, "PROPFIND", u, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml")
	req.SetBasicAuth(c.cfg.Username, c.cfg.Password)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, os.ErrNotExist
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		payload, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("webdav PROPFIND %s: %s: %s", relPath, resp.Status, strings.TrimSpace(string(payload)))
	}

	var ms struct {
		Responses []struct {
			Href     string `xml:"href"`
			Propstat []struct {
				Prop struct {
					DisplayName string `xml:"displayname"`
					Resource    struct {
						Collection *struct{} `xml:"collection"`
					} `xml:"resourcetype"`
					ContentLength string `xml:"getcontentlength"`
				} `xml:"prop"`
			} `xml:"propstat"`
		} `xml:"response"`
	}
	dec := xml.NewDecoder(resp.Body)
	if err := dec.Decode(&ms); err != nil {
		return nil, err
	}

	basePath := strings.TrimSuffix(c.baseURL.Path, "/")
	currentHref := c.resourcePath(relPath, true)
	items := make([]Entry, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		href := strings.TrimSpace(r.Href)
		if href == "" {
			continue
		}
		if strings.TrimSuffix(href, "/") == strings.TrimSuffix(currentHref, "/") {
			continue
		}
		name := lastPathSegment(href)
		if name == "" || name == strings.TrimSuffix(basePath, "/") {
			continue
		}
		entry := Entry{Name: name}
		if len(r.Propstat) > 0 && r.Propstat[0].Prop.Resource.Collection != nil {
			entry.IsDir = true
		}
		if len(r.Propstat) > 0 {
			if size, err := strconv.ParseInt(strings.TrimSpace(r.Propstat[0].Prop.ContentLength), 10, 64); err == nil {
				entry.Size = size
			}
			if dn := strings.TrimSpace(r.Propstat[0].Prop.DisplayName); dn != "" {
				entry.Name = dn
			}
		}
		items = append(items, entry)
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		return items[i].Name < items[j].Name
	})
	return items, nil
}

// WriteFile stores a file via PUT. Append mode reads existing content first.
func (c *Client) WriteFile(ctx context.Context, relPath string, content []byte, appendMode bool) error {
	if appendMode {
		existing, err := c.ReadFile(ctx, relPath)
		if err == nil {
			content = append(existing, content...)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if err := c.ensureParentDirs(ctx, relPath); err != nil {
		return err
	}
	u := c.resourceURL(relPath, false)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, u, bytes.NewReader(content))
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("webdav PUT %s: %s: %s", relPath, resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

// DeleteFile removes a file or directory via WebDAV DELETE.
func (c *Client) DeleteFile(ctx context.Context, relPath string) error {
	u := c.resourceURL(relPath, false)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return os.ErrNotExist
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("webdav DELETE %s: %s: %s", relPath, resp.Status, strings.TrimSpace(string(body)))
	}
	return nil
}

// EnsureDir creates a directory tree with MKCOL if needed.
func (c *Client) EnsureDir(ctx context.Context, relPath string) error {
	if relPath == "" {
		return nil
	}
	return c.ensureParentDirs(ctx, path.Join(relPath, "placeholder"))
}

func (c *Client) ensureParentDirs(ctx context.Context, relPath string) error {
	dir := path.Dir(path.Clean("/" + filepath.ToSlash(relPath)))
	if dir == "." || dir == "/" {
		return nil
	}
	dir = strings.TrimPrefix(dir, "/")
	parts := strings.Split(dir, "/")
	cur := ""
	for _, part := range parts {
		if part == "" {
			continue
		}
		if cur == "" {
			cur = part
		} else {
			cur += "/" + part
		}
		if err := c.mkcol(ctx, cur); err != nil {
			return err
		}
	}
	return nil
}

func (c *Client) mkcol(ctx context.Context, relDir string) error {
	u := c.resourceURL(relDir, true)
	req, err := http.NewRequestWithContext(ctx, "MKCOL", u, nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.cfg.Username, c.cfg.Password)
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusCreated, http.StatusNoContent, http.StatusMethodNotAllowed, http.StatusConflict:
		return nil
	default:
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("webdav MKCOL %s: %s: %s", relDir, resp.Status, strings.TrimSpace(string(body)))
	}
}

func (c *Client) resourceURL(relPath string, ensureDir bool) string {
	return c.resourceURLParsed(relPath, ensureDir).String()
}

func (c *Client) resourceURLParsed(relPath string, ensureDir bool) *url.URL {
	cp := *c.baseURL
	rel := cleanRelPath(relPath)
	if rel != "" {
		joined := path.Join(strings.TrimSuffix(cp.Path, "/"), rel)
		if ensureDir {
			joined += "/"
		}
		cp.Path = joined
	} else if ensureDir && !strings.HasSuffix(cp.Path, "/") {
		cp.Path += "/"
	}
	return &cp
}

func (c *Client) resourcePath(relPath string, ensureDir bool) string {
	return c.resourceURLParsed(relPath, ensureDir).Path
}

func cleanRelPath(relPath string) string {
	cleaned := path.Clean("/" + strings.TrimSpace(strings.ReplaceAll(relPath, "\\", "/")))
	if cleaned == "/" {
		return ""
	}
	return strings.TrimPrefix(cleaned, "/")
}

func lastPathSegment(href string) string {
	trimmed := strings.Trim(href, "/")
	if trimmed == "" {
		return ""
	}
	parts := strings.Split(trimmed, "/")
	return parts[len(parts)-1]
}

func isSlug(v string) bool {
	if v == "" {
		return false
	}
	for i, r := range v {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-':
			if i == 0 || i == len(v)-1 {
				return false
			}
		default:
			return false
		}
	}
	return true
}
