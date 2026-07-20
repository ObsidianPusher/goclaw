import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'

// --- EN namespaces ---
import enCommon from './locales/en/common.json'
import enChat from './locales/en/chat.json'
import enAgents from './locales/en/agents.json'
import enProviders from './locales/en/providers.json'
import enSkills from './locales/en/skills.json'
import enCron from './locales/en/cron.json'
import enMcp from './locales/en/mcp.json'
import enTools from './locales/en/tools.json'
import enTraces from './locales/en/traces.json'
import enMemory from './locales/en/memory.json'
import enStorage from './locales/en/storage.json'
import enSessions from './locales/en/sessions.json'
import enDesktop from './locales/en/desktop.json'
import enChannels from './locales/en/channels.json'
import enTts from './locales/en/tts.json'

// --- ZH namespaces ---
import zhCommon from './locales/zh/common.json'
import zhChat from './locales/zh/chat.json'
import zhAgents from './locales/zh/agents.json'
import zhProviders from './locales/zh/providers.json'
import zhSkills from './locales/zh/skills.json'
import zhCron from './locales/zh/cron.json'
import zhMcp from './locales/zh/mcp.json'
import zhTools from './locales/zh/tools.json'
import zhTraces from './locales/zh/traces.json'
import zhMemory from './locales/zh/memory.json'
import zhStorage from './locales/zh/storage.json'
import zhSessions from './locales/zh/sessions.json'
import zhDesktop from './locales/zh/desktop.json'
import zhChannels from './locales/zh/channels.json'
import zhTts from './locales/zh/tts.json'
import { getLocalStorage } from '../lib/browser'
import { getInitialLanguage } from '../lib/constants'

const STORAGE_KEY = 'goclaw:language'

i18n.use(initReactI18next).init({
  resources: {
    en: {
      common: enCommon, chat: enChat, agents: enAgents, providers: enProviders,
      skills: enSkills, cron: enCron, mcp: enMcp, tools: enTools,
      traces: enTraces, memory: enMemory, storage: enStorage, sessions: enSessions,
      desktop: enDesktop, channels: enChannels, tts: enTts,
    },
    zh: {
      common: zhCommon, chat: zhChat, agents: zhAgents, providers: zhProviders,
      skills: zhSkills, cron: zhCron, mcp: zhMcp, tools: zhTools,
      traces: zhTraces, memory: zhMemory, storage: zhStorage, sessions: zhSessions,
      desktop: zhDesktop, channels: zhChannels, tts: zhTts,
    },
  },
  ns: ['common', 'chat', 'agents', 'providers', 'skills', 'cron', 'mcp', 'tools', 'traces', 'memory', 'storage', 'sessions', 'desktop', 'channels', 'tts'],
  defaultNS: 'common',
  lng: getInitialLanguage(),
  fallbackLng: 'en',
  interpolation: { escapeValue: false },
})

// Persist language on change
i18n.on('languageChanged', (lng) => {
  getLocalStorage()?.setItem(STORAGE_KEY, lng)
  document.documentElement.lang = lng
})

export default i18n
