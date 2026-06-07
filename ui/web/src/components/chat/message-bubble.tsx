import { Bot, User, Copy, PencilLine, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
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
  onEditPrompt?: (message: ChatMessage) => void;
  onDeletePrompt?: (message: ChatMessage) => void;
}

function MessageActions({
  message,
  isUser,
  onEditPrompt,
  onDeletePrompt,
}: {
  message: ChatMessage;
  isUser: boolean;
  onEditPrompt?: (message: ChatMessage) => void;
  onDeletePrompt?: (message: ChatMessage) => void;
}) {
  const { t } = useTranslation("common");
  const { copy } = useClipboard();
  const hasContent = !!message.content?.trim();

  return (
    <div className="flex items-center gap-1">
      {isUser && hasContent && onEditPrompt && (
        <button
          type="button"
          onClick={() => onEditPrompt(message)}
          className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-2xs text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground"
          title={t("edit")}
        >
          <PencilLine className="h-3 w-3" />
          {t("edit")}
        </button>
      )}
      {hasContent && (
        <button
          type="button"
          onClick={() => copy(message.content)}
          className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-2xs text-muted-foreground transition-colors hover:bg-accent hover:text-accent-foreground"
          title={t("copy")}
        >
          <Copy className="h-3 w-3" />
          {t("copy")}
        </button>
      )}
      {isUser && hasContent && onDeletePrompt && (
        <button
          type="button"
          onClick={() => onDeletePrompt(message)}
          className="inline-flex items-center gap-1 rounded-md px-2 py-1 text-2xs text-muted-foreground transition-colors hover:bg-destructive/10 hover:text-destructive"
          title={t("delete")}
        >
          <Trash2 className="h-3 w-3" />
          {t("delete")}
        </button>
      )}
    </div>
  );
}

export function MessageBubble({ message, onEditPrompt, onDeletePrompt }: MessageBubbleProps) {
  const timezone = useUiStore((s) => s.timezone);
  const isUser = message.role === "user";
  const isTool = message.role === "tool";

  if (isTool) return null;
  if (message.isNotification) return null;
  if (message.isBlockReply) return <BlockReplyBubble message={message} />;

  const isAssistant = message.role === "assistant";
  const hasThinking = isAssistant && !!message.thinking;
  const hasToolDetails = isAssistant && message.toolDetails && message.toolDetails.length > 0;
  const hasToolCalls = isAssistant && message.tool_calls && message.tool_calls.length > 0;
  const hasContent = !!message.content?.trim();

  if (isAssistant && !hasContent && !hasToolCalls && !hasToolDetails) return null;

  const isToolOnly = isAssistant && !hasContent && !hasThinking && (hasToolDetails || hasToolCalls);

  return (
    <div
      className={cn(
        "flex w-full min-w-0 flex-col gap-1.5 sm:flex-row sm:items-start sm:gap-2.5",
        isUser ? "sm:flex-row-reverse" : "sm:flex-row",
      )}
    >
      <div className="mt-1 hidden h-8 w-8 shrink-0 items-center justify-center rounded-full border bg-background sm:flex">
        {isUser ? <User className="h-4 w-4" /> : <Bot className="h-4 w-4" />}
      </div>

      {isToolOnly ? (
        <div className="min-w-0 w-full overflow-hidden rounded-2xl border bg-muted shadow-sm divide-y divide-border sm:flex-1">
          {hasThinking && (
            <div className="px-3 py-2">
              <ThinkingBlock text={message.thinking!} />
            </div>
          )}
          {hasToolDetails && message.toolDetails!.map((entry) => (
            <ToolCallCard key={entry.toolCallId} entry={entry} compact />
          ))}
          <div className="flex items-center justify-end gap-2 px-3 py-2">
            <MessageActions
              message={message}
              isUser={isUser}
              onEditPrompt={onEditPrompt}
              onDeletePrompt={onDeletePrompt}
            />
          </div>
        </div>
      ) : (
        <div
          className={cn(
            "min-w-0 overflow-hidden break-words px-4 py-3",
            isUser
              ? "self-end w-full max-w-[92%] rounded-2xl border border-border border-r-2 border-r-accent-foreground bg-card text-card-foreground shadow-sm sm:ml-auto sm:w-fit sm:max-w-[min(88%,44rem)]"
              : "self-start w-full max-w-full rounded-2xl border border-border bg-card text-card-foreground shadow-sm lg:px-5 lg:py-4",
          )}
        >
          {hasThinking && (
            <div className="mb-3">
              <ThinkingBlock text={message.thinking!} />
            </div>
          )}
          {hasToolDetails && (
            <div className="mb-3 rounded-xl border bg-muted divide-y divide-border">
              {message.toolDetails!.map((entry) => (
                <ToolCallCard key={entry.toolCallId} entry={entry} compact />
              ))}
            </div>
          )}
          <MessageContent
            content={message.content}
            role={message.role}
            mediaBasenames={message.mediaItems?.map((m) => m.path.split("/").pop() ?? "").filter(Boolean)}
          />
          {message.mediaItems && message.mediaItems.length > 0 && (
            <div className="mt-2">
              <MediaGallery items={message.mediaItems} />
            </div>
          )}
          <div className="mt-2 flex items-center justify-between gap-2">
            {message.timestamp ? (
              <div className="text-2xs text-muted-foreground">
                {new Intl.DateTimeFormat([], {
                  timeZone: resolveTimezone(timezone),
                  hour: "numeric",
                  minute: "2-digit",
                }).format(new Date(message.timestamp))}
              </div>
            ) : <div />}
            <MessageActions
              message={message}
              isUser={isUser}
              onEditPrompt={onEditPrompt}
              onDeletePrompt={onDeletePrompt}
            />
          </div>
        </div>
      )}
    </div>
  );
}
