package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/nextlevelbuilder/goclaw/internal/store"
)

// SearchItem is a unified memory search hit used by both memory_search and
// auto-inject.
type SearchItem struct {
	Kind       string
	Path       string
	StartLine  int
	EndLine    int
	Score      float64
	Snippet    string
	Source     string
	Scope      string
	EpisodicID string
	SessionKey string
}

// UnifiedSearch merges document memory and episodic memory using the same
// search chain as the memory_search tool.
func UnifiedSearch(
	ctx context.Context,
	memStore store.MemoryStore,
	episodicStore store.EpisodicStore,
	query, agentID, userID, leaderID string,
	opts store.MemorySearchOptions,
) ([]SearchItem, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}

	maxResults := opts.MaxResults
	if maxResults <= 0 {
		maxResults = 5
	}

	route := resolveUnifiedMemoryRoute(query, opts.Route)
	items := make([]SearchItem, 0, maxResults*2)
	if memStore != nil && route.allowsDocuments() {
		docResults, err := memStore.Search(ctx, query, agentID, userID, opts)
		if err != nil {
			return nil, fmt.Errorf("document memory search: %w", err)
		}
		for _, r := range docResults {
			if isDreamingPath(r.Path) {
				continue
			}
			items = append(items, SearchItem{
				Kind:      "document",
				Path:      r.Path,
				StartLine: r.StartLine,
				EndLine:   r.EndLine,
				Score:     r.Score,
				Snippet:   r.Snippet,
				Source:    r.Source,
				Scope:     r.Scope,
			})
		}
		if leaderID != "" && leaderID != agentID {
			leaderResults, err := memStore.Search(ctx, query, leaderID, userID, opts)
			if err == nil {
				for _, r := range leaderResults {
					if isDreamingPath(r.Path) {
						continue
					}
					items = append(items, SearchItem{
						Kind:      "document",
						Path:      r.Path,
						StartLine: r.StartLine,
						EndLine:   r.EndLine,
						Score:     r.Score,
						Snippet:   r.Snippet,
						Source:    r.Source,
						Scope:     r.Scope,
					})
				}
			}
		}
	}

	if episodicStore != nil && route.allowsEpisodic() {
		epResults, err := episodicStore.Search(ctx, query, agentID, userID, store.EpisodicSearchOptions{
			MaxResults: maxResults,
			MinScore:   opts.MinScore,
		})
		if err != nil {
			return nil, fmt.Errorf("episodic memory search: %w", err)
		}
		for _, r := range epResults {
			items = append(items, SearchItem{
				Kind:       "episodic",
				Score:      r.Score,
				Snippet:    r.L0Abstract,
				Source:     "episodic",
				EpisodicID: r.EpisodicID,
				SessionKey: r.SessionKey,
			})
		}
	}

	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Score == items[j].Score {
			if items[i].Kind == items[j].Kind {
				if items[i].Path == items[j].Path {
					return items[i].StartLine < items[j].StartLine
				}
				return items[i].Path < items[j].Path
			}
			return items[i].Kind < items[j].Kind
		}
		return items[i].Score > items[j].Score
	})

	if len(items) > maxResults {
		items = items[:maxResults]
	}
	return items, nil
}

func isDreamingPath(path string) bool {
	if path == "" {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(path))
	return strings.Contains(lower, "/_system/dreaming/") || strings.HasPrefix(lower, "_system/dreaming/")
}

type unifiedMemoryRoute string

const (
	unifiedRouteGeneral  unifiedMemoryRoute = "general"
	unifiedRouteRecent   unifiedMemoryRoute = "recent"
	unifiedRouteDoc      unifiedMemoryRoute = "documents"
	unifiedRouteEpisodic unifiedMemoryRoute = "episodic"
)

func resolveUnifiedMemoryRoute(query, explicit string) unifiedMemoryRoute {
	switch strings.ToLower(strings.TrimSpace(explicit)) {
	case "documents", "document", "docs":
		return unifiedRouteDoc
	case "episodic", "episodes", "recent-only":
		return unifiedRouteEpisodic
	case "recent":
		return unifiedRouteRecent
	case "", "auto":
	default:
	}
	return classifyUnifiedMemoryRoute(query)
}

func classifyUnifiedMemoryRoute(query string) unifiedMemoryRoute {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return unifiedRouteGeneral
	}
	for _, token := range []string{"最近", "刚刚", "今天", "昨天", "上次", "latest", "recent"} {
		if strings.Contains(q, token) {
			return unifiedRouteRecent
		}
	}
	for _, token := range []string{".md", ".json", ".yaml", "/", "配置", "文件", "path", "config", "error", "报错"} {
		if strings.Contains(q, token) {
			return unifiedRouteDoc
		}
	}
	return unifiedRouteGeneral
}

func (r unifiedMemoryRoute) allowsDocuments() bool {
	return r != unifiedRouteEpisodic
}

func (r unifiedMemoryRoute) allowsEpisodic() bool {
	return r != unifiedRouteDoc
}
