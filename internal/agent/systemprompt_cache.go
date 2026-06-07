package agent

import (
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/nextlevelbuilder/goclaw/internal/bootstrap"
	"github.com/nextlevelbuilder/goclaw/internal/providers"
	"github.com/nextlevelbuilder/goclaw/internal/store"
)

var systemPromptStableCache sync.Map

func cachedStablePromptPrefix(b systemPromptBuilder) []string {
	key := buildSystemPromptStableCacheKey(b)
	if cached, ok := systemPromptStableCache.Load(key); ok {
		return append([]string(nil), cached.([]string)...)
	}
	lines := b.buildCoreSections()
	lines = append(lines, b.buildToolingSections()...)
	lines = append(lines, b.buildSafetyAndSkillsSections()...)
	lines = append(lines, b.buildWorkspaceAndOrchestrationSections()...)
	lines = append(lines, b.buildMemoryAndStableContextSections()...)
	systemPromptStableCache.Store(key, append([]string(nil), lines...))
	return lines
}

func buildSystemPromptStableCacheKey(b systemPromptBuilder) uint64 {
	h := fnv.New64a()
	appendString := func(s string) {
		_, _ = h.Write([]byte(s))
		_, _ = h.Write([]byte{0})
	}
	appendBool := func(v bool) {
		if v {
			appendString("1")
			return
		}
		appendString("0")
	}
	appendStrings := func(values []string) {
		appendString(strconv.Itoa(len(values)))
		sorted := append([]string(nil), values...)
		sort.Strings(sorted)
		for _, value := range sorted {
			appendString(value)
		}
	}
	appendContextFiles := func(values []bootstrap.ContextFile) {
		appendString(strconv.Itoa(len(values)))
		for _, file := range values {
			appendString(file.Path)
			appendString(file.Content)
		}
	}
	appendTeamMembers := func(values []store.TeamMemberData) {
		appendString(strconv.Itoa(len(values)))
		for _, member := range values {
			appendString(member.TeamID.String())
			appendString(member.AgentID.String())
			appendString(member.Role)
			appendString(member.AgentKey)
			appendString(member.DisplayName)
			appendString(member.Frontmatter)
			appendString(member.Emoji)
			appendString(member.JoinedAt.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"))
		}
	}
	appendDelegateTargets := func(values []DelegateTargetEntry) {
		appendString(strconv.Itoa(len(values)))
		for _, target := range values {
			appendString(target.AgentKey)
			appendString(target.DisplayName)
			appendString(target.Description)
		}
	}
	appendStringMap := func(values map[string]string) {
		keys := make([]string, 0, len(values))
		for key := range values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		appendString(strconv.Itoa(len(keys)))
		for _, key := range keys {
			appendString(key)
			appendString(values[key])
		}
	}
	appendBoolMap := func(values map[string]bool) {
		keys := make([]string, 0, len(values))
		for key := range values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		appendString(strconv.Itoa(len(keys)))
		for _, key := range keys {
			appendString(key)
			appendBool(values[key])
		}
	}
	appendProviderContribution := func(pc *providers.PromptContribution) {
		if pc == nil {
			appendString("nil")
			return
		}
		appendString(pc.StablePrefix)
		appendString(pc.DynamicSuffix)
		appendStringMap(pc.SectionOverrides)
	}

	appendString(string(b.cfg.Mode))
	appendString(b.cfg.AgentID)
	appendString(b.cfg.AgentUUID)
	appendString(b.cfg.DisplayName)
	appendString(b.cfg.Model)
	appendString(b.cfg.Locale)
	appendString(b.cfg.Workspace)
	appendString(b.cfg.Channel)
	appendString(b.cfg.ChannelType)
	appendString(b.cfg.ChatID)
	appendString(b.cfg.ChatTitle)
	appendString(b.cfg.PeerKind)
	appendStrings(b.cfg.OwnerIDs)
	appendStrings(b.cfg.ToolNames)
	appendString(b.cfg.SkillsSummary)
	appendBool(b.cfg.HasMemory)
	appendBool(b.cfg.IsTeamContext)
	appendString(b.cfg.TeamWorkspace)
	appendTeamMembers(b.cfg.TeamMembers)
	appendString(b.cfg.TeamGuidance)
	appendString(b.cfg.AgentType)
	appendBool(b.cfg.HasSkillSearch)
	appendBool(b.cfg.HasSkillPublish)
	appendBool(b.cfg.HasSkillManage)
	appendString(b.cfg.PinnedSkillsSummary)
	appendBool(b.cfg.HasMCPToolSearch)
	appendBool(b.cfg.HasKnowledgeGraph)
	appendBool(b.cfg.HasMemoryExpand)
	appendStringMap(b.cfg.MCPToolDescs)
	appendString(b.cfg.ProviderType)
	appendBool(b.cfg.SelfEvolve)
	appendString(b.cfg.TTSAutoMode)
	appendBoolMap(b.cfg.ShellDenyGroups)
	appendString(b.cfg.CredentialCLIContext)
	appendBool(b.cfg.IsBootstrap)
	appendDelegateTargets(b.cfg.DelegateTargets)
	appendString(string(b.cfg.OrchMode))
	appendProviderContribution(b.cfg.ProviderContribution)
	appendContextFiles(b.cfg.ContextFiles)
	appendContextFiles(b.personaFiles)
	appendContextFiles(b.stableFiles)
	return h.Sum64()
}

func joinPromptSections(stable, dynamic []string) string {
	switch {
	case len(stable) == 0:
		return strings.Join(dynamic, "\n")
	case len(dynamic) == 0:
		return strings.Join(stable, "\n")
	default:
		return strings.Join(append(append([]string(nil), stable...), dynamic...), "\n")
	}
}
