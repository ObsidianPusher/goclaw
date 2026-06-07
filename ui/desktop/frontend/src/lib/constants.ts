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

// Fallback timezone list if Intl.supportedValuesOf is unavailable
export const COMMON_TIMEZONES = [
  'UTC', 'America/New_York', 'America/Chicago', 'America/Denver', 'America/Los_Angeles',
  'America/Sao_Paulo', 'Europe/London', 'Europe/Paris', 'Europe/Berlin', 'Europe/Moscow',
  'Asia/Dubai', 'Asia/Kolkata', 'Asia/Bangkok', 'Asia/Saigon', 'Asia/Ho_Chi_Minh',
  'Asia/Shanghai', 'Asia/Tokyo', 'Asia/Seoul', 'Asia/Singapore', 'Asia/Hong_Kong',
  'Australia/Sydney', 'Pacific/Auckland',
]

// Returns all IANA timezones if browser supports it, otherwise fallback list
export function getAllTimezones(): string[] {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const intlAny = Intl as any
  return typeof intlAny.supportedValuesOf === 'function'
    ? intlAny.supportedValuesOf('timeZone')
    : COMMON_TIMEZONES
}
