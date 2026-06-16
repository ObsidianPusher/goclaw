import { memo } from "react";
import { Bot, User, Copy, PencilLine, Trash2, ChevronRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { sanitizeDisplayContent } from "@/lib/chat-content";
import { MessageContent } from "./message-content";
import { ThinkingBlock } from "./thinking-block";
import { ToolCallCard } from "./tool-call-card";
import { BlockReplyBubble } from "./block-reply-bubble";
import { MediaGallery } from "./media-gallery";
import { useUiStore } from "@/stores/use-ui-store";
import { resolveTimezone } from "@/lib/format";
import { useClipboard } from "@/hooks/use-clipboard";
import type { ChatMessage } from "@/types/chat";

interface MessageBubbleProps {
  message: ChatMessage;
  disablePromptMutations?: boolean;
  onEditPrompt?: (message: ChatMessage) => void;
  onDeletePrompt?: (message: ChatMessage, transcriptIndex: number) => void;
  transcriptIndex?: number;
}

function MessageActions({
  message,
  isUser,
  displayContent,
  disablePromptMutations,
  onEditPrompt,
  onDeletePrompt,
  transcriptIndex,
}: {
  message: ChatMessage;
  isUser: boolean;
  displayContent: string;
  disablePromptMutations?: boolean;
  onEditPrompt?: (message: ChatMessage) => void;
  onDeletePrompt?: (message: ChatMessage, transcriptIndex: number) => void;
  transcriptIndex?: number;
}) {
  const { t } = useTranslation("common");
  const { copy } = useClipboard();
  const hasContent = !!displayContent.trim();

  return (
    <div className="flex flex-wrap items-center justify-end gap-1 opacity-100 transition-opacity sm:gap-1.5 sm:opacity-0 sm:group-hover:opacity-100 sm:group-focus-within:opacity-100">
      {isUser && hasContent && onEditPrompt && !disablePromptMutations && (
        <button
          type="button"
          onClick={() => onEditPrompt(message)}
          className="inline-flex min-h-8 items-center gap-1 rounded-lg px-2.5 py-1 text-[11px] font-medium text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground"
          title={t("edit")}
        >
          <PencilLine className="h-3 w-3" />
          {t("edit")}
        </button>
      )}
      {hasContent && (
        <button
          type="button"
          onClick={() => copy(displayContent)}
          className="inline-flex min-h-8 items-center gap-1 rounded-lg px-2.5 py-1 text-[11px] font-medium text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground"
          title={t("copy")}
        >
          <Copy className="h-3 w-3" />
          {t("copy")}
        </button>
      )}
      {isUser && hasContent && onDeletePrompt && !disablePromptMutations && (
        <button
          type="button"
          onClick={() => {
            if (typeof transcriptIndex === "number") {
              onDeletePrompt(message, transcriptIndex);
            }
          }}
          className="inline-flex min-h-8 items-center gap-1 rounded-lg px-2.5 py-1 text-[11px] font-medium text-muted-foreground transition-colors hover:bg-destructive/10 hover:text-destructive"
          title={t("delete")}
        >
          <Trash2 className="h-3 w-3" />
          {t("delete")}
        </button>
      )}
    </div>
  );
}

export const MessageBubble = memo(function MessageBubble({
  message,
  disablePromptMutations,
  onEditPrompt,
  onDeletePrompt,
  transcriptIndex,
}: MessageBubbleProps) {
  const timezone = useUiStore((s) => s.timezone);
  const isUser = message.role === "user";
  const isTool = message.role === "tool";
  const isAssistant = message.role === "assistant";
  const displayContent = isAssistant ? sanitizeDisplayContent(message.content ?? "", message.role) : message.content ?? "";

  if (isTool) return null;
  if (message.isNotification) return null;
  if (message.isBlockReply) return <BlockReplyBubble message={message} />;

  const hasThinking = isAssistant && !!message.thinking;
  const hasToolDetails = isAssistant && message.toolDetails && message.toolDetails.length > 0;
  const hasToolCalls = isAssistant && message.tool_calls && message.tool_calls.length > 0;
  const hasContent = !!displayContent.trim();
  const hasMedia = (message.mediaItems?.length ?? 0) > 0;

  if (isAssistant && !hasContent && !hasMedia && !hasToolCalls && !hasToolDetails) return null;

  const isToolOnly = isAssistant && !hasContent && !hasThinking && (hasToolDetails || hasToolCalls);
  const showCollapsedProcess = isAssistant && hasContent && (hasThinking || hasToolDetails);

  return (
    <div
      className={cn(
        "group flex w-full min-w-0 flex-col gap-1.5 sm:flex-row sm:items-start sm:gap-2.5",
        isUser ? "sm:flex-row-reverse" : "sm:flex-row",
      )}
    >
      <div className="mt-1 hidden h-8 w-8 shrink-0 items-center justify-center rounded-full border bg-background sm:flex">
        {isUser ? <User className="h-4 w-4" /> : <Bot className="h-4 w-4" />}
      </div>

      {isToolOnly ? (
        <div className="min-w-0 w-full overflow-hidden rounded-[1.25rem] border border-border/65 bg-card/88 shadow-[0_10px_28px_-18px_rgba(15,23,42,0.28)] backdrop-blur-sm divide-y divide-border/70 sm:flex-1">
          {hasThinking && (
            <div className="px-3 py-2">
              <ThinkingBlock text={message.thinking!} />
            </div>
          )}
          {hasToolDetails && message.toolDetails!.map((entry) => (
            <ToolCallCard key={entry.toolCallId} entry={entry} compact />
          ))}
          <div className="flex items-center justify-end gap-2 border-t border-border/60 bg-muted/20 px-3 py-2">
            <MessageActions
              message={message}
              isUser={isUser}
              displayContent={displayContent}
              disablePromptMutations={disablePromptMutations}
              onEditPrompt={onEditPrompt}
              onDeletePrompt={onDeletePrompt}
              transcriptIndex={transcriptIndex}
            />
          </div>
        </div>
      ) : (
        <div
          className={cn(
            "min-w-0 overflow-hidden break-words px-4 py-3.5 sm:px-[1.15rem]",
            isUser
              ? "self-end w-full max-w-[94%] rounded-[1.6rem] border border-border/70 border-r-[3px] border-r-primary/80 bg-card/96 text-card-foreground shadow-[0_14px_36px_-24px_rgba(15,23,42,0.34)] sm:ml-auto sm:w-fit sm:max-w-[min(88%,46rem)]"
              : "self-start w-full max-w-full rounded-[1.45rem] border border-border/70 bg-card/94 text-card-foreground shadow-[0_14px_36px_-24px_rgba(15,23,42,0.26)] lg:px-5 lg:py-4",
          )}
        >
          {showCollapsedProcess && (
            <AssistantProcessSection thinking={message.thinking} toolCount={message.toolDetails?.length ?? 0}>
              {hasThinking && (
                <div className="mb-3">
                  <ThinkingBlock text={message.thinking!} />
                </div>
              )}
              {hasToolDetails && (
                <div className="rounded-xl border bg-muted/60 divide-y divide-border">
                  {message.toolDetails!.map((entry) => (
                    <ToolCallCard key={entry.toolCallId} entry={entry} compact />
                  ))}
                </div>
              )}
            </AssistantProcessSection>
          )}
          <MessageContent
            content={displayContent}
            role={message.role}
            mediaBasenames={message.mediaItems?.map((m) => m.path.split("/").pop() ?? "").filter(Boolean)}
          />
          {message.mediaItems && message.mediaItems.length > 0 && (
            <div className="mt-2">
              <MediaGallery items={message.mediaItems} />
            </div>
          )}
          <div className="mt-3 flex items-end justify-between gap-3 border-t border-border/45 pt-2.5">
            {message.timestamp ? (
              <div className="shrink-0 text-[11px] text-muted-foreground">
                {new Intl.DateTimeFormat([], {
                  timeZone: resolveTimezone(timezone),
                  hour: "numeric",
                  minute: "2-digit",
                }).format(new Date(message.timestamp))}
              </div>
            ) : <div />}
            <div className="min-w-0 flex-1">
              <MessageActions
                message={message}
                isUser={isUser}
                displayContent={displayContent}
                disablePromptMutations={disablePromptMutations}
                onEditPrompt={onEditPrompt}
                onDeletePrompt={onDeletePrompt}
                transcriptIndex={transcriptIndex}
              />
            </div>
          </div>
        </div>
      )}
    </div>
  );
});

function AssistantProcessSection({
  thinking,
  toolCount,
  children,
}: {
  thinking?: string;
  toolCount: number;
  children: React.ReactNode;
}) {
  const labels: string[] = [];
  if (thinking?.trim()) labels.push("思考");
  if (toolCount > 0) labels.push(`${toolCount} 个工具`);

  return (
    <details className="group mb-3 overflow-hidden rounded-xl border border-border/60 bg-muted/28">
      <summary className="flex cursor-pointer list-none items-center gap-2 px-3 py-2 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground [&::-webkit-details-marker]:hidden">
        <ChevronRight className="h-3.5 w-3.5 shrink-0 transition-transform group-open:rotate-90" />
        <span>过程</span>
        {labels.length > 0 && <span className="text-[11px] text-muted-foreground/85">{labels.join(" · ")}</span>}
      </summary>
      <div className="border-t border-border/55 px-3 py-3">
        {children}
      </div>
    </details>
  );
}
