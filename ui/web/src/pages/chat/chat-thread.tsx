import { memo, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { Bot } from "lucide-react";
import { MessageBubble } from "@/components/chat/message-bubble";
import { ActiveRunZone } from "@/components/chat/active-run-zone";
import { SystemNotification } from "@/components/chat/system-notification";
import { MessageContent } from "@/components/chat/message-content";
import { ToolCallCard } from "@/components/chat/tool-call-card";
import { ThinkingBlock } from "@/components/chat/thinking-block";
import { ChatImageGalleryProvider } from "@/components/chat/chat-image-gallery-context";
import { useAutoScroll } from "@/hooks/use-auto-scroll";
import { stripAssistantProcessLeakage } from "@/lib/chat-content";
import type { ChatMessage, RunActivity, ToolStreamEntry } from "@/types/chat";
import type { LightboxImage } from "@/components/shared/image-lightbox";

interface ChatThreadProps {
  messages: ChatMessage[];
  streamText: string | null;
  thinkingText: string | null;
  blockReplies: ChatMessage[];
  toolStream: ToolStreamEntry[];
  activity: RunActivity | null;
  isRunning: boolean;
  isBusy: boolean;
  loading?: boolean;
  scrollTrigger?: number;
  disablePromptMutations?: boolean;
  onEditPrompt?: (message: ChatMessage) => void;
  onDeletePrompt?: (message: ChatMessage, transcriptIndex: number) => void;
}

function normalizeContentLines(content: string): string[] {
  return content
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);
}

function extractToolSummaryPrefixes(msg: ChatMessage): string[] {
  return (msg.toolDetails ?? []).map((entry) => {
    const args = entry.arguments ?? {};
    const key = args.path ?? args.command ?? args.query ?? args.url ?? args.name;
    const suffix = typeof key === "string" ? ` ${key}` : "";
    return `${entry.name}${suffix}`.trim().toLowerCase();
  });
}

function isProcessLikeAssistantMessage(msg: ChatMessage): boolean {
  if (msg.role !== "assistant") return false;

  if (msg.phase === "commentary") return true;

  const hasTools = (msg.toolDetails && msg.toolDetails.length > 0) || (msg.tool_calls && msg.tool_calls.length > 0);
  if (!hasTools) return false;

  const cleaned = stripAssistantProcessLeakage(msg.content ?? "").trim();
  if (!cleaned) return true;

  const lines = normalizeContentLines(cleaned);
  if (lines.length === 0) return true;
  if (lines.length > 3) return false;

  const prefixes = extractToolSummaryPrefixes(msg);
  if (prefixes.length === 0) return false;

  return lines.every((line) => {
    const normalized = line.toLowerCase();
    return prefixes.some((prefix) => normalized === prefix || normalized.startsWith(`${prefix} `));
  });
}

type DisplayItem =
  | { kind: "message"; msg: ChatMessage; idx: number; transcriptIndex: number }
  | { kind: "notification"; msg: ChatMessage; idx: number; transcriptIndex: number }
  | { kind: "merged-tools"; msgs: ChatMessage[]; idx: number; transcriptIndex: number };

interface IndexedMessage {
  msg: ChatMessage;
  transcriptIndex: number;
}

function getProcessText(msg: ChatMessage): string | undefined {
  if (msg.phase !== "commentary") return msg.thinking?.trim() || undefined;

  const parts = [msg.thinking?.trim(), stripAssistantProcessLeakage(msg.content ?? "").trim()].filter(Boolean);
  return parts.length > 0 ? parts.join("\n\n") : undefined;
}

function mergeToolGroupIntoMessage(toolMsgs: ChatMessage[], msg: ChatMessage): ChatMessage {
  const groupedThinking = toolMsgs
    .map((item) => getProcessText(item))
    .filter((value): value is string => Boolean(value));
  const groupedTools = toolMsgs.flatMap((item) => item.toolDetails ?? []);
  const currentThinking = getProcessText(msg);
  const currentTools = msg.toolDetails ?? [];

  return {
    ...msg,
    thinking: [...groupedThinking, currentThinking].filter(Boolean).join("\n\n") || undefined,
    toolDetails: dedupeToolDetails([...groupedTools, ...currentTools]),
  };
}

function dedupeToolDetails(entries: ToolStreamEntry[]): ToolStreamEntry[] {
  const seen = new Set<string>();
  const result: ToolStreamEntry[] = [];
  for (const entry of entries) {
    const key = entry.toolCallId || `${entry.runId}:${entry.name}:${entry.startedAt}`;
    if (seen.has(key)) continue;
    seen.add(key);
    result.push(entry);
  }
  return result;
}

/** Merge consecutive tool-only assistant messages into single groups */
function buildDisplayItems(messages: ChatMessage[]): DisplayItem[] {
  const filtered: IndexedMessage[] = [];
  for (let transcriptIndex = 0; transcriptIndex < messages.length; transcriptIndex += 1) {
    const msg = messages[transcriptIndex]!;
    if (msg.role === "user" && typeof msg.content === "string" && msg.content.startsWith("[System]")) {
      continue;
    }
    if (msg.role === "assistant" && msg.isStreaming) {
      continue;
    }
    filtered.push({ msg, transcriptIndex });
  }

  const items: DisplayItem[] = [];
  let toolGroup: ChatMessage[] = [];
  let groupStartIdx = 0;
  let groupStartTranscriptIndex = -1;

  const flushToolGroup = () => {
    if (toolGroup.length > 0) {
      items.push({
        kind: "merged-tools",
        msgs: toolGroup,
        idx: groupStartIdx,
        transcriptIndex: groupStartTranscriptIndex,
      });
      toolGroup = [];
      groupStartTranscriptIndex = -1;
    }
  };

  filtered.forEach(({ msg, transcriptIndex }, i) => {
    if (msg.isNotification) {
      flushToolGroup();
      items.push({ kind: "notification", msg, idx: i, transcriptIndex });
    } else if (isProcessLikeAssistantMessage(msg)) {
      if (toolGroup.length === 0) {
        groupStartIdx = i;
        groupStartTranscriptIndex = transcriptIndex;
      }
      toolGroup.push(msg);
    } else {
      const hasToolGroup = toolGroup.length > 0;
      const nextMsg =
        hasToolGroup && msg.role === "assistant"
          ? mergeToolGroupIntoMessage(toolGroup, msg)
          : msg;
      if (hasToolGroup && msg.role === "assistant") {
        toolGroup = [];
        groupStartTranscriptIndex = -1;
      } else {
        flushToolGroup();
      }
      items.push({ kind: "message", msg: nextMsg, idx: i, transcriptIndex });
    }
  });
  flushToolGroup();

  return items;
}

export const ChatThread = memo(function ChatThread({
  messages, streamText, thinkingText, blockReplies, toolStream,
  activity, isRunning, isBusy, loading, scrollTrigger = 0, disablePromptMutations, onEditPrompt, onDeletePrompt,
}: ChatThreadProps) {
  const { t } = useTranslation("chat");
  const { ref, onScroll } = useAutoScroll<HTMLDivElement>(
    [messages.length, streamText, thinkingText, toolStream.length],
    100,
    scrollTrigger,
  );

  const displayItems = useMemo(() => buildDisplayItems(messages), [messages]);

  // Collect all images from all messages for conversation-wide gallery.
  // Sources: mediaItems (attached files) + markdown inline images ![alt](src).
  const allImages = useMemo<LightboxImage[]>(() => {
    const seen = new Set<string>();
    const imgs: LightboxImage[] = [];
    const add = (src: string, alt?: string, fileName?: string, size?: number) => {
      const key = src.split("?")[0] ?? src; // dedupe by path without query params
      if (seen.has(key)) return;
      seen.add(key);
      imgs.push({ src, alt, fileName, size });
    };
    for (const msg of messages) {
      // From mediaItems (attached files)
      if (msg.mediaItems) {
        for (const item of msg.mediaItems) {
          if (item.kind === "image") add(item.path, item.fileName ?? "", item.fileName, item.size);
        }
      }
      // From markdown inline images: ![alt](src)
      if (msg.content) {
        const re = /!\[([^\]]*)\]\(([^)]+)\)/g;
        let match: RegExpExecArray | null;
        while ((match = re.exec(msg.content)) !== null) {
          const alt = match[1] ?? "";
          let src = match[2] ?? "";
          // Resolve relative file paths to API URL
          if (src && !src.startsWith("http") && !src.startsWith("/v1/files/")) {
            src = `/v1/files/${encodeURIComponent(src)}`;
          }
          if (src) add(src, alt, alt || (src.split("/").pop() ?? "image"));
        }
      }
    }
    return imgs;
  }, [messages]);

  if (messages.length === 0 && !isBusy) {
    if (loading) {
      return (
        <div className="flex h-full min-h-[40vh] items-center justify-center">
          <div className="h-6 w-6 animate-spin rounded-full border-2 border-muted-foreground border-t-transparent" />
        </div>
      );
    }
    return (
      <div className="flex h-full min-h-[40vh] flex-col items-center justify-center gap-2 px-4 text-center text-muted-foreground">
        <p className="text-lg font-medium">{t("empty.title")}</p>
        <p className="text-sm">{t("empty.description")}</p>
      </div>
    );
  }

  return (
    <ChatImageGalleryProvider images={allImages}>
      <div
        ref={ref}
        onScroll={onScroll}
        className="h-full min-h-0 min-w-0 overflow-y-auto overscroll-y-contain px-2 py-2.5 touch-scroll sm:px-3 sm:py-3.5 lg:px-4 lg:py-4.5 xl:px-5"
        style={{
          backgroundImage: "radial-gradient(circle at top, color-mix(in oklab, var(--color-primary) 6%, transparent), transparent 52%), radial-gradient(circle, color-mix(in oklab, var(--color-border) 58%, transparent) 1px, transparent 1px)",
          backgroundSize: "100% 100%, 32px 32px",
        }}
      >
        <div className="mx-auto w-full max-w-5xl space-y-3 pb-5 sm:space-y-4 lg:space-y-[1.1rem]">
          {displayItems.map((item) => {
            switch (item.kind) {
              case "notification":
                return <SystemNotification key={`notif-${item.idx}`} message={item.msg} />;
              case "message":
                return (
                  <MessageBubble
                    key={`msg-${item.idx}`}
                    message={item.msg}
                    transcriptIndex={item.transcriptIndex}
                    disablePromptMutations={disablePromptMutations}
                    onEditPrompt={onEditPrompt}
                    onDeletePrompt={onDeletePrompt}
                  />
                );
              case "merged-tools":
                return <MergedToolGroup key={`tools-${item.idx}`} msgs={item.msgs} />;
            }
          })}

          <ActiveRunZone
            isRunning={isRunning}
            activity={activity}
            thinkingText={thinkingText}
            streamText={streamText}
            blockReplies={blockReplies}
            toolStream={toolStream}
          />
        </div>
      </div>
    </ChatImageGalleryProvider>
  );
});

/** Renders multiple consecutive tool-only messages as a single compact card */
function MergedToolGroup({ msgs }: { msgs: ChatMessage[] }) {
  // Collect all tool details from all messages
  const allTools = dedupeToolDetails(msgs.flatMap((msg) => msg.toolDetails ?? []));
  const allThinking = msgs.map((m) => m.thinking?.trim()).filter((value): value is string => Boolean(value));
  const commentaryContent = msgs
    .map((m) => (m.phase === "commentary" ? stripAssistantProcessLeakage(m.content ?? "").trim() : ""))
    .filter((value): value is string => Boolean(value));

  return (
    <div className="flex items-start gap-2.5">
      <div className="mt-1 flex h-9 w-9 shrink-0 items-center justify-center rounded-2xl border border-border/55 bg-background/78 shadow-sm backdrop-blur">
        <Bot className="h-4 w-4" />
      </div>
      <div className="min-w-0 flex-1 overflow-hidden divide-y divide-border/60 rounded-[1.2rem] border border-border/55 bg-card/74 shadow-sm backdrop-blur-md">
        {allThinking.length > 0 && (
          <div className="px-3 py-2">
            <ThinkingBlock text={allThinking.join("\n\n")} />
          </div>
        )}
        {commentaryContent.length > 0 && (
          <div className="px-3 py-2">
            <MessageContent content={commentaryContent.join("\n\n")} role="assistant" />
          </div>
        )}
        {allTools.map((entry) => (
          <ToolCallCard key={entry.toolCallId} entry={entry} compact />
        ))}
      </div>
    </div>
  );
}
