export function shouldIgnoreRunningStatus(
  responseRunId: string | undefined,
  terminalRunId: string | null,
): boolean {
  return !!responseRunId && responseRunId === terminalRunId;
}
