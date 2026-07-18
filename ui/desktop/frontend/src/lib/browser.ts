import type { Language } from "./constants";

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

export function getInitialLanguage(): Language {
  const stored = getLocalStorage()?.getItem("goclaw:language");
  if (stored === "en" || stored === "zh") return stored;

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
