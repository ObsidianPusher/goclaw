import { generateId } from "@/lib/utils";
import type { EventFrame, ResponseFrame } from "./protocol";
import { PROTOCOL_VERSION } from "./protocol";
import { ApiError } from "./errors";
import type { HttpClient } from "./http-client";

type EventListener = (payload: unknown) => void;

interface PendingRequest {
  resolve: (payload: unknown) => void;
  reject: (error: ApiError) => void;
  timeout: ReturnType<typeof setTimeout>;
}

export type ConnectionState = "disconnected" | "connecting" | "connected";

const EVENT_STREAM_PATH = "/v1/events/stream";
const RPC_PATH = "/v1/rpc";
const TRANSPORT_HEADER = "X-GoClaw-Transport-Id";

export class WsClient {
  private pending = new Map<string, PendingRequest>();
  private eventListeners = new Map<string, Set<EventListener>>();
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private reconnectAttempts = 0;
  private authenticated = false;
  private intentionalClose = false;
  private pairingInProgress = false;
  private connectGeneration = 0;
  private eventAbortController: AbortController | null = null;
  private readonly transportId = generateId();

  role: "owner" | "admin" | "operator" | "viewer" | "" = "";
  tenantId = "";
  tenantName = "";
  tenantSlug = "";
  isOwner = false;
  isMasterScope = false;
  edition: "standard" | "lite" = "standard";
  serverVersion = "";

  private readonly maxReconnectDelay = 30_000;
  private readonly baseReconnectDelay = 1_000;
  private readonly defaultTimeout = 30_000;

  onAuthFailure: (() => void) | null = null;
  onPairingRequired: ((code: string, senderID: string) => void) | null = null;

  constructor(
    _url: string,
    private getToken: () => string,
    private getUserId: () => string,
    private getSenderID: () => string,
    private onStateChange: (state: ConnectionState) => void,
    private http: HttpClient,
  ) {}

  connect(): void {
    if (this.eventAbortController) return;

    this.intentionalClose = false;
    this.onStateChange("connecting");
    const generation = ++this.connectGeneration;

    this.authenticate(generation);
  }

  disconnect(): void {
    this.intentionalClose = true;
    this.pairingInProgress = false;
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    if (this.eventAbortController) {
      this.eventAbortController.abort();
      this.eventAbortController = null;
    }
    this.authenticated = false;
    this.rejectAllPending("Disconnected");
    this.onStateChange("disconnected");
  }

  get isConnected(): boolean {
    return this.authenticated && this.eventAbortController !== null;
  }

  resetTimeout(requestId: string, timeoutMs: number): void {
    const pending = this.pending.get(requestId);
    if (!pending) return;
    clearTimeout(pending.timeout);
    pending.timeout = setTimeout(() => {
      this.pending.delete(requestId);
      pending.reject(new ApiError("AGENT_TIMEOUT", `timed out after ${timeoutMs}ms of inactivity`));
    }, timeoutMs);
  }

  callWithId<T = unknown>(
    method: string,
    params?: Record<string, unknown>,
    timeoutMs?: number,
  ): { promise: Promise<T>; requestId: string } {
    const id = generateId();
    const timeout = timeoutMs ?? this.defaultTimeout;
    const promise = new Promise<T>((resolve, reject) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        reject(new ApiError("AGENT_TIMEOUT", `${method} timed out after ${timeout}ms`));
      }, timeout);

      this.pending.set(id, {
        resolve: resolve as (payload: unknown) => void,
        reject,
        timeout: timer,
      });

      this.invoke<T>(method, params)
        .then((payload) => {
          const pending = this.pending.get(id);
          if (!pending) return;
          this.pending.delete(id);
          clearTimeout(pending.timeout);
          pending.resolve(payload);
        })
        .catch((error) => {
          const pending = this.pending.get(id);
          if (!pending) return;
          this.pending.delete(id);
          clearTimeout(pending.timeout);
          pending.reject(error as ApiError);
        });
    });

    return { promise, requestId: id };
  }

  async call<T = unknown>(
    method: string,
    params?: Record<string, unknown>,
    timeoutMs?: number,
  ): Promise<T> {
    return this.callWithId<T>(method, params, timeoutMs).promise;
  }

  on(event: string, listener: EventListener): () => void {
    let listeners = this.eventListeners.get(event);
    if (!listeners) {
      listeners = new Set();
      this.eventListeners.set(event, listeners);
    }
    listeners.add(listener);

    return () => {
      listeners!.delete(listener);
      if (listeners!.size === 0) {
        this.eventListeners.delete(event);
      }
    };
  }

  private async authenticate(generation: number): Promise<void> {
    try {
      const res = await this.invoke<{
        role?: string;
        status?: string;
        pairing_code?: string;
        sender_id?: string;
        tenant_id?: string;
        tenant_name?: string;
        tenant_slug?: string;
        is_owner?: boolean;
        is_master_scope?: boolean;
        edition?: "standard" | "lite";
        server?: { name?: string; version?: string };
      }>("connect", {
        token: this.getToken(),
        user_id: this.getUserId(),
        sender_id: this.getSenderID(),
        locale: localStorage.getItem("goclaw:language") || "en",
        tenant_hint: localStorage.getItem("goclaw:tenant_hint") || "",
        tenant_id: localStorage.getItem("goclaw:tenant_id") || "",
        protocolVersion: PROTOCOL_VERSION,
      });
      if (this.connectGeneration !== generation) return;

      if (res?.status === "pending_pairing" && res.pairing_code && res.sender_id) {
        if (!this.pairingInProgress) {
          this.pairingInProgress = true;
          this.onPairingRequired?.(res.pairing_code, res.sender_id);
        }
        return;
      }
      this.pairingInProgress = false;

      if (this.getToken() && res?.role === "viewer") {
        this.intentionalClose = true;
        this.onAuthFailure?.();
        return;
      }

      this.authenticated = true;
      this.role = (res?.role as "owner" | "admin" | "operator" | "viewer") ?? "";
      this.tenantId = res?.tenant_id ?? "";
      this.tenantName = res?.tenant_name ?? "";
      this.tenantSlug = res?.tenant_slug ?? "";
      this.isOwner = res?.is_owner ?? false;
      this.isMasterScope = res?.is_master_scope ?? false;
      this.edition = res?.edition ?? "standard";
      this.serverVersion = res?.server?.version ?? "";
      this.onStateChange("connected");
      this.startEventStream(generation);
    } catch (e) {
      if (this.connectGeneration === generation) {
        if (e instanceof ApiError && e.code === "TENANT_ACCESS_REVOKED") {
          this.intentionalClose = true;
          this.onAuthFailure?.();
          return;
        }
        this.onStateChange("disconnected");
        this.scheduleReconnect();
      }
    }
  }

  private async invoke<T>(method: string, params?: Record<string, unknown>): Promise<T> {
    try {
      return await this.http.postWithHeaders<T>(
        RPC_PATH,
        { method, params },
        { [TRANSPORT_HEADER]: this.transportId },
      );
    } catch (error) {
      const apiError = error instanceof ApiError
        ? error
        : new ApiError("NETWORK_ERROR", "Cannot connect to server. Check if the gateway is running.");
      if (apiError.code === "TENANT_ACCESS_REVOKED") {
        this.onAuthFailure?.();
      }
      throw apiError;
    }
  }

  private startEventStream(generation: number): void {
    if (this.eventAbortController) {
      this.eventAbortController.abort();
    }
    const controller = new AbortController();
    this.eventAbortController = controller;

    this.http.streamFetch(
      EVENT_STREAM_PATH,
      controller.signal,
      { [TRANSPORT_HEADER]: this.transportId },
    )
      .then(async (response) => {
        const reader = response.body?.getReader();
        if (!reader) {
          throw new ApiError("UNAVAILABLE", "Event stream is unavailable");
        }
        const decoder = new TextDecoder();
        let buffer = "";

        while (true) {
          const { value, done } = await reader.read();
          if (done) break;
          buffer += decoder.decode(value, { stream: true });

          let boundary = buffer.indexOf("\n\n");
          while (boundary >= 0) {
            const rawEvent = buffer.slice(0, boundary);
            buffer = buffer.slice(boundary + 2);
            this.handleSSEChunk(rawEvent);
            boundary = buffer.indexOf("\n\n");
          }
        }
      })
      .catch((error) => {
        if (controller.signal.aborted) return;
        if (generation !== this.connectGeneration) return;
        if (error instanceof ApiError && error.code === "TENANT_ACCESS_REVOKED") {
          this.intentionalClose = true;
          this.onAuthFailure?.();
          return;
        }
        this.authenticated = false;
        this.eventAbortController = null;
        this.onStateChange("disconnected");
        if (!this.intentionalClose) {
          this.scheduleReconnect();
        }
      });
  }

  private handleSSEChunk(chunk: string): void {
    const lines = chunk
      .split("\n")
      .map((line) => line.trimEnd())
      .filter((line) => line.length > 0 && !line.startsWith(":"));
    if (lines.length === 0) return;

    const dataLine = lines.find((line) => line.startsWith("data:"));
    if (!dataLine) return;

    try {
      const frame = JSON.parse(dataLine.slice(5).trim()) as EventFrame | ResponseFrame;
      if (frame.type === "event") {
        this.handleEvent(frame as EventFrame);
      }
    } catch {
      // Ignore malformed keepalive chunks.
    }
  }

  private handleEvent(frame: EventFrame): void {
    const listeners = this.eventListeners.get(frame.event);
    if (listeners) {
      for (const fn of listeners) {
        try {
          fn(frame.payload);
        } catch {
          // Keep other listeners alive.
        }
      }
    }

    const wildcardListeners = this.eventListeners.get("*");
    if (wildcardListeners) {
      for (const fn of wildcardListeners) {
        try {
          fn({ event: frame.event, payload: frame.payload });
        } catch {
          // Keep other listeners alive.
        }
      }
    }
  }

  private rejectAllPending(reason: string): void {
    for (const [, req] of this.pending) {
      clearTimeout(req.timeout);
      req.reject(new ApiError("UNAVAILABLE", reason));
    }
    this.pending.clear();
  }

  private scheduleReconnect(): void {
    if (this.reconnectTimer || this.intentionalClose) return;

    this.reconnectAttempts++;
    const delay = Math.min(
      this.baseReconnectDelay * Math.pow(2, this.reconnectAttempts),
      this.maxReconnectDelay,
    );

    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      this.connect();
    }, delay);
  }
}
