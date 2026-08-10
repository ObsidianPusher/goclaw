import type { SessionContextSettingsState } from "./system-settings-constants";

export function shareToPercentString(raw: string | undefined): string {
  if (!raw) return "";
  const n = Number(raw);
  if (!Number.isFinite(n)) return "";
  return String(Number((n * 100).toFixed(2)));
}

export function percentToShareString(raw: string): string {
  if (raw.trim() === "") return "";
  const n = Number(raw);
  if (!Number.isFinite(n)) return raw;
  return String(Number((n / 100).toFixed(6)));
}

export function buildSessionContextSystemConfigUpdates(
  init: SessionContextSettingsState,
  current: SessionContextSettingsState,
): Record<string, string> {
  const updates: Record<string, string> = {};

  if (current.compactionMaxHistorySharePct !== init.compactionMaxHistorySharePct) {
    updates["agent.compaction.max_history_share"] = percentToShareString(current.compactionMaxHistorySharePct);
  }
  if (current.compactionReserveTokensFloor !== init.compactionReserveTokensFloor) {
    updates["agent.compaction.reserve_tokens_floor"] = current.compactionReserveTokensFloor;
  }
  if (current.compactionKeepLastMessages !== init.compactionKeepLastMessages) {
    updates["agent.compaction.keep_last_messages"] = current.compactionKeepLastMessages;
  }
  if (current.compactionMemoryFlushEnabled !== init.compactionMemoryFlushEnabled) {
    updates["agent.compaction.memory_flush_enabled"] = String(current.compactionMemoryFlushEnabled);
  }
  if (current.compactionMemoryFlushSoftThresholdTokens !== init.compactionMemoryFlushSoftThresholdTokens) {
    updates["agent.compaction.memory_flush_soft_threshold_tokens"] = current.compactionMemoryFlushSoftThresholdTokens;
  }

  const pruningSettingsChanged =
    current.pruningEnabled !== init.pruningEnabled ||
    current.pruningTtl !== init.pruningTtl ||
    current.pruningKeepLastAssistants !== init.pruningKeepLastAssistants ||
    current.pruningSoftTrimRatioPct !== init.pruningSoftTrimRatioPct ||
    current.pruningHardClearRatioPct !== init.pruningHardClearRatioPct ||
    current.pruningMinPrunableToolChars !== init.pruningMinPrunableToolChars ||
    current.pruningSoftTrimMaxChars !== init.pruningSoftTrimMaxChars ||
    current.pruningSoftTrimHeadChars !== init.pruningSoftTrimHeadChars ||
    current.pruningSoftTrimTailChars !== init.pruningSoftTrimTailChars ||
    current.pruningHardClearEnabled !== init.pruningHardClearEnabled ||
    current.pruningHardClearPlaceholder !== init.pruningHardClearPlaceholder;

  if (pruningSettingsChanged) {
    updates["agent.context_pruning.mode"] = current.pruningEnabled ? "cache-ttl" : "off";
  }
  if (current.pruningTtl !== init.pruningTtl) {
    updates["agent.context_pruning.ttl"] = current.pruningTtl;
  }
  if (current.pruningKeepLastAssistants !== init.pruningKeepLastAssistants) {
    updates["agent.context_pruning.keep_last_assistants"] = current.pruningKeepLastAssistants;
  }
  if (current.pruningSoftTrimRatioPct !== init.pruningSoftTrimRatioPct) {
    updates["agent.context_pruning.soft_trim_ratio"] = percentToShareString(current.pruningSoftTrimRatioPct);
  }
  if (current.pruningHardClearRatioPct !== init.pruningHardClearRatioPct) {
    updates["agent.context_pruning.hard_clear_ratio"] = percentToShareString(current.pruningHardClearRatioPct);
  }
  if (current.pruningMinPrunableToolChars !== init.pruningMinPrunableToolChars) {
    updates["agent.context_pruning.min_prunable_tool_chars"] = current.pruningMinPrunableToolChars;
  }
  if (current.pruningSoftTrimMaxChars !== init.pruningSoftTrimMaxChars) {
    updates["agent.context_pruning.soft_trim_max_chars"] = current.pruningSoftTrimMaxChars;
  }
  if (current.pruningSoftTrimHeadChars !== init.pruningSoftTrimHeadChars) {
    updates["agent.context_pruning.soft_trim_head_chars"] = current.pruningSoftTrimHeadChars;
  }
  if (current.pruningSoftTrimTailChars !== init.pruningSoftTrimTailChars) {
    updates["agent.context_pruning.soft_trim_tail_chars"] = current.pruningSoftTrimTailChars;
  }
  if (current.pruningHardClearEnabled !== init.pruningHardClearEnabled) {
    updates["agent.context_pruning.hard_clear_enabled"] = String(current.pruningHardClearEnabled);
  }
  if (current.pruningHardClearPlaceholder !== init.pruningHardClearPlaceholder) {
    updates["agent.context_pruning.hard_clear_placeholder"] = current.pruningHardClearPlaceholder;
  }

  return updates;
}
