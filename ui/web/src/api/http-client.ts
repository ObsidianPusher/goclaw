import { ApiError, parseApiError } from "./errors";
import { getLocalStorage } from "@/lib/browser";

export class HttpClient {
  onAuthFailure: (() => void) | null = null;
  private readonly defaultTimeoutMs = 30_000;
  private readonly uploadTimeoutMs = 120_000;
  private readonly downloadTimeoutMs = 60_000;
  private readonly safeRetryAttempts = 3;
  private static readonly timeoutErrorName = "AbortError";

  constructor(
    private baseUrl: string,
    private getToken: () => string,
    private getUserId: () => string,
    private getSenderID: () => string = () => "",
  ) {}

  async get<T>(path: string, params?: Record<string, string>): Promise<T> {
    const url = this.buildUrl(path, params);
    return this.request<T>(url, { method: "GET" });
  }

  async post<T>(path: string, body?: unknown): Promise<T> {
    return this.request<T>(this.buildUrl(path), {
      method: "POST",
      body: body ? JSON.stringify(body) : undefined,
    });
  }

  async put<T>(path: string, body?: unknown): Promise<T> {
    return this.request<T>(this.buildUrl(path), {
      method: "PUT",
      body: body ? JSON.stringify(body) : undefined,
    });
  }

  async patch<T>(path: string, body?: unknown): Promise<T> {
    return this.request<T>(this.buildUrl(path), {
      method: "PATCH",
      body: body ? JSON.stringify(body) : undefined,
    });
  }

  async delete<T>(path: string): Promise<T> {
    return this.request<T>(this.buildUrl(path), { method: "DELETE" });
  }

  async downloadBlob(path: string): Promise<Blob> {
    const res = await this.sendWithRetry(this.buildUrl(path), {
      method: "GET",
      headers: this.headers(),
    }, this.downloadTimeoutMs);
    if (!res.ok) {
      throw await parseApiError(res);
    }
    return res.blob();
  }

  /** Fetch a streaming response (SSE). Returns the raw Response for manual reading. */
  async streamFetch(path: string, signal?: AbortSignal): Promise<Response> {
    const res = await this.fetchWithTimeout(this.buildUrl(path), {
      method: "GET",
      headers: this.authHeaders(),
      signal,
    }, this.downloadTimeoutMs, signal);
    if (!res.ok) throw await parseApiError(res);
    return res;
  }

  /** Build a full URL with auth token as query param (for <img> src, download links). */
  rawUrl(path: string, params?: Record<string, string>): string {
    return this.buildUrl(path, params);
  }

  /** Fetch raw blob with auth headers (for images, binary files). */
  async fetchBlob(path: string, params?: Record<string, string>): Promise<Blob> {
    const url = this.buildUrl(path, params);
    const res = await this.sendWithRetry(url, {
      method: "GET",
      headers: this.authHeaders(),
    }, this.downloadTimeoutMs);
    if (!res.ok) throw await parseApiError(res);
    return res.blob();
  }

  async upload<T>(path: string, formData: FormData): Promise<T> {
    const res = await this.fetchWithTimeout(this.buildUrl(path), {
      method: "POST",
      headers: this.authHeaders(),
      body: formData,
    }, this.uploadTimeoutMs);

    if (!res.ok) {
      throw await parseApiError(res);
    }

    return this.readJson<T>(res);
  }

  private buildUrl(path: string, params?: Record<string, string>): string {
    const url = new URL(path, this.baseUrl || window.location.origin);
    if (params) {
      for (const [k, v] of Object.entries(params)) {
        if (v) url.searchParams.set(k, v);
      }
    }
    return url.toString();
  }

  /** Public auth headers — for SSE streams and custom fetch calls. */
  getAuthHeaders(): Record<string, string> {
    return this.authHeaders();
  }

  /** Auth-only headers (no Content-Type), for SSE / blob requests. */
  private authHeaders(): Record<string, string> {
    const h: Record<string, string> = {};
    const token = this.getToken();
    if (token) h["Authorization"] = `Bearer ${token}`;
    const userId = this.getUserId();
    if (userId) h["X-GoClaw-User-Id"] = userId;
    const senderID = this.getSenderID();
    if (senderID) h["X-GoClaw-Sender-Id"] = senderID;
    // Tenant scope: narrow cross-tenant admin to a specific tenant
    const tenantScope = getLocalStorage()?.getItem("goclaw:tenant_id");
    if (tenantScope) h["X-GoClaw-Tenant-Id"] = tenantScope;
    return h;
  }

  private headers(): Record<string, string> {
    return { "Content-Type": "application/json", ...this.authHeaders() };
  }

  private async request<T>(url: string, init: RequestInit): Promise<T> {
    let res: Response;
    try {
      res = await this.sendWithRetry(url, {
        ...init,
        headers: { ...this.headers(), ...(init.headers as Record<string, string>) },
      }, this.defaultTimeoutMs);
    } catch (err) {
      if (err instanceof ApiError) {
        throw err;
      }
      if (err instanceof DOMException && err.name === HttpClient.timeoutErrorName) {
        throw err;
      }
      throw new ApiError("NETWORK_ERROR", "Cannot connect to server. Check if the gateway is running.");
    }

    if (!res.ok) {
      const err = await parseApiError(res);
      if (res.status === 401 || err.code === "TENANT_ACCESS_REVOKED") {
        this.onAuthFailure?.();
      }
      throw err;
    }

    return this.readJson<T>(res);
  }

  private async sendWithRetry(
    url: string,
    init: RequestInit,
    timeoutMs: number,
  ): Promise<Response> {
    const method = (init.method ?? "GET").toUpperCase();
    const canRetry = this.isSafeRetryMethod(method) && !init.signal;
    const maxAttempts = canRetry ? this.safeRetryAttempts : 1;

    let lastResponse: Response | null = null;
    let lastError: unknown = null;

    for (let attempt = 1; attempt <= maxAttempts; attempt++) {
      try {
        const response = await this.fetchWithTimeout(url, init, timeoutMs);
        if (!canRetry || !this.shouldRetryStatus(response.status) || attempt === maxAttempts) {
          return response;
        }
        lastResponse = response;
        response.body?.cancel().catch(() => undefined);
      } catch (error) {
        lastError = error;
        if (!canRetry || !this.shouldRetryError(error) || attempt === maxAttempts) {
          throw error;
        }
      }

      await this.sleep(this.retryDelayMs(attempt));
    }

    if (lastResponse) {
      return lastResponse;
    }
    throw lastError instanceof Error ? lastError : new ApiError("NETWORK_ERROR", "Cannot connect to server. Check if the gateway is running.");
  }

  private async readJson<T>(res: Response): Promise<T> {
    if (res.status === 204 || res.headers.get("content-length") === "0") {
      return undefined as T;
    }

    const text = await res.text();
    if (text.trim().length === 0) {
      return undefined as T;
    }

    return JSON.parse(text) as T;
  }

  private async fetchWithTimeout(
    url: string,
    init: RequestInit,
    timeoutMs: number,
    externalSignal?: AbortSignal,
  ): Promise<Response> {
    const controller = new AbortController();
    let timedOut = false;
    const timeout = window.setTimeout(() => {
      timedOut = true;
      controller.abort(new DOMException("Request timed out", HttpClient.timeoutErrorName));
    }, timeoutMs);
    const abortExternal = () => controller.abort(externalSignal?.reason);

    if (externalSignal) {
      if (externalSignal.aborted) {
        controller.abort(externalSignal.reason);
      } else {
        externalSignal.addEventListener("abort", abortExternal, { once: true });
      }
    }

    try {
      return await fetch(url, {
        ...init,
        signal: controller.signal,
      });
    } catch (err) {
      if (controller.signal.aborted) {
        if (timedOut) {
          throw new ApiError("NETWORK_TIMEOUT", `Request timed out after ${timeoutMs}ms`);
        }
        if (externalSignal?.aborted) {
          throw externalSignal.reason instanceof DOMException
            ? externalSignal.reason
            : new DOMException("Request aborted", HttpClient.timeoutErrorName);
        }
        throw new ApiError("NETWORK_ERROR", "Cannot connect to server. Check if the gateway is running.");
      }
      if (err instanceof DOMException && err.name === HttpClient.timeoutErrorName) {
        throw new ApiError("NETWORK_TIMEOUT", `Request timed out after ${timeoutMs}ms`);
      }
      throw err;
    } finally {
      window.clearTimeout(timeout);
      if (externalSignal) {
        externalSignal.removeEventListener("abort", abortExternal);
      }
    }
  }

  private isSafeRetryMethod(method: string): boolean {
    return method === "GET" || method === "HEAD";
  }

  private shouldRetryStatus(status: number): boolean {
    return status === 408 || status === 429 || status === 502 || status === 503 || status === 504;
  }

  private shouldRetryError(error: unknown): boolean {
    if (error instanceof TypeError) {
      return true;
    }
    if (!(error instanceof ApiError)) {
      return false;
    }
    return error.code === "NETWORK_ERROR" || error.retryable === true;
  }

  private retryDelayMs(attempt: number): number {
    return attempt === 1 ? 300 : 800;
  }

  private async sleep(ms: number): Promise<void> {
    await new Promise((resolve) => window.setTimeout(resolve, ms));
  }
}
