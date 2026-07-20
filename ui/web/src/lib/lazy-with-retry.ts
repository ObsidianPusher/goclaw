import { lazy } from "react";
import type { ComponentType } from "react";
import { getSessionStorage } from "@/lib/browser";

const CHUNK_RELOAD_KEY_PREFIX = "chunk-failed-reload";

function isBrowser(): boolean {
  return typeof window !== "undefined";
}

function getChunkReloadKey(): string {
  if (!isBrowser()) return CHUNK_RELOAD_KEY_PREFIX;
  return `${CHUNK_RELOAD_KEY_PREFIX}:${window.location.pathname}`;
}

function buildCacheBustedUrl(): string | null {
  if (!isBrowser()) return null;
  const url = new URL(window.location.href);
  url.searchParams.set("__chunk_reload", String(Date.now()));
  return url.toString();
}

function isChunkLoadFailure(error: unknown): boolean {
  const message = error instanceof Error ? `${error.name}: ${error.message}` : String(error);
  return /Failed to fetch dynamically imported module|Importing a module script failed|Loading chunk/i.test(message);
}

/**
 * Wraps React.lazy() with retry logic for failed chunk loads.
 * - Retries the import once on failure (handles transient network errors)
 * - If retry fails, forces a cache-busted page reload to clear stale chunk URLs
 * - sessionStorage guard prevents infinite reload loops per route
 */
export function lazyWithRetry(
  importFn: () => Promise<{ default: ComponentType<any> }>,
) {
  return lazy(async () => {
    try {
      return await importFn();
    } catch {
      // Retry once after transient failure
      try {
        return await importFn();
      } catch (retryError) {
        if (isChunkLoadFailure(retryError) && isBrowser()) {
          // If this route has not attempted a hard reload yet, do a cache-busted
          // navigation first. This is much more reliable than a plain reload
          // when the browser or an intermediary cache holds an old chunk graph.
          const reloadKey = getChunkReloadKey();
          const sessionStorage = getSessionStorage();
          if (!sessionStorage?.getItem(reloadKey)) {
            sessionStorage?.setItem(reloadKey, "1");
            const bustedUrl = buildCacheBustedUrl();
            if (bustedUrl) {
              window.location.replace(bustedUrl);
              return new Promise<never>(() => {});
            }
            window.location.reload();
            return new Promise<never>(() => {});
          }
        }
        // Already reloaded and still failing — let ErrorBoundary handle it
        throw retryError;
      }
    }
  });
}
