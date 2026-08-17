export interface InitState {
  toolStatus: boolean;
  blockReply: boolean;
  intentClassify: boolean;
  compThreshold: string;
  compKeepRecent: string;
  compMaxTokens: string;
  kgMinConfidence: string;
  systemProvider: string;
  systemModel: string;
  sessionContext: SessionContextSettingsState;
}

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

export const DEFAULTS: InitState = {
  toolStatus: true, blockReply: false, intentClassify: true,
  compThreshold: "", compKeepRecent: "", compMaxTokens: "",
  kgMinConfidence: "0.75",
  systemProvider: "", systemModel: "",
  sessionContext: {
    compactionMaxHistorySharePct: "85",
    compactionReserveTokensFloor: "20000",
    compactionKeepLastMessages: "4",
    compactionMemoryFlushEnabled: true,
    compactionMemoryFlushSoftThresholdTokens: "4000",
    pruningEnabled: true,
    pruningTtl: "5m",
    pruningKeepLastAssistants: "1",
    pruningSoftTrimRatioPct: "10",
    pruningHardClearRatioPct: "30",
    pruningMinPrunableToolChars: "5000",
    pruningSoftTrimMaxChars: "6000",
    pruningSoftTrimHeadChars: "1000",
    pruningSoftTrimTailChars: "1000",
    pruningHardClearEnabled: true,
    pruningHardClearPlaceholder: "[Old tool result content cleared]",
  },
};

export function parseBool(v: string | undefined, fallback: boolean): boolean {
  if (v === undefined) return fallback;
  return v !== "false" && v !== "0";
}
