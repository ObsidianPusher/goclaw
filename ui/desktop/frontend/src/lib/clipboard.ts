import { isValidElement } from 'react'

const BLOCK_ELEMENT_TAGS = new Set([
  'article',
  'blockquote',
  'div',
  'figcaption',
  'figure',
  'footer',
  'h1',
  'h2',
  'h3',
  'h4',
  'h5',
  'h6',
  'header',
  'li',
  'main',
  'ol',
  'p',
  'pre',
  'section',
  'table',
  'tbody',
  'tfoot',
  'thead',
  'tr',
  'ul',
])

const TEXT_KEYS = ['children', 'label', 'text', 'title', 'content', 'name', 'value'] as const

export function serializeClipboardText(value: unknown): string {
  return serializeValue(value, new WeakSet()).replace(/\n{3,}/g, '\n\n').trimEnd()
}

export async function copyToClipboard(value: unknown): Promise<boolean> {
  const text = serializeClipboardText(value)

  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    try {
      const textarea = document.createElement('textarea')
      textarea.value = text
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      const ok = document.execCommand('copy')
      document.body.removeChild(textarea)
      return ok
    } catch {
      return false
    }
  }
}

function serializeValue(value: unknown, seen: WeakSet<object>): string {
  if (value == null) return ''
  if (typeof value === 'string') return value
  if (typeof value === 'number' || typeof value === 'boolean' || typeof value === 'bigint') return String(value)

  if (Array.isArray(value)) {
    return value.map((item) => serializeValue(item, seen)).join('')
  }

  if (isValidElement(value)) {
    const type = typeof value.type === 'string' ? value.type : null
    if (type === 'br') return '\n'

    const props = (value.props ?? {}) as Record<string, unknown>
    const serialized = serializePreferredText(props, seen)
    return type && BLOCK_ELEMENT_TAGS.has(type) && serialized ? `${serialized}\n` : serialized
  }

  if (typeof value === 'object') {
    if (seen.has(value)) return ''
    seen.add(value)

    const preferred = serializePreferredText(value as Record<string, unknown>, seen)
    if (preferred) return preferred

    return safeStringify(value)
  }

  return String(value)
}

function serializePreferredText(record: Record<string, unknown>, seen: WeakSet<object>): string {
  for (const key of TEXT_KEYS) {
    const candidate = record[key]
    if (candidate == null) continue
    if (typeof candidate === 'string' && candidate.length === 0) continue
    return serializeValue(candidate, seen)
  }
  return ''
}

function safeStringify(value: unknown): string {
  const seen = new WeakSet<object>()
  return JSON.stringify(
    value,
    (_key, current) => {
      if (!current || typeof current !== 'object') return current
      if (seen.has(current)) return '[Circular]'
      seen.add(current)
      return current
    },
    2,
  ) ?? ''
}
