import { isValidElement } from "react";

const BLOCK_ELEMENT_TAGS = new Set([
  "article",
  "blockquote",
  "code",
  "dd",
  "div",
  "dl",
  "dt",
  "figcaption",
  "figure",
  "footer",
  "h1",
  "h2",
  "h3",
  "h4",
  "h5",
  "h6",
  "header",
  "li",
  "main",
  "ol",
  "p",
  "pre",
  "section",
  "tr",
  "table",
  "tbody",
  "thead",
  "tfoot",
  "ul",
]);

const TEXT_CANDIDATE_KEYS = [
  "children",
  "label",
  "text",
  "title",
  "content",
  "name",
  "value",
] as const;

type SeenSet = WeakSet<object>;

export function serializeClipboardText(value: unknown): string {
  const text = serializeValue(value, new WeakSet());
  return text.replace(/\n{3,}/g, "\n\n").trimEnd();
}

function serializeValue(value: unknown, seen: SeenSet): string {
  if (value == null) return "";
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean" || typeof value === "bigint") {
    return String(value);
  }

  if (Array.isArray(value)) {
    if (value.every((item) => isTextLikeValue(item, seen))) {
      return value.map((item) => serializeValue(item, seen)).join("");
    }
    return safeStringify(value);
  }

  if (isValidElement(value)) {
    const type = typeof value.type === "string" ? value.type : null;
    if (type === "br") return "\n";

    const props = value.props as Record<string, unknown> | null | undefined;
    const text = props ? serializePreferredText(props, seen) : "";
    return type && BLOCK_ELEMENT_TAGS.has(type) ? appendLineBreak(text) : text;
  }

  if (typeof value === "object") {
    if (seen.has(value)) return "";
    seen.add(value);

    const text = serializePreferredText(value as Record<string, unknown>, seen);
    if (text) return text;

    return safeStringify(value);
  }

  return String(value);
}

function isTextLikeValue(value: unknown, seen: SeenSet): boolean {
  if (value == null) return true;
  if (typeof value === "string" || typeof value === "number" || typeof value === "boolean" || typeof value === "bigint") {
    return true;
  }
  if (Array.isArray(value)) return value.every((item) => isTextLikeValue(item, seen));
  if (isValidElement(value)) return true;

  if (typeof value === "object") {
    if (seen.has(value)) return true;
    const candidate = pickPreferredTextValue(value as Record<string, unknown>);
    return candidate !== undefined && isTextLikeValue(candidate, seen);
  }

  return false;
}

function serializePreferredText(record: Record<string, unknown>, seen: SeenSet): string {
  const candidate = pickPreferredTextValue(record);
  return candidate === undefined ? "" : serializeValue(candidate, seen);
}

function pickPreferredTextValue(record: Record<string, unknown>): unknown {
  for (const key of TEXT_CANDIDATE_KEYS) {
    if (!(key in record)) continue;
    const value = record[key];
    if (value == null) continue;
    if (typeof value === "string" && value.length === 0) continue;
    return value;
  }
  return undefined;
}

function appendLineBreak(text: string): string {
  if (!text) return "";
  return text.endsWith("\n") ? text : `${text}\n`;
}

function safeStringify(value: unknown): string {
  const seen = new WeakSet<object>();
  return JSON.stringify(
    value,
    (_key, current) => {
      if (!current || typeof current !== "object") return current;
      if (seen.has(current)) return "[Circular]";
      seen.add(current);
      return current;
    },
    2,
  ) ?? "";
}
