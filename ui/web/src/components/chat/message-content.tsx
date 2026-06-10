import { RichContent } from "./rich-content";
import { sanitizeDisplayContent } from "@/lib/chat-content";

interface MessageContentProps {
  content: string;
  role: string;
  /** Basenames of media files rendered separately by MediaGallery — strip from markdown. */
  mediaBasenames?: string[];
}

export function MessageContent({ content, role, mediaBasenames }: MessageContentProps) {
  return <RichContent content={sanitizeDisplayContent(content, role, mediaBasenames)} role={role} />;
}
