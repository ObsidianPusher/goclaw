// Supported languages for the desktop app
import { getInitialLanguage as resolveInitialLanguage } from "./browser"

export const LANGUAGES = [
  { value: 'en', label: 'EN', flag: '🇺🇸' },
  { value: 'zh', label: '中文', flag: '🇨🇳' },
] as const

export type Language = (typeof LANGUAGES)[number]['value']

export function getInitialLanguage(): Language {
  return resolveInitialLanguage()
}

export { FALLBACK_TIMEZONES as COMMON_TIMEZONES, getAllTimezones } from "../../../../shared/src/timezone"
