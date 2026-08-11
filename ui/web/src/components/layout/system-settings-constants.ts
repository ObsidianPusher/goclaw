export interface SessionContextSettingsState {
  compactionMaxHistorySharePct: string;
  compactionReserveTokensFloor: string;
  compactionKeepLastMessages: string;
  compactionMemoryFlushEnabled: boolean;
  compactionMemoryFlushSoftThresholdTokens: string;
  pruningEnabled: boolean;
  pruningTtl: string;
  pruningKeepLastAssistants: string;
  pruningSoftTrimRatioPct: string;
  pruningHardClearRatioPct: string;
  pruningMinPrunableToolChars: string;
  pruningSoftTrimMaxChars: string;
  pruningSoftTrimHeadChars: string;
  pruningSoftTrimTailChars: string;
  pruningHardClearEnabled: boolean;
  pruningHardClearPlaceholder: string;
}

export interface InitState {
  toolStatus: boolean;
  blockReply: boolean;
  intentClassify: boolean;
  dialogRetryCount: string;
  backgroundRetryCount: string;
  backupOutputDir: string;
  backupIntervalMinutes: string;
  llmProvider: string;
  llmModel: string;
  compThreshold: string;
  compKeepRecent: string;
  compMaxTokens: string;
  sessionContext: SessionContextSettingsState;
  kgAutoExtract: boolean;
  kgLegacyProvider: string;
  kgLegacyModel: string;
  kgMinConfidence: string;
}

export const DEFAULTS: InitState = {
  toolStatus: true, blockReply: false, intentClassify: true,
  dialogRetryCount: "5", backgroundRetryCount: "5",
  backupOutputDir: "", backupIntervalMinutes: "",
  llmProvider: "", llmModel: "",
  compThreshold: "", compKeepRecent: "", compMaxTokens: "",
  sessionContext: {
    compactionMaxHistorySharePct: "",
    compactionReserveTokensFloor: "",
    compactionKeepLastMessages: "",
    compactionMemoryFlushEnabled: true,
    compactionMemoryFlushSoftThresholdTokens: "",
    pruningEnabled: false,
    pruningTtl: "",
    pruningKeepLastAssistants: "",
    pruningSoftTrimRatioPct: "",
    pruningHardClearRatioPct: "",
    pruningMinPrunableToolChars: "",
    pruningSoftTrimMaxChars: "",
    pruningSoftTrimHeadChars: "",
    pruningSoftTrimTailChars: "",
    pruningHardClearEnabled: true,
    pruningHardClearPlaceholder: "",
  },
  kgAutoExtract: false, kgLegacyProvider: "", kgLegacyModel: "", kgMinConfidence: "0.75",
};

export function parseBool(v: string | undefined, fallback: boolean): boolean {
  if (v === undefined) return fallback;
  return v !== "false" && v !== "0";
}
