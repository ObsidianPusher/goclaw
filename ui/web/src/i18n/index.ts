import i18n from "i18next";
import { initReactI18next } from "react-i18next";

const STORAGE_KEY = "goclaw:language";
const SUPPORTED_LANGUAGES = ["en", "vi", "zh"] as const;
type SupportedLanguage = typeof SUPPORTED_LANGUAGES[number];
type LocaleNamespace = Record<string, unknown>;

const localeModules = import.meta.glob<{ default: LocaleNamespace }>("./locales/*/*.json");
const loadedLanguages = new Set<SupportedLanguage>();
let initPromise: Promise<typeof i18n> | null = null;
let languageListenerBound = false;

function isSupportedLanguage(language: string): language is SupportedLanguage {
  return SUPPORTED_LANGUAGES.includes(language as SupportedLanguage);
}

function getInitialLanguage(): SupportedLanguage {
  const stored = localStorage.getItem(STORAGE_KEY);
  if (stored && isSupportedLanguage(stored)) return stored;
  const lang = navigator.language.toLowerCase();
  if (lang.startsWith("vi")) return "vi";
  if (lang.startsWith("zh")) return "zh";
  return "en";
}

const ns = [
  "common", "sidebar", "topbar", "login", "overview", "chat",
  "agents", "teams", "sessions", "skills", "cron", "config",
  "channels", "providers", "traces", "events",
  "usage", "approvals", "nodes", "logs", "tools", "mcp", "tts",
  "setup", "memory", "vault", "storage", "pending-messages", "contacts", "activity", "api-keys",
  "cli-credentials", "packages", "tenants", "system-settings", "import-export",
  "v3-capabilities",
  "backup",
  "hooks",
] as const;

async function loadLanguageResources(language: SupportedLanguage) {
  const entries = await Promise.all(
    ns.map(async (namespace) => {
      const loader = localeModules[`./locales/${language}/${namespace}.json`];
      if (!loader) {
        throw new Error(`Missing locale module: ${language}/${namespace}.json`);
      }
      const mod = await loader();
      return [namespace, mod.default] as const;
    }),
  );

  return Object.fromEntries(entries);
}

async function ensureLanguageLoaded(language: SupportedLanguage) {
  if (loadedLanguages.has(language)) return;

  const resources = await loadLanguageResources(language);
  for (const [namespace, content] of Object.entries(resources)) {
    i18n.addResourceBundle(language, namespace, content, true, true);
  }
  loadedLanguages.add(language);
}

function bindLanguageListener() {
  if (languageListenerBound) return;
  languageListenerBound = true;
  i18n.on("languageChanged", (lng) => {
    localStorage.setItem(STORAGE_KEY, lng);
    document.documentElement.lang = lng;
  });
}

export async function initI18n() {
  if (initPromise) return initPromise;

  initPromise = (async () => {
    const initialLanguage = getInitialLanguage();
    const resources: Partial<Record<SupportedLanguage, Record<string, LocaleNamespace>>> = {
      en: await loadLanguageResources("en"),
    };
    loadedLanguages.add("en");

    if (initialLanguage !== "en") {
      resources[initialLanguage] = await loadLanguageResources(initialLanguage);
      loadedLanguages.add(initialLanguage);
    }

    if (!i18n.isInitialized) {
      await i18n.use(initReactI18next).init({
        resources,
        ns: [...ns],
        defaultNS: "common",
        lng: initialLanguage,
        fallbackLng: "en",
        interpolation: { escapeValue: false },
        missingKeyHandler: import.meta.env.DEV
          ? (_lngs, _ns, key) => console.warn(`[i18n] missing: ${key}`)
          : undefined,
      });
    }

    bindLanguageListener();
    document.documentElement.lang = i18n.language || initialLanguage;
    return i18n;
  })();

  return initPromise;
}

export async function changeAppLanguage(language: string) {
  const nextLanguage: SupportedLanguage = isSupportedLanguage(language) ? language : "en";
  await initI18n();
  await ensureLanguageLoaded(nextLanguage);
  await i18n.changeLanguage(nextLanguage);
}

export default i18n;
