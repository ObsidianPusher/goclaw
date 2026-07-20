export interface InitState {
  toolStatus: boolean;
  blockReply: boolean;
  intentClassify: boolean;
  backupOutputDir: string;
  backupIntervalMinutes: string;
  compProvider: string;
  compModel: string;
  compThreshold: string;
  compKeepRecent: string;
  compMaxTokens: string;
  kgProvider: string;
  kgModel: string;
  kgMinConfidence: string;
  bgProvider: string;
  bgModel: string;
}

export const DEFAULTS: InitState = {
  toolStatus: true, blockReply: false, intentClassify: true,
  backupOutputDir: "", backupIntervalMinutes: "",
  compProvider: "", compModel: "",
  compThreshold: "", compKeepRecent: "", compMaxTokens: "",
  kgProvider: "", kgModel: "", kgMinConfidence: "0.75",
  bgProvider: "", bgModel: "",
};

export function parseBool(v: string | undefined, fallback: boolean): boolean {
  if (v === undefined) return fallback;
  return v !== "false" && v !== "0";
}
