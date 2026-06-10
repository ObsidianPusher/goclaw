package knowledgegraph

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

var multiSpacePattern = regexp.MustCompile(`\s+`)

type toolSettingsReader interface {
	GetSettings(ctx context.Context, name string) (json.RawMessage, error)
}

type extractionSettings struct {
	ExtractOnMemoryWrite bool    `json:"extract_on_memory_write"`
	ExtractionProvider   string  `json:"extraction_provider"`
	ExtractionModel      string  `json:"extraction_model"`
	MinConfidence        float64 `json:"min_confidence"`
}

type AutoIngest struct {
	kgStore      store.KnowledgeGraphStore
	builtinTools toolSettingsReader
	providerReg  *providers.Registry
}

type AutoIngestRequest struct {
	AgentID    string
	UserID     string
	SourceType string
	SourceID   string
	Text       string

	CreatedFrom string
	Title       string
	Path        string
	SessionKey  string
}

func NewAutoIngest(kgStore store.KnowledgeGraphStore, builtinTools toolSettingsReader, providerReg *providers.Registry) *AutoIngest {
	if kgStore == nil || builtinTools == nil || providerReg == nil {
		return nil
	}
	return &AutoIngest{
		kgStore:      kgStore,
		builtinTools: builtinTools,
		providerReg:  providerReg,
	}
}

func (a *AutoIngest) Enabled() bool { return a != nil }

func (a *AutoIngest) Run(ctx context.Context, req AutoIngestRequest) (int, int, int, int, error) {
	if a == nil {
		return 0, 0, 0, 0, nil
	}
	if req.AgentID == "" || strings.TrimSpace(req.Text) == "" {
		return 0, 0, 0, 0, nil
	}

	settings, err := a.loadSettings(ctx)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	if !settings.ExtractOnMemoryWrite || settings.ExtractionProvider == "" || settings.ExtractionModel == "" {
		return 0, 0, 0, 0, nil
	}

	provider, err := a.providerReg.Get(ctx, settings.ExtractionProvider)
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("kg auto ingest: provider %q: %w", settings.ExtractionProvider, err)
	}
	extractor := NewExtractor(provider, settings.ExtractionModel, settings.MinConfidence)
	result, err := extractor.Extract(ctx, req.Text)
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("kg auto ingest: extract: %w", err)
	}
	if len(result.Entities) == 0 && len(result.Relations) == 0 {
		return 0, 0, 0, 0, nil
	}

	now := time.Now().UTC()
	a.enrichExtraction(result, req, settings.ExtractionModel, now)
	entityIDs, err := a.kgStore.IngestExtraction(ctx, req.AgentID, req.UserID, result.Entities, result.Relations)
	if err != nil {
		return len(result.Entities), len(result.Relations), 0, 0, fmt.Errorf("kg auto ingest: ingest: %w", err)
	}

	var merged, flagged int
	if len(entityIDs) > 0 {
		merged, flagged, err = a.kgStore.DedupAfterExtraction(ctx, req.AgentID, req.UserID, entityIDs)
		if err != nil {
			return len(result.Entities), len(result.Relations), 0, 0, fmt.Errorf("kg auto ingest: dedup: %w", err)
		}
	}

	return len(result.Entities), len(result.Relations), merged, flagged, nil
}

func (a *AutoIngest) RunAsync(ctx context.Context, req AutoIngestRequest) {
	if a == nil {
		return
	}
	go func() {
		entities, relations, merged, flagged, err := a.Run(context.WithoutCancel(ctx), req)
		if err != nil {
			slog.Warn("kg auto ingest failed",
				"agent_id", req.AgentID,
				"user_id", req.UserID,
				"source_type", req.SourceType,
				"source_id", req.SourceID,
				"error", err,
			)
			return
		}
		if entities == 0 && relations == 0 {
			return
		}
		slog.Info("kg auto ingest completed",
			"agent_id", req.AgentID,
			"user_id", req.UserID,
			"source_type", req.SourceType,
			"source_id", req.SourceID,
			"entities", entities,
			"relations", relations,
			"dedup_merged", merged,
			"dedup_flagged", flagged,
		)
	}()
}

func (a *AutoIngest) loadSettings(ctx context.Context) (*extractionSettings, error) {
	raw, err := a.builtinTools.GetSettings(ctx, "knowledge_graph_search")
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	if len(raw) == 0 {
		return &extractionSettings{}, nil
	}
	var settings extractionSettings
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, fmt.Errorf("decode settings: %w", err)
	}
	return &settings, nil
}

func (a *AutoIngest) enrichExtraction(result *ExtractionResult, req AutoIngestRequest, model string, now time.Time) {
	for i := range result.Entities {
		entity := &result.Entities[i]
		entity.AgentID = req.AgentID
		entity.UserID = req.UserID
		entity.SourceID = req.SourceID
		entity.ValidFrom = &now
		entity.ExternalID = normalizeExternalID(entity.ExternalID, entity.Name)
		entity.Name = canonicalizeEntityName(entity.Name)
		entity.EntityType = canonicalizeEntityType(entity.EntityType)
		entity.Properties = mergeStringMaps(entity.Properties, provenanceProperties(req, model))
	}
	for i := range result.Relations {
		relation := &result.Relations[i]
		relation.AgentID = req.AgentID
		relation.UserID = req.UserID
		relation.ValidFrom = &now
		relation.SourceEntityID = normalizeExternalID(relation.SourceEntityID, relation.SourceEntityID)
		relation.TargetEntityID = normalizeExternalID(relation.TargetEntityID, relation.TargetEntityID)
		relation.RelationType = normalizeToken(relation.RelationType)
		relation.Properties = mergeStringMaps(relation.Properties, provenanceProperties(req, model))
	}
}

func provenanceProperties(req AutoIngestRequest, model string) map[string]string {
	props := map[string]string{
		"created_from":     req.CreatedFrom,
		"source_type":      req.SourceType,
		"source_id":        req.SourceID,
		"extraction_model": model,
	}
	if req.Path != "" {
		props["source_path"] = req.Path
	}
	if req.SessionKey != "" {
		props["session_key"] = req.SessionKey
	}
	if req.Title != "" {
		props["source_title"] = req.Title
	}
	return props
}

func mergeStringMaps(base map[string]string, extras map[string]string) map[string]string {
	if len(extras) == 0 {
		return base
	}
	if base == nil {
		base = make(map[string]string, len(extras))
	}
	for k, v := range extras {
		if strings.TrimSpace(v) == "" {
			continue
		}
		base[k] = v
	}
	return base
}

func normalizeExternalID(raw, fallback string) string {
	token := normalizeToken(raw)
	if token != "" {
		return token
	}
	return normalizeToken(fallback)
}

func canonicalizeEntityName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	return multiSpacePattern.ReplaceAllString(name, " ")
}

func canonicalizeEntityType(entityType string) string {
	entityType = normalizeToken(entityType)
	switch entityType {
	case "people":
		return "person"
	case "companies", "company":
		return "organization"
	case "teams":
		return "team"
	case "projects":
		return "project"
	case "tasks", "todos", "todo":
		return "task"
	case "repos", "repositories", "repository":
		return "repo"
	case "files", "documents", "docs":
		return "document"
	default:
		return entityType
	}
}

func normalizeToken(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	if value == "" {
		return ""
	}
	value = strings.ReplaceAll(value, "/", "_")
	value = strings.ReplaceAll(value, "-", "_")
	value = strings.ReplaceAll(value, " ", "_")
	value = multiSpacePattern.ReplaceAllString(value, "_")
	var b strings.Builder
	b.Grow(len(value))
	lastUnderscore := false
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if r == '_' && !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}
