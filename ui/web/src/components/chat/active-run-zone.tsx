import { memo } from "react";
import { Bot } from "lucide-react";
import { ActivityIndicator } from "./activity-indicator";
import { BlockReplyBubble } from "./block-reply-bubble";
import { ThinkingBlock } from "./thinking-block";
import { StreamingText } from "./streaming-text";
import { ToolCallCard } from "./tool-call-card";
import type { RunActivity, ChatMessage, ToolStreamEntry } from "@/types/chat";

interface ActiveRunZoneProps {
  isRunning: boolean;
  activity: RunActivity | null;
  thinkingText: string | null;
  streamText: string | null;
  blockReplies: ChatMessage[];
  toolStream: ToolStreamEntry[];
}

export const ActiveRunZone = memo(function ActiveRunZone({
  isRunning,
  activity,
  thinkingText,
  streamText,
  blockReplies,
  toolStream,
}: ActiveRunZoneProps) {
  const hasContent =
    blockReplies.length > 0 ||
    thinkingText !== null ||
    streamText !== null ||
    toolStream.length > 0;

  if (!isRunning && !hasContent) return null;

  return (
    <div className="flex items-start gap-3">
      <div className="mt-1 flex h-8 w-8 shrink-0 items-center justify-center rounded-full border bg-background">
        <Bot className="h-4 w-4" />
      </div>

      <div className="flex-1 min-w-0 space-y-3">
        {blockReplies.map((msg, i) => (
          <BlockReplyBubble key={msg.timestamp ?? i} message={msg} />
        ))}

        {/* Streaming text: wrap in bubble matching MessageBubble's assistant style */}
        {(thinkingText !== null || streamText !== null) && (
          <div className="min-w-0 max-w-[min(100%,72rem)] rounded-2xl border bg-card px-4 py-3 text-card-foreground shadow-sm lg:px-5 lg:py-4">
            {thinkingText !== null && (
              <div className={streamText !== null ? "mb-3" : ""}>
                <ThinkingBlock text={thinkingText} isStreaming={isRunning && streamText === null} />
              </div>
            )}
            {streamText !== null && <StreamingText text={streamText} />}
          </div>
        )}

        {toolStream.length > 0 && (
          <div className="min-w-0 max-w-[min(100%,72rem)] overflow-hidden rounded-2xl border border-border/55 bg-card px-1 shadow-sm lg:px-1.5">
            {toolStream.map((entry) => (
              <ToolCallCard
                key={entry.toolCallId || `${entry.runId}:${entry.name}:${entry.startedAt}`}
                entry={entry}
                compact
              />
            ))}
          </div>
        )}

        {(isRunning || activity?.phase === "leader_processing") && (
          <ActivityIndicator activity={activity} isRunning={isRunning} />
        )}
      </div>
    </div>
  );
});
