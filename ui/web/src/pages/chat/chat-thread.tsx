import { memo, useMemo } from "react";
import { useTranslation } from "react-i18next";
import { Bot } from "lucide-react";
import { MessageBubble } from "@/components/chat/message-bubble";
import { ActiveRunZone } from "@/components/chat/active-run-zone";
import { SystemNotification } from "@/components/chat/system-notification";
import { TeamActivityPanel } from "@/components/chat/team-activity-panel";
import { ToolCallCard } from "@/components/chat/tool-call-card";
import { ThinkingBlock } from "@/components/chat/thinking-block";
import { ChatImageGalleryProvider } from "@/components/chat/chat-image-gallery-context";
import { useAutoScroll } from "@/hooks/use-auto-scroll";
import type { ChatMessage, ToolStreamEntry, RunActivity, ActiveTeamTask } from "@/types/chat";
import type { LightboxImage } from "@/components/shared/image-lightbox";

interface ChatThreadProps {
  messages: ChatMessage[];
  streamText: string | null;
  thinkingText: string | null;
  toolStream: ToolStreamEntry[];
  blockReplies: ChatMessage[];
  activity: RunActivity | null;
  teamTasks: ActiveTeamTask[];
  isRunning: boolean;
  isBusy: boolean;
  loading?: boolean;
  scrollTrigger?: number;
  onToggleTaskPanel?: () => void;
}

/** Check if a message is tool-only (no user-visible text content) */
function isToolOnlyMsg(msg: ChatMessage): boolean {
  if (msg.role !== "assistant") return false;
  const hasContent = !!msg.content?.trim();
  const hasTools = (msg.toolDetails && msg.toolDetails.length > 0) || (msg.tool_calls && msg.tool_calls.length > 0);
  return !hasContent && !!hasTools;
}

type DisplayItem =
  | { kind: "message"; msg: ChatMessage; idx: number }
  | { kind: "notification"; msg: ChatMessage; idx: number }
  | { kind: "merged-tools"; msgs: ChatMessage[]; idx: number };

/** Merge consecutive tool-only assistant messages into single groups */
function buildDisplayItems(messages: ChatMessage[]): DisplayItem[] {
  const filtered = messages.filter(
    (msg) => !(msg.role === "user" && typeof msg.content === "string" && msg.content.startsWith("[System]")),
  );

  const items: DisplayItem[] = [];
  let toolGroup: ChatMessage[] = [];
  let groupStartIdx = 0;

  const flushToolGroup = () => {
    if (toolGroup.length > 0) {
      items.push({ kind: "merged-tools", msgs: toolGroup, idx: groupStartIdx });
      toolGroup = [];
    }
  };

  filtered.forEach((msg, i) => {
    if (msg.isNotification) {
      flushToolGroup();
      items.push({ kind: "notification", msg, idx: i });
    } else if (isToolOnlyMsg(msg)) {
      if (toolGroup.length === 0) groupStartIdx = i;
      toolGroup.push(msg);
    } else {
      flushToolGroup();
      items.push({ kind: "message", msg, idx: i });
    }
  });
  flushToolGroup();

  return items;
}

export const ChatThread = memo(function ChatThread({
  messages, streamText, thinkingText, toolStream, blockReplies,
  activity, teamTasks, isRunning, isBusy, loading, scrollTrigger = 0, onToggleTaskPanel,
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
        className="h-full min-h-0 min-w-0 overflow-y-auto overscroll-y-contain px-2.5 py-3 touch-scroll sm:px-4 sm:py-5 lg:px-6 lg:py-6 xl:px-8"
        style={{
          backgroundImage: "radial-gradient(circle at top, color-mix(in oklab, var(--color-primary) 8%, transparent), transparent 44%), radial-gradient(circle, color-mix(in oklab, var(--color-border) 88%, transparent) 1px, transparent 1px)",
          backgroundSize: "100% 100%, 26px 26px",
        }}
      >
        <div className="mx-auto w-full max-w-5xl space-y-3 pb-8 sm:space-y-5 lg:space-y-6">
          {displayItems.map((item) => {
            switch (item.kind) {
              case "notification":
                return <SystemNotification key={`notif-${item.idx}`} message={item.msg} />;
              case "message":
                return <MessageBubble key={`msg-${item.idx}`} message={item.msg} />;
              case "merged-tools":
                return <MergedToolGroup key={`tools-${item.idx}`} msgs={item.msgs} />;
            }
          })}

          {teamTasks.length > 0 && <TeamActivityPanel tasks={teamTasks} onTogglePanel={onToggleTaskPanel} />}

          <ActiveRunZone
            isRunning={isRunning}
            activity={activity}
            thinkingText={thinkingText}
            streamText={streamText}
            toolStream={toolStream}
            blockReplies={blockReplies}
          />
        </div>
      </div>
    </ChatImageGalleryProvider>
  );
});

/** Renders multiple consecutive tool-only messages as a single compact card */
function MergedToolGroup({ msgs }: { msgs: ChatMessage[] }) {
  // Collect all tool details from all messages
  const allTools = msgs.flatMap((msg) => msg.toolDetails ?? []);
  const allThinking = msgs.map((m) => m.thinking).filter(Boolean);

  return (
    <div className="flex items-start gap-3">
      <div className="mt-1 flex h-9 w-9 shrink-0 items-center justify-center rounded-2xl border border-border/70 bg-background/92 shadow-sm backdrop-blur">
        <Bot className="h-4 w-4" />
      </div>
      <div className="min-w-0 flex-1 overflow-hidden rounded-[1.35rem] border border-border/70 bg-card/90 shadow-sm divide-y divide-border">
        {allThinking.length > 0 && (
          <div className="px-3 py-2">
            <ThinkingBlock text={allThinking.join("\n\n")} />
          </div>
        )}
        {allTools.map((entry) => (
          <ToolCallCard key={entry.toolCallId} entry={entry} compact />
        ))}
      </div>
    </div>
  );
}
