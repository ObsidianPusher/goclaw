export interface InitState {
  toolStatus: boolean;
  blockReply: boolean;
  intentClassify: boolean;
  backupOutputDir: string;
  backupIntervalMinutes: string;
  llmProvider: string;
  llmModel: string;
  compThreshold: string;
  compKeepRecent: string;
  compMaxTokens: string;
  kgAutoExtract: boolean;
  kgLegacyProvider: string;
  kgLegacyModel: string;
  kgMinConfidence: string;
}

export const DEFAULTS: InitState = {
  toolStatus: true, blockReply: false, intentClassify: true,
  backupOutputDir: "", backupIntervalMinutes: "",
  llmProvider: "", llmModel: "",
  compThreshold: "", compKeepRecent: "", compMaxTokens: "",
  kgAutoExtract: false, kgLegacyProvider: "", kgLegacyModel: "", kgMinConfidence: "0.75",
};

export function parseBool(v: string | undefined, fallback: boolean): boolean {
  if (v === undefined) return fallback;
  return v !== "false" && v !== "0";
}
