const THINK_BLOCK_RE = /<think\b[^>]*>[\s\S]*?<\/think>/gi;
const THINK_TAG_RE = /<\/?think\b[^>]*>/gi;
const TOOL_TRACE_START_RE = /^(web_search|web_fetch|search_query|image_query|open|click|find|screenshot|finance|weather|sports|time)\s*$/im;
const TOOL_TRACE_BLOCK_RE = /(?:^|\n)\s*(?:思考中(?:\.\.\.)?\s*\n+)?(?:web_search|web_fetch|search_query|image_query|open|click|find|screenshot|finance|weather|sports|time)\s*\n[\s\S]*?\n\s*完成\s*(?=\n|$)/gi;
const LEADING_META_LINES_RE = /^(?:(?:\s*(?:思考中(?:\.\.\.)?|完成|复制|\d{1,2}:\d{2})\s*)\n)+/i;

export function sanitizeDisplayContent(content: string, role: string, mediaBasenames: string[] = []): string {
  let cleaned = role === "assistant" ? stripAssistantProcessLeakage(content) : content;
  if (mediaBasenames.length > 0) {
    cleaned = stripAttachmentHeader(cleaned, mediaBasenames);
    cleaned = stripGalleryDuplicates(cleaned, mediaBasenames);
  }
  return cleaned;
}

export function stripAssistantProcessLeakage(content: string): string {
  if (!content.trim()) return content;

  let cleaned = content.replace(THINK_BLOCK_RE, "\n").replace(THINK_TAG_RE, "\n");
  cleaned = cleaned.replace(TOOL_TRACE_BLOCK_RE, "\n");
  cleaned = cleaned.replace(LEADING_META_LINES_RE, "");

  const lines = cleaned.split("\n");
  while (lines.length > 0) {
    const first = lines[0]?.trim() ?? "";
    if (!first) {
      lines.shift();
      continue;
    }
    if (TOOL_TRACE_START_RE.test(first) || first === "思考中" || first === "思考中..." || first === "完成" || first === "复制") {
      lines.shift();
      continue;
    }
    if (/^\d{1,2}:\d{2}$/.test(first)) {
      lines.shift();
      continue;
    }
    break;
  }

  return lines.join("\n").trimStart();
}

function stripAttachmentHeader(content: string, basenames: string[]): string {
  const lines = content.split("\n");
  if (lines.length === 0) return content;
  const first = lines[0]?.trim() ?? "";
  if (!first.startsWith("[") || !first.endsWith("]")) return content;
  const label = first.slice(1, -1);
  const names = label.split(",").map((item) => item.trim()).filter(Boolean);
  if (names.length === 0) return content;
  const baseSet = new Set(basenames);
  const allMatch = names.every((name) => baseSet.has(name));
  if (!allMatch) return content;
  return lines.slice(1).join("\n").trimStart();
}

function stripGalleryDuplicates(content: string, basenames: string[]): string {
  if (!basenames.length) return content;
  const baseSet = new Set(basenames);
  return content
    .split("\n")
    .filter((line) => {
      const trimmed = line.trim();
      if (!(trimmed.startsWith("![") || trimmed.startsWith("[")) || !trimmed.includes("](/") || !trimmed.endsWith(")")) {
        return true;
      }
      const match = trimmed.match(/\]\(([^)]+)\)/);
      if (!match?.[1]) return true;
      const url = match[1].split("?")[0] ?? "";
      const base = url.split("/").pop() ?? "";
      return !baseSet.has(base);
    })
    .join("\n");
}
