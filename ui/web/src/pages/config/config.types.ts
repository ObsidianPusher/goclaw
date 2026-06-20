import type { CompactionConfig, ContextPruningConfig, MemoryConfig } from "@/types/agent";
import type { PendingCompactionValues } from "./sections/behavior-pending-compaction-card";

export interface QuotaWindowConfig {
  hour?: number;
  day?: number;
  week?: number;
}

export interface QuotaConfig {
  enabled: boolean;
  default: QuotaWindowConfig;
  providers?: Record<string, QuotaWindowConfig>;
  channels?: Record<string, QuotaWindowConfig>;
  groups?: Record<string, QuotaWindowConfig>;
}

export interface ServerConfig extends Record<string, unknown> {
  host?: string;
  port?: number;
  token?: string;
  owner_ids?: string[];
  allowed_origins?: string[];
  memory_limit_mb?: number;
  tool_status?: boolean;
  block_reply?: boolean;
  max_message_chars?: number;
  rate_limit_rpm?: number;
  inbound_debounce_ms?: number;
  injection_action?: string;
  quota?: QuotaConfig;
}

export interface AgentsDefaultsConfig extends Record<string, unknown> {
  provider?: string;
  model?: string;
  max_tokens?: number;
  temperature?: number;
  max_tool_iterations?: number;
  context_window?: number;
  workspace?: string;
  intent_classify?: boolean;
  memory?: MemoryConfig;
  compaction?: CompactionConfig;
  contextPruning?: ContextPruningConfig;
}

export interface AgentsConfig extends Record<string, unknown> {
  defaults?: AgentsDefaultsConfig;
}

export interface ToolExecApprovalConfig {
  security?: "deny" | "allowlist" | "full";
  ask?: "off" | "on-miss" | "always";
  allowlist?: string[];
}

export interface ToolsConfig extends Record<string, unknown> {
  profile?: string;
  rate_limit_per_hour?: number;
  allow?: string[];
  deny?: string[];
  alsoAllow?: string[];
  execApproval?: ToolExecApprovalConfig;
  shellDenyGroups?: Record<string, boolean>;
  scrub_credentials?: boolean;
}

export interface SessionsConfig extends Record<string, unknown> {
  scope?: string;
  dm_scope?: string;
}

export type PendingCompactionConfig = PendingCompactionValues;

export interface ChannelsConfig extends Record<string, unknown> {
  pending_compaction?: PendingCompactionConfig;
}

export interface TtsSummaryConfig extends Record<string, unknown> {
  provider?: string;
  auto?: string;
}

export interface CronConfig extends Record<string, unknown> {
  max_retries?: number;
  retry_base_delay?: string;
  retry_max_delay?: string;
  default_timezone?: string;
}

export interface TelemetryConfig extends Record<string, unknown> {
  enabled?: boolean;
  endpoint?: string;
  protocol?: string;
  insecure?: boolean;
  service_name?: string;
  headers?: Record<string, string>;
}

export interface RuntimeConfig extends Record<string, unknown> {
  memory_limit_mb?: number;
}

export interface BindingMatch {
  channel?: string;
  accountId?: string;
  peer?: { kind?: string; id?: string };
  guildId?: string;
}

export interface BindingConfig {
  agentId?: string;
  match?: BindingMatch;
}

export interface ConfigRoot extends Record<string, unknown> {
  gateway?: ServerConfig;
  runtime?: RuntimeConfig;
  agents?: AgentsConfig;
  tools?: ToolsConfig;
  sessions?: SessionsConfig;
  channels?: ChannelsConfig;
  tts?: TtsSummaryConfig;
  cron?: CronConfig;
  telemetry?: TelemetryConfig;
  bindings?: BindingConfig[];
}
