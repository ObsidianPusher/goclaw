import { LOCAL_STORAGE_KEYS } from "@/lib/constants";
import { getLocalStorage } from "@/lib/browser";

const SETUP_SKIPPED_PREFIX = `${LOCAL_STORAGE_KEYS.SETUP_SKIPPED}:`;

interface SetupSkipScope {
  tenantId?: string;
  tenantSlug?: string;
  userId?: string;
}

function getScopePart(value: string | null | undefined, fallback: string) {
  const trimmed = value?.trim();
  return trimmed && trimmed.length > 0 ? trimmed : fallback;
}

function getScopedSetupSkipKey(scope: SetupSkipScope) {
  const tenantScope = getScopePart(scope.tenantId ?? scope.tenantSlug, "default");
  const userScope = getScopePart(scope.userId, "anonymous");
  return `${SETUP_SKIPPED_PREFIX}${tenantScope}:${userScope}`;
}

export function isSetupSkipped(scope: SetupSkipScope) {
  return getLocalStorage()?.getItem(getScopedSetupSkipKey(scope)) === "1";
}

export function markSetupSkipped(scope: SetupSkipScope) {
  getLocalStorage()?.setItem(getScopedSetupSkipKey(scope), "1");
}

export function clearSetupSkippedState() {
  const storage = getLocalStorage();
  if (!storage) return;
  const keysToRemove: string[] = [];
  for (let i = 0; i < storage.length; i += 1) {
    const key = storage.key(i);
    if (!key) continue;
    if (key.startsWith(SETUP_SKIPPED_PREFIX)) {
      keysToRemove.push(key);
    }
  }

  keysToRemove.forEach((key) => storage.removeItem(key));
}
