import { memo, useCallback, useMemo } from 'react'
import { useTranslation } from 'react-i18next'
import type { ChatMessage as Message } from '../../stores/chat-store'
import { formatTimestamp } from '../../lib/format'
import { ThinkingBlock } from './ThinkingBlock'
import { ToolCallBlock } from './ToolCallBlock'
import { MarkdownRenderer } from './MarkdownRenderer'
import { MediaBlock } from './MediaBlock'

interface MessageBubbleProps {
  message: Message
  /** True when this is the last assistant message during an active run */
  isStreaming?: boolean
  onEditPrompt?: (message: Message) => void
  onDeletePrompt?: (message: Message) => void
}

function MessageActions({
  message,
  onEditPrompt,
  onDeletePrompt,
}: {
  message: Message
  onEditPrompt?: (message: Message) => void
  onDeletePrompt?: (message: Message) => void
}) {
  const { t } = useTranslation('common')
  const isUser = message.role === 'user'
  const hasContent = !!message.content.trim()

  return (
    <div className="flex items-center gap-1">
      {isUser && hasContent && onEditPrompt && (
        <button
          type="button"
          onClick={() => onEditPrompt(message)}
          className="rounded-md px-2 py-1 text-[10px] text-text-muted transition-colors hover:bg-surface-tertiary hover:text-text-primary"
          title={t('edit')}
        >
          {t('edit')}
        </button>
      )}
      {hasContent && (
        <button
          type="button"
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(message.content)
            } catch {
              const textarea = document.createElement('textarea')
              textarea.value = message.content
              textarea.style.position = 'fixed'
              textarea.style.opacity = '0'
              document.body.appendChild(textarea)
              textarea.select()
              document.execCommand('copy')
              document.body.removeChild(textarea)
            }
          }}
          className="rounded-md px-2 py-1 text-[10px] text-text-muted transition-colors hover:bg-surface-tertiary hover:text-text-primary"
          title={t('copy')}
        >
          {t('copy')}
        </button>
      )}
      {isUser && hasContent && onDeletePrompt && (
        <button
          type="button"
          onClick={() => onDeletePrompt(message)}
          className="rounded-md px-2 py-1 text-[10px] text-text-muted transition-colors hover:bg-error/10 hover:text-error"
          title={t('delete')}
        >
          {t('delete')}
        </button>
      )}
    </div>
  )
}

export const MessageBubble = memo(function MessageBubble({ message, isStreaming, onEditPrompt, onDeletePrompt }: MessageBubbleProps) {
  if (message.role === 'user') {
    return (
      <div className="flex justify-end mb-4">
        <div className="max-w-[85%] bg-surface-secondary border border-border shadow-sm border-r-2 border-r-accent rounded-xl px-4 py-3">
          <p className="text-sm text-text-primary whitespace-pre-wrap break-words">{message.content}</p>
          <div className="mt-1 flex items-center justify-between gap-2">
            <time className="text-[10px] text-text-muted">
              {formatTimestamp(message.timestamp)}
            </time>
            <MessageActions message={message} onEditPrompt={onEditPrompt} onDeletePrompt={onDeletePrompt} />
          </div>
        </div>
      </div>
    )
  }

  const outputTokens = message.usage?.outputTokens ?? 0
  const toolCalls = message.toolCalls ?? []
  const hasTools = toolCalls.length > 0
  const hasContent = !!message.content.trim()
  const hasMedia = !!message.media?.length
  const showFooter = hasContent || hasMedia
  const handleEditPrompt = useCallback(() => {
    if (onEditPrompt) onEditPrompt(message)
  }, [message, onEditPrompt])
  const handleDeletePrompt = useCallback(() => {
    if (onDeletePrompt) onDeletePrompt(message)
  }, [message, onDeletePrompt])
  const actions = useMemo(() => (
    <MessageActions
      message={message}
      onEditPrompt={onEditPrompt ? handleEditPrompt : undefined}
      onDeletePrompt={onDeletePrompt ? handleDeletePrompt : undefined}
    />
  ), [handleDeletePrompt, handleEditPrompt, message, onDeletePrompt, onEditPrompt])

  return (
    <div className={`min-w-0 ${showFooter ? 'mb-6' : 'mb-2'}`}>
      {message.thinkingText && (
        <ThinkingBlock text={message.thinkingText} isStreaming={isStreaming && !message.content} />
      )}

      {hasTools && (
        <div className="mb-2 rounded-md border border-border bg-surface-tertiary/30 divide-y divide-border overflow-hidden">
          {toolCalls.map((tc) => (
            <ToolCallBlock key={tc.toolId} toolCall={tc} compact />
          ))}
        </div>
      )}

      {message.content && (
        <div className="min-w-0 overflow-hidden">
          <MarkdownRenderer content={message.content} />
          {isStreaming && (
            <span className="inline-block w-0.5 h-4 bg-accent animate-pulse rounded-sm ml-0.5 align-text-bottom" />
          )}
        </div>
      )}

      {isStreaming && !message.content && !message.thinkingText && toolCalls.length === 0 && (
        <span className="inline-block w-0.5 h-4 bg-accent animate-pulse rounded-sm" />
      )}

      {message.media?.length ? <MediaBlock items={message.media} /> : null}

      {showFooter && (
        <div className="flex items-center justify-between gap-2 mt-1 text-[10px] text-text-muted">
          <time>{formatTimestamp(message.timestamp)}</time>
          <div className="flex items-center gap-2">
            {outputTokens > 0 && (
              <span>· {outputTokens.toLocaleString()} tokens</span>
            )}
            {actions}
          </div>
        </div>
      )}
    </div>
  )
}, (prev, next) => {
  return (
    prev.message === next.message &&
    prev.isStreaming === next.isStreaming &&
    prev.onEditPrompt === next.onEditPrompt &&
    prev.onDeletePrompt === next.onDeletePrompt
  )
})
