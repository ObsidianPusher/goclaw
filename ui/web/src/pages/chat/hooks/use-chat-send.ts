import { useState, useCallback } from "react";
import { useTranslation } from "react-i18next";
import { useWs, useHttp } from "@/hooks/use-ws";
import { Methods } from "@/api/protocol";
import type { ChatMessage } from "@/types/chat";
import type { AttachedFile } from "@/components/chat/chat-input";
import { mediaKindFromMime } from "@/lib/file-helpers";

interface UseChatSendOptions {
  agentId: string;
  onMessageAdded: (msg: ChatMessage, sessionKey?: string) => void;
  onMessageRemoved: (messageId: string, sessionKey?: string) => void;
  onExpectRun: (requestId?: string, sessionKey?: string) => void;
  onNoRunStarted?: (requestId?: string, reason?: "injected" | "error") => void;
  onResetSkipHistory?: () => void;
}

interface MediaUploadResponse {
  path: string;
  relative_path?: string;
  download_url?: string;
  mime_type: string;
  filename: string;
}

function guessMimeType(name: string): string {
  const lower = name.toLowerCase();
  if (lower.endsWith(".png")) return "image/png";
  if (lower.endsWith(".jpg") || lower.endsWith(".jpeg")) return "image/jpeg";
  if (lower.endsWith(".gif")) return "image/gif";
  if (lower.endsWith(".webp")) return "image/webp";
  if (lower.endsWith(".svg")) return "image/svg+xml";
  if (lower.endsWith(".pdf")) return "application/pdf";
  if (lower.endsWith(".md")) return "text/markdown";
  if (lower.endsWith(".txt")) return "text/plain";
  return "application/octet-stream";
}

/**
 * Handles sending chat messages with optional file attachments.
 * Files are uploaded via HTTP first, then paths are passed to chat.send.
 */
export function useChatSend({
  agentId,
  onMessageAdded,
  onMessageRemoved,
  onExpectRun,
  onNoRunStarted,
  onResetSkipHistory,
}: UseChatSendOptions) {
  const { t } = useTranslation("chat");
  const ws = useWs();
  const http = useHttp();
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const send = useCallback(
    async (message: string, sessionKey: string, files?: AttachedFile[]) => {
      const hasMessage = message.trim().length > 0;
      const hasFiles = files && files.length > 0;
      if (!ws.isConnected) {
        setError(t("error.notConnected"));
        return;
      }
      if ((!hasMessage && !hasFiles) || !sessionKey) return;

      const trimmed = message.trim();
      setError(null);
      setSending(true);

      // Build optimistic display: show message + file names
      let displayContent = trimmed;
      const optimisticMediaItems = hasFiles
        ? files.map((f) => {
            const mimeType = f.file.type || guessMimeType(f.file.name);
            const previewPath = mimeType.startsWith("image/") ? URL.createObjectURL(f.file) : "";
            return {
              path: previewPath,
              mimeType,
              fileName: f.file.name,
              kind: mediaKindFromMime(mimeType),
            } as const;
          })
        : undefined;
      if (hasFiles) {
        const fileNames = files.map((f) => f.file.name).join(", ");
        const fileLabel = `[${fileNames}]`;
        displayContent = displayContent ? `${fileLabel}\n${displayContent}` : fileLabel;
      }

      const optimisticMessageId = crypto.randomUUID();
      onMessageAdded({
        id: optimisticMessageId,
        role: "user",
        content: displayContent,
        timestamp: Date.now(),
        mediaItems: optimisticMediaItems,
      }, sessionKey);

      let pendingRequestId: string | undefined;
      try {
        // Upload files first, then pass path+filename to chat.send
        let mediaItems: { path: string; filename: string }[] | undefined;
        if (hasFiles) {
          const uploads = await Promise.all(
            files.map((af) => {
              const fd = new FormData();
              if (!af.file) {
                throw new Error("Missing file object for attachment");
              }
              fd.append("file", af.file);
              fd.append("agentId", agentId);
              fd.append("sessionKey", sessionKey);
              fd.append("channel", "ws");
              return http.upload<MediaUploadResponse>("/v1/media/upload", fd);
            }),
          );
          mediaItems = uploads.map((u) => ({ path: u.path, filename: u.filename }));
        }

        // Expect a new run BEFORE the call — run.started event fires during ws.call,
        // not after it returns. For injected sends (agent already running), this is
        // a no-op since events are already being listened to.
        const { promise, requestId } = ws.callWithId<{ runId?: string; content?: string; injected?: boolean }>(
          Methods.CHAT_SEND,
          {
            agentId,
            sessionKey,
            message: trimmed,
            stream: true,
            ...(mediaItems && { media: mediaItems }),
          },
          600_000,
        );
        pendingRequestId = requestId;
        onExpectRun(requestId, sessionKey);
        const res = await promise;

        // If message was injected into running agent, no new run was started.
        // The running agent will naturally process the injected message.
        if (res?.injected) {
          onNoRunStarted?.(pendingRequestId, "injected");
          return;
        }
      } catch (err) {
        onNoRunStarted?.(pendingRequestId, "error");
        onMessageRemoved(optimisticMessageId, sessionKey);
        // Reset skipNextHistory flag to prevent message loss on error
        onResetSkipHistory?.();
        setError(err instanceof Error ? err.message : "Failed to send message");
      } finally {
        optimisticMediaItems?.forEach((item) => {
          if (item.path.startsWith("blob:")) {
            URL.revokeObjectURL(item.path);
          }
        });
        setSending(false);
      }
    },
    [ws, http, agentId, onMessageAdded, onMessageRemoved, onExpectRun, onNoRunStarted],
  );

  const abort = useCallback(
    async (sessionKey: string) => {
      if (!ws.isConnected || !sessionKey) return;
      try {
        await ws.call(Methods.CHAT_ABORT, { sessionKey });
      } catch {
        // ignore abort errors
      }
    },
    [ws],
  );

  return { send, abort, sending, error };
}
