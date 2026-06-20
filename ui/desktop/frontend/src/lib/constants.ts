// Supported languages for the desktop app
export const LANGUAGES = [
  { value: 'en', label: 'EN', flag: '🇺🇸' },
  { value: 'zh', label: '中文', flag: '🇨🇳' },
] as const

export type Language = (typeof LANGUAGES)[number]['value']

export function getInitialLanguage(): Language {
  const stored = localStorage.getItem('goclaw:language')
  if (stored === 'en' || stored === 'zh') return stored

  const candidates = [...navigator.languages, navigator.language].filter(Boolean).map((lang) => lang.toLowerCase())
  for (const lang of candidates) {
    if (lang.startsWith('zh')) return 'zh'
    if (lang.startsWith('en')) return 'en'
  }

  return 'en'
}

export { FALLBACK_TIMEZONES as COMMON_TIMEZONES, getAllTimezones } from "../../../../shared/src/timezone"
