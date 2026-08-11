package knowledgegraph

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/nextlevelbuilder/goclaw/internal/providerresolve"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/retrypolicy"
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

type UnifiedKGIngest struct {
	kgStore       store.KnowledgeGraphStore
	builtinTools  toolSettingsReader
	systemConfigs store.SystemConfigStore
	providerReg   *providers.Registry
}

type UnifiedKGIngestRequest struct {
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

type AutoIngest = UnifiedKGIngest
type AutoIngestRequest = UnifiedKGIngestRequest

func NewUnifiedKGIngest(kgStore store.KnowledgeGraphStore, builtinTools toolSettingsReader, systemConfigs store.SystemConfigStore, providerReg *providers.Registry) *UnifiedKGIngest {
	if kgStore == nil || builtinTools == nil || providerReg == nil {
		return nil
	}
	return &UnifiedKGIngest{
		kgStore:       kgStore,
		builtinTools:  builtinTools,
		systemConfigs: systemConfigs,
		providerReg:   providerReg,
	}
}

func NewAutoIngest(kgStore store.KnowledgeGraphStore, builtinTools toolSettingsReader, systemConfigs store.SystemConfigStore, providerReg *providers.Registry) *UnifiedKGIngest {
	return NewUnifiedKGIngest(kgStore, builtinTools, systemConfigs, providerReg)
}

func (a *UnifiedKGIngest) Enabled() bool { return a != nil }

func (a *UnifiedKGIngest) Run(ctx context.Context, req UnifiedKGIngestRequest) (int, int, int, int, error) {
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
	if !settings.ExtractOnMemoryWrite || settings.ExtractionProvider == "" {
		return 0, 0, 0, 0, nil
	}

	provider, err := a.providerReg.Get(ctx, settings.ExtractionProvider)
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("kg unified ingest: provider %q: %w", settings.ExtractionProvider, err)
	}
	model := settings.ExtractionModel
	if model == "" {
		model = provider.DefaultModel()
	}
	if model == "" {
		return 0, 0, 0, 0, nil
	}
	return a.RunWithExtractor(ctx, req, provider, model, settings.MinConfidence)
}

func (a *UnifiedKGIngest) RunWithExtractor(ctx context.Context, req UnifiedKGIngestRequest, provider providers.Provider, model string, minConfidence float64) (int, int, int, int, error) {
	if a == nil {
		return 0, 0, 0, 0, nil
	}
	if req.AgentID == "" || strings.TrimSpace(req.Text) == "" || provider == nil || model == "" {
		return 0, 0, 0, 0, nil
	}
	ctx = retrypolicy.WithBackgroundRetry(ctx, a.systemConfigs, "")

	extractor := NewExtractor(provider, model, minConfidence)
	result, err := extractor.Extract(ctx, req.Text)
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("kg unified ingest: extract: %w", err)
	}
	if len(result.Entities) == 0 && len(result.Relations) == 0 {
		return 0, 0, 0, 0, nil
	}

	now := time.Now().UTC()
	a.enrichExtraction(result, req, model, now)
	entityIDs, merged, err := a.resolveAndWrite(ctx, req.AgentID, req.UserID, result.Entities, result.Relations)
	if err != nil {
		return len(result.Entities), len(result.Relations), merged, 0, err
	}
	return len(entityIDs), len(result.Relations), merged, 0, nil
}

func (a *UnifiedKGIngest) RunAsync(ctx context.Context, req UnifiedKGIngestRequest) {
	if a == nil {
		return
	}
	go func() {
		entities, relations, merged, flagged, err := a.Run(context.WithoutCancel(ctx), req)
		if err != nil {
			slog.Warn("kg unified ingest failed",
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
		slog.Info("kg unified ingest completed",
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

func (a *UnifiedKGIngest) loadSettings(ctx context.Context) (*extractionSettings, error) {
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
	if a.systemConfigs != nil {
		configs, err := a.systemConfigs.List(ctx)
		if err != nil {
			return nil, fmt.Errorf("load system configs: %w", err)
		}
		if provider, model := providerresolve.ResolveSharedProviderModel(configs, "", ""); provider != "" {
			settings.ExtractionProvider = provider
			settings.ExtractionModel = model
		}
	}
	return &settings, nil
}

func (a *UnifiedKGIngest) enrichExtraction(result *ExtractionResult, req UnifiedKGIngestRequest, model string, now time.Time) {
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

func (a *UnifiedKGIngest) resolveAndWrite(ctx context.Context, agentID, userID string, entities []store.Entity, relations []store.Relation) ([]string, int, error) {
	if a.kgStore == nil {
		return nil, 0, fmt.Errorf("kg unified ingest: store unavailable")
	}

	resolved := make(map[string]*store.Entity, len(entities))
	alias := make(map[string]string, len(entities))
	merged := 0
	for i := range entities {
		ent := entities[i]
		resolvedExtID, wasMerged, err := a.resolveEntityExternalID(ctx, agentID, userID, ent)
		if err != nil {
			return nil, merged, err
		}
		if wasMerged {
			merged++
		}
		alias[normalizeToken(ent.ExternalID)] = resolvedExtID
		ent.ExternalID = resolvedExtID
		if existing := resolved[resolvedExtID]; existing != nil {
			mergedEntity := mergeEntityForWrite(*existing, ent)
			resolved[resolvedExtID] = &mergedEntity
			continue
		}
		copyEnt := ent
		resolved[resolvedExtID] = &copyEnt
	}

	if len(resolved) == 0 {
		return nil, merged, nil
	}

	writtenIDs := make(map[string]string, len(resolved))
	for _, ent := range resolved {
		if err := a.kgStore.UpsertEntity(ctx, ent); err != nil {
			return nil, merged, fmt.Errorf("kg unified ingest: upsert entity %q: %w", ent.ExternalID, err)
		}
		writtenIDs[normalizeToken(ent.ExternalID)] = ent.ID
	}

	for i := range relations {
		rel := relations[i]
		srcID := resolveResolvedEntityID(alias, writtenIDs, rel.SourceEntityID)
		tgtID := resolveResolvedEntityID(alias, writtenIDs, rel.TargetEntityID)
		if srcID == "" || tgtID == "" {
			continue
		}
		rel.SourceEntityID = srcID
		rel.TargetEntityID = tgtID
		if err := a.kgStore.UpsertRelation(ctx, &rel); err != nil {
			return nil, merged, fmt.Errorf("kg unified ingest: upsert relation %s->%s: %w", rel.SourceEntityID, rel.TargetEntityID, err)
		}
	}

	entityIDs := make([]string, 0, len(writtenIDs))
	for _, id := range writtenIDs {
		entityIDs = append(entityIDs, id)
	}
	return entityIDs, merged, nil
}

func (a *UnifiedKGIngest) resolveEntityExternalID(ctx context.Context, agentID, userID string, entity store.Entity) (string, bool, error) {
	candidate := bestKGEntityMatch(ctx, a.kgStore, agentID, userID, entity)
	if candidate == nil {
		return entity.ExternalID, false, nil
	}
	if normalizeToken(candidate.ExternalID) == normalizeToken(entity.ExternalID) {
		return candidate.ExternalID, false, nil
	}
	return candidate.ExternalID, true, nil
}

func bestKGEntityMatch(ctx context.Context, kgStore store.KnowledgeGraphStore, agentID, userID string, entity store.Entity) *store.Entity {
	if kgStore == nil {
		return nil
	}
	query := strings.TrimSpace(entity.Name)
	if query == "" {
		query = strings.TrimSpace(entity.ExternalID)
	}
	if query == "" {
		return nil
	}
	candidates, err := kgStore.SearchEntities(ctx, agentID, userID, query, 12)
	if err != nil || len(candidates) == 0 {
		return nil
	}
	bestScore := 0.0
	var best *store.Entity
	targetText := strings.TrimSpace(entity.Name + " " + entity.Description)
	for i := range candidates {
		cand := candidates[i]
		candText := strings.TrimSpace(cand.Name + " " + cand.Description)
		if candText == "" {
			continue
		}
		score := JaroWinkler(targetText, candText)
		if entity.EntityType != "" && cand.EntityType == entity.EntityType {
			score += 0.04
		}
		if strings.EqualFold(entity.Name, cand.Name) {
			score += 0.05
		}
		if score > bestScore {
			bestScore = score
			c := cand
			best = &c
		}
	}
	if best == nil || bestScore < 0.96 {
		return nil
	}
	return best
}

func mergeEntityForWrite(base, incoming store.Entity) store.Entity {
	if base.ExternalID == "" {
		base.ExternalID = incoming.ExternalID
	}
	if incoming.Name != "" && (base.Name == "" || len(incoming.Name) > len(base.Name)) {
		base.Name = incoming.Name
	}
	if incoming.EntityType != "" && base.EntityType == "" {
		base.EntityType = incoming.EntityType
	}
	if incoming.Description != "" && len(incoming.Description) > len(base.Description) {
		base.Description = incoming.Description
	}
	if incoming.Confidence > base.Confidence {
		base.Confidence = incoming.Confidence
	}
	if len(incoming.Properties) > 0 {
		base.Properties = mergeStringMaps(base.Properties, incoming.Properties)
	}
	if incoming.SourceID != "" {
		base.SourceID = incoming.SourceID
	}
	return base
}

func resolveResolvedEntityID(alias map[string]string, writtenIDs map[string]string, externalID string) string {
	key := normalizeToken(externalID)
	if key == "" {
		return ""
	}
	if resolved := alias[key]; resolved != "" {
		key = normalizeToken(resolved)
	}
	if id := writtenIDs[key]; id != "" {
		return id
	}
	return ""
}

func provenanceProperties(req UnifiedKGIngestRequest, model string) map[string]string {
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
