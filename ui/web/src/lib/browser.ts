import { LOCAL_STORAGE_KEYS, type Language } from "@/lib/constants";

function getWindowObject(): Window | null {
  return typeof window === "undefined" ? null : window;
}

function getNavigatorObject(): Navigator | null {
  return typeof navigator === "undefined" ? null : navigator;
}

export function getLocalStorage(): Storage | null {
  try {
    return getWindowObject()?.localStorage ?? null;
  } catch {
    return null;
  }
}

export function getSessionStorage(): Storage | null {
  try {
    return getWindowObject()?.sessionStorage ?? null;
  } catch {
    return null;
  }
}

export function getStoredLanguage(): Language | null {
  const stored = getLocalStorage()?.getItem(LOCAL_STORAGE_KEYS.LANGUAGE);
  return stored === "en" || stored === "zh" ? stored : null;
}

export function detectPreferredLanguage(): Language {
  const navigatorObject = getNavigatorObject();
  const candidates = [
    ...(navigatorObject?.languages ?? []),
    navigatorObject?.language ?? "",
  ]
    .filter(Boolean)
    .map((lang) => lang.toLowerCase());

  for (const lang of candidates) {
    if (lang.startsWith("zh")) return "zh";
    if (lang.startsWith("en")) return "en";
  }

  return "en";
}

export function getInitialLanguage(): Language {
  return getStoredLanguage() ?? detectPreferredLanguage();
}
