import { afterEach, describe, expect, it, vi } from "vitest";
import { HttpClient } from "./http-client";

function createClient() {
  return new HttpClient("https://example.com", () => "", () => "");
}

afterEach(() => {
  vi.unstubAllGlobals();
  localStorage.clear();
});

describe("HttpClient", () => {
  it("returns undefined for 204 no-content responses", async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204, statusText: "No Content" }));
    vi.stubGlobal("fetch", fetchMock as unknown as typeof fetch);

    const client = createClient();
    const result = await client.delete<void>("/v1/vault/documents/123");

    expect(result).toBeUndefined();
    expect(fetchMock).toHaveBeenCalledWith(
      "https://example.com/v1/vault/documents/123",
      expect.objectContaining({
        method: "DELETE",
        headers: expect.objectContaining({
          "Content-Type": "application/json",
        }),
      }),
    );
  });

  it("parses JSON responses from successful requests", async () => {
    const payload = { deleted: true };
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify(payload), {
        status: 200,
        headers: { "content-type": "application/json" },
      }),
    );
    vi.stubGlobal("fetch", fetchMock as unknown as typeof fetch);

    const client = createClient();
    const result = await client.post<{ deleted: boolean }>("/v1/test", { id: "123" });

    expect(result).toEqual(payload);
  });

  it("fails fast when request times out", async () => {
    vi.useFakeTimers();
    const fetchMock = vi.fn((_input: RequestInfo | URL, init?: RequestInit) => {
      const promise = new Promise((_resolve, reject) => {
        init?.signal?.addEventListener("abort", () => {
          reject(new DOMException("timeout", "AbortError"));
        });
      });
      void promise.catch(() => undefined);
      return promise;
    });
    vi.stubGlobal("fetch", fetchMock as unknown as typeof fetch);

    const client = createClient();
    const promise = client.get("/v1/hang");
    const assertion = expect(promise).rejects.toMatchObject({
      code: "NETWORK_TIMEOUT",
    });
    try {
      await vi.advanceTimersByTimeAsync(30_001);
      await assertion;
    } finally {
      vi.useRealTimers();
    }
  });

  it("maps non-timeout fetch failures to a network error", async () => {
    const fetchMock = vi.fn().mockRejectedValue(new TypeError("Failed to fetch"));
    vi.stubGlobal("fetch", fetchMock as unknown as typeof fetch);

    const client = createClient();

    await expect(client.get("/v1/fail")).rejects.toMatchObject({
      code: "NETWORK_ERROR",
    });
  });

  it("retries transient GET failures before succeeding", async () => {
    vi.useFakeTimers();
    const fetchMock = vi
      .fn()
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ ok: true }), {
          status: 200,
          headers: { "content-type": "application/json" },
        }),
      );
    vi.stubGlobal("fetch", fetchMock as unknown as typeof fetch);

    const client = createClient();
    try {
      const promise = client.get<{ ok: boolean }>("/v1/retry");
      await vi.advanceTimersByTimeAsync(301);
      const result = await promise;

      expect(result).toEqual({ ok: true });
      expect(fetchMock).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it("retries retryable GET status codes before succeeding", async () => {
    vi.useFakeTimers();
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(new Response("temporarily unavailable", { status: 503, statusText: "Service Unavailable" }))
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ ok: true }), {
          status: 200,
          headers: { "content-type": "application/json" },
        }),
      );
    vi.stubGlobal("fetch", fetchMock as unknown as typeof fetch);

    const client = createClient();
    try {
      const promise = client.get<{ ok: boolean }>("/v1/retry-status");
      await vi.advanceTimersByTimeAsync(301);
      const result = await promise;

      expect(result).toEqual({ ok: true });
      expect(fetchMock).toHaveBeenCalledTimes(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it("keeps external aborts as abort errors", async () => {
    const fetchMock = vi.fn((_input: RequestInfo | URL, init?: RequestInit) =>
      new Promise((_resolve, reject) => {
        init?.signal?.addEventListener("abort", () => {
          reject(new DOMException("Request aborted", "AbortError"));
        });
      }),
    );
    vi.stubGlobal("fetch", fetchMock as unknown as typeof fetch);

    const client = createClient();
    const external = new AbortController();
    const promise = client.streamFetch("/v1/abort", external.signal);
    external.abort();

    await expect(promise).rejects.toBeInstanceOf(DOMException);
  });
});
