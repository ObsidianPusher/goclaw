// Error codes matching Go pkg/protocol/errors.go

export const ErrorCodes = {
  INVALID_REQUEST: "INVALID_REQUEST",
  UNAUTHORIZED: "UNAUTHORIZED",
  NOT_FOUND: "NOT_FOUND",
  NOT_LINKED: "NOT_LINKED",
  NOT_PAIRED: "NOT_PAIRED",
  AGENT_TIMEOUT: "AGENT_TIMEOUT",
  UNAVAILABLE: "UNAVAILABLE",
  ALREADY_EXISTS: "ALREADY_EXISTS",
  RESOURCE_EXHAUSTED: "RESOURCE_EXHAUSTED",
  FAILED_PRECONDITION: "FAILED_PRECONDITION",
  INTERNAL: "INTERNAL",
} as const;

export class ApiError extends Error {
  constructor(
    public code: string,
    message: string,
    public details?: unknown,
    public retryable?: boolean,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export async function parseApiError(res: Response): Promise<ApiError> {
  const fallbackMessage = res.statusText || `HTTP ${res.status}`;
  const payload = await res.json().catch(() => null) as
    | { error?: string | { code?: string; message?: string; retryable?: boolean }; code?: string; message?: string; retryable?: boolean }
    | null;

  const nested = payload && typeof payload.error === "object" && payload.error !== null ? payload.error : null;
  const code = nested?.code ?? payload?.code ?? "HTTP_ERROR";
  const message =
    nested?.message ??
    (payload && typeof payload.error === "string" ? payload.error : null) ??
    payload?.message ??
    fallbackMessage;
  const retryable =
    nested?.retryable ??
    payload?.retryable ??
    (
      res.status === 408 ||
      res.status === 429 ||
      res.status === 502 ||
      res.status === 503 ||
      res.status === 504
    );

  return new ApiError(code, message, undefined, retryable);
}
