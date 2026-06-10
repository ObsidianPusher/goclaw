import { useState, useRef, useCallback, useLayoutEffect, useEffect, useMemo, type KeyboardEvent, type ClipboardEvent, type DragEvent } from "react";
import { useTranslation } from "react-i18next";
import { Send, Square, Paperclip, X, Mic, ImageIcon, FileText, Music, Film, FileCode2, File as FileIcon } from "lucide-react";
import { useVoiceRecorder } from "@/hooks/use-voice-recorder";
import { useIsTablet } from "@/hooks/use-media-query";
import { formatSize, mediaKindFromMime } from "@/lib/file-helpers";

export interface AttachedFile {
  file: File;
  /** Server path after upload, set during send */
  serverPath?: string;
}

function attachmentIcon(file: File) {
  const kind = mediaKindFromMime(file.type || "application/octet-stream");
  switch (kind) {
    case "image":
      return <ImageIcon className="h-4 w-4" />;
    case "audio":
      return <Music className="h-4 w-4" />;
    case "video":
      return <Film className="h-4 w-4" />;
    case "code":
      return <FileCode2 className="h-4 w-4" />;
    case "document":
      return isTextLike(file) ? <FileText className="h-4 w-4" /> : <FileIcon className="h-4 w-4" />;
    default:
      return <FileIcon className="h-4 w-4" />;
  }
}

function isImage(file: File): boolean {
  return (file.type || "").startsWith("image/");
}

function isTextLike(file: File): boolean {
  return file.type.startsWith("text/") || /\.(md|txt|json|yaml|yml|toml|xml|csv|log)$/i.test(file.name);
}

interface ChatInputProps {
  onSend: (message: string, files?: AttachedFile[]) => void;
  onAbort: () => void;
  /** True when main agent or team tasks are active — controls stop button, file attach */
  isBusy: boolean;
  disabled?: boolean;
  files: AttachedFile[];
  onFilesChange: (files: AttachedFile[]) => void;
  draftMessage?: string;
  onDraftConsumed?: () => void;
  onDraftChange?: (value: string) => void;
}

export function ChatInput({
  onSend,
  onAbort,
  isBusy,
  disabled,
  files,
  onFilesChange,
  draftMessage,
  onDraftConsumed,
  onDraftChange,
}: ChatInputProps) {
  const { t } = useTranslation("common");
  const isMobile = useIsTablet();
  const [value, setValue] = useState("");
  const filesRef = useRef(files);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const voiceRecorder = useVoiceRecorder();
  const composingRef = useRef(false);
  const imagePreviews = useMemo(() => files.map((af) => (
    isImage(af.file) ? URL.createObjectURL(af.file) : null
  )), [files]);

  useEffect(() => {
    filesRef.current = files;
  }, [files]);

  useEffect(() => {
    return () => {
      imagePreviews.forEach((src) => {
        if (src) URL.revokeObjectURL(src);
      });
    };
  }, [imagePreviews]);

  useEffect(() => {
    if (draftMessage === undefined) return;
    setValue(draftMessage);
    onDraftConsumed?.();
  }, [draftMessage, onDraftConsumed]);

  const formatDuration = (seconds: number) => {
    const mins = Math.floor(seconds / 60);
    const secs = seconds % 60;
    return `${mins}:${secs.toString().padStart(2, "0")}`;
  };

  const handleVoiceToggle = useCallback(async () => {
    if (voiceRecorder.isRecording) {
      const blob = await voiceRecorder.stopRecording();
      if (blob) {
        const file = new File([blob], `voice-${Date.now()}.webm`, { type: blob.type });
        onFilesChange([...filesRef.current, { file }]);
      }
    } else {
      await voiceRecorder.startRecording();
    }
  }, [voiceRecorder, onFilesChange]);

  const handleCancelRecording = useCallback(() => {
    voiceRecorder.cancelRecording();
  }, [voiceRecorder]);

  const handleSend = useCallback(() => {
    const currentFiles = filesRef.current;
    if ((!value.trim() && currentFiles.length === 0) || disabled) return;
    onSend(value, currentFiles.length > 0 ? currentFiles : undefined);
    setValue("");
    onFilesChange([]);
    if (textareaRef.current) {
      textareaRef.current.style.height = "auto";
    }
  }, [value, onSend, onFilesChange, disabled]);

  const handleKeyDown = useCallback(
    (e: KeyboardEvent<HTMLTextAreaElement>) => {
      const nativeEvent = e.nativeEvent as KeyboardEvent<HTMLTextAreaElement>["nativeEvent"] & {
        isComposing?: boolean;
        keyCode?: number;
      };
      const isComposing = composingRef.current || nativeEvent.isComposing || nativeEvent.keyCode === 229;
      if (e.key === "Enter" && !e.shiftKey && !isComposing) {
        e.preventDefault();
        handleSend();
      }
    },
    [handleSend],
  );

  const handleInput = useCallback(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = Math.min(el.scrollHeight, 200) + "px";
  }, []);

  // Sync textarea height on mount and whenever value changes externally (e.g. after send).
  // Prevents browser's default rows=1 height from leaving a gap above the icons.
  useLayoutEffect(() => {
    handleInput();
  }, [value, handleInput]);

  const handleFileChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
    const selected = Array.from(e.currentTarget.files ?? []);
    if (selected.length === 0) return;
    const newFiles: AttachedFile[] = selected.map((f) => ({ file: f }));
    onFilesChange([...filesRef.current, ...newFiles]);
    e.currentTarget.value = "";
  }, [onFilesChange]);

  const removeFile = useCallback((index: number) => {
    onFilesChange(filesRef.current.filter((_, i) => i !== index));
  }, [onFilesChange]);

  const handleClipboardPaste = useCallback((e: ClipboardEvent<HTMLTextAreaElement>) => {
    const clipboardFiles = Array.from(e.clipboardData.files ?? []);
    const itemFiles: File[] = [];
    for (const item of Array.from(e.clipboardData.items ?? [])) {
      if (item.kind !== "file") continue;
      const file = item.getAsFile();
      if (file) itemFiles.push(file);
    }
    const pastedFiles = clipboardFiles.length > 0 ? clipboardFiles : itemFiles;
    if (pastedFiles.length > 0) {
      e.preventDefault();
      onFilesChange([...filesRef.current, ...pastedFiles.map((file) => ({ file }))]);
      return;
    }
  }, [onFilesChange]);

  const handlePaste = useCallback((e: ClipboardEvent<HTMLTextAreaElement>) => {
    handleClipboardPaste(e);
  }, [handleClipboardPaste]);

  const handleDrop = useCallback((e: DragEvent<HTMLTextAreaElement>) => {
    const dropped = Array.from(e.dataTransfer.files ?? []);
    if (dropped.length === 0) return;
    e.preventDefault();
    onFilesChange([...filesRef.current, ...dropped.map((file) => ({ file }))]);
  }, [onFilesChange]);

  const hasContent = value.trim().length > 0 || files.length > 0;
  const placeholder = isMobile ? t("sendMessageMobile") : t("sendMessage");

  return (
    <div
      className="safe-bottom shrink-0 border-t border-border/70 bg-background/94 px-2.5 py-2.5 backdrop-blur-xl supports-[backdrop-filter]:bg-background/88 sm:px-4 sm:py-4 lg:bg-background/96"
      style={{ paddingBottom: "calc(0.75rem + env(safe-area-inset-bottom))" }}
    >
      <input
        ref={fileInputRef}
        id="chat-attach-input"
        type="file"
        multiple
        onChange={handleFileChange}
        onClick={(e) => {
          e.currentTarget.value = "";
        }}
        className="hidden"
      />

      <div className="mx-auto w-full max-w-5xl">
        {files.length > 0 && (
          <div className="mb-3 grid grid-cols-1 gap-2 sm:grid-cols-2 xl:grid-cols-3">
            {files.map((af, i) => (
              <div
                key={`${af.file.name}-${i}`}
                className="group flex min-w-0 items-center gap-3 rounded-2xl border border-border/70 bg-card/94 px-3 py-2.5 shadow-[0_10px_24px_-18px_rgba(15,23,42,0.3)]"
              >
                <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-muted/55 text-muted-foreground ring-1 ring-border/50">
                  {attachmentIcon(af.file)}
                </div>
                <div className="min-w-0 flex-1">
                  <div className="truncate text-sm font-medium">{af.file.name}</div>
                  <div className="mt-0.5 flex items-center gap-2 text-[11px] text-muted-foreground">
                    <span>{formatSize(af.file.size)}</span>
                    <span className="rounded-full bg-muted/70 px-1.5 py-0.5 uppercase tracking-wide">
                      {mediaKindFromMime(af.file.type || "application/octet-stream")}
                    </span>
                  </div>
                </div>
                {isImage(af.file) && (
                  <div className="hidden h-12 w-12 overflow-hidden rounded-xl border border-border/60 bg-muted/40 sm:block">
                    <img
                      src={imagePreviews[i] ?? ""}
                      alt={af.file.name}
                      className="h-full w-full object-cover"
                    />
                  </div>
                )}
                <button
                  type="button"
                  onClick={() => removeFile(i)}
                  className="shrink-0 rounded-full p-1 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
                >
                  <X className="h-3 w-3" />
                </button>
              </div>
            ))}
          </div>
        )}

        <div className="rounded-[1.35rem] border border-border/70 bg-card/96 p-1.5 shadow-[0_16px_48px_-28px_rgba(0,0,0,0.45)] backdrop-blur-sm transition-colors focus-within:border-primary/40 focus-within:ring-2 focus-within:ring-primary/15 sm:rounded-[1.6rem] sm:p-2 lg:rounded-[1.75rem] lg:px-2.5 lg:py-2.5">
          <div className="flex min-w-0 items-end gap-1.5 lg:gap-2">
            {/* Attach button inside input */}
            <label
              htmlFor="chat-attach-input"
              className={[
                "flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl text-muted-foreground transition-colors hover:bg-accent hover:text-foreground",
                disabled || isBusy || voiceRecorder.isRecording ? "pointer-events-none cursor-not-allowed opacity-40" : "cursor-pointer",
              ].join(" ")}
              title={t("attachFile")}
            >
              <Paperclip className="h-4.5 w-4.5" />
            </label>

            {/* Voice record button - hidden when recording */}
            {!voiceRecorder.isRecording && (
              <button
                type="button"
                onClick={handleVoiceToggle}
                disabled={disabled || isBusy}
                title={t("recordVoice")}
                className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl text-muted-foreground transition-colors hover:bg-accent hover:text-foreground disabled:cursor-not-allowed disabled:opacity-40"
              >
                <Mic className="h-4.5 w-4.5" />
              </button>
            )}

            {/* Textarea or Recording indicator */}
              {voiceRecorder.isRecording ? (
              <div className="flex min-w-0 flex-1 items-center gap-3 rounded-2xl bg-muted/45 px-3 py-3">
                {/* Waveform animation */}
                <div className="flex items-center gap-0.5">
                  {[...Array(5)].map((_, i) => (
                    <span
                      key={i}
                      className="w-1 rounded-full bg-destructive animate-pulse"
                      style={{
                        height: `${12 + Math.sin(i * 0.8) * 8}px`,
                        animationDelay: `${i * 0.1}s`,
                      }}
                    />
                  ))}
                </div>
                <span className="text-sm font-medium tabular-nums">
                  {formatDuration(voiceRecorder.duration)}
                </span>
              </div>
              ) : (
              <textarea
                ref={textareaRef}
                value={value}
                onChange={(e) => {
                  setValue(e.target.value);
                  onDraftChange?.(e.target.value);
                }}
                onKeyDown={handleKeyDown}
                onCompositionStart={() => {
                  composingRef.current = true;
                }}
                onCompositionEnd={() => {
                  // Wait until the composition is fully committed before allowing Enter to send.
                  composingRef.current = false;
                }}
                onInput={handleInput}
                onPaste={handlePaste}
                onDrop={handleDrop}
                placeholder={placeholder}
                disabled={disabled}
                rows={1}
                className="min-h-12 min-w-0 w-full max-h-[200px] flex-1 resize-none rounded-2xl bg-muted/32 px-3 py-3 text-[15px] leading-6 placeholder:text-muted-foreground focus:outline-none disabled:opacity-50 md:min-h-11 lg:px-4"
              />
            )}

            {/* Send / Stop / Recording buttons */}
            <div className="flex shrink-0 items-center gap-1">
              {voiceRecorder.isRecording ? (
                <>
                  <button
                    type="button"
                    onClick={handleCancelRecording}
                    title={t("cancelRecording")}
                    className="flex h-11 w-11 items-center justify-center rounded-2xl text-muted-foreground transition-colors hover:bg-destructive/10 hover:text-destructive"
                  >
                    <X className="h-4 w-4" />
                  </button>
                  <button
                    type="button"
                    onClick={handleVoiceToggle}
                    title={t("stopRecording")}
                    className="flex h-11 w-11 items-center justify-center rounded-2xl bg-destructive text-destructive-foreground transition-colors hover:bg-destructive/90"
                  >
                    <Square className="h-3.5 w-3.5" />
                  </button>
                </>
              ) : isBusy ? (
                <>
                  <button
                    type="button"
                    onClick={handleSend}
                    disabled={!value.trim() || disabled}
                    title={t("sendFollowUp")}
                    className="flex h-11 w-11 items-center justify-center rounded-2xl bg-primary text-primary-foreground transition-colors hover:bg-primary/90 disabled:cursor-not-allowed disabled:opacity-30"
                  >
                    <Send className="h-4 w-4" />
                  </button>
                  <button
                    type="button"
                    onClick={onAbort}
                    title={t("stopGeneration")}
                    className="flex h-11 w-11 items-center justify-center rounded-2xl bg-destructive text-destructive-foreground transition-colors hover:bg-destructive/90"
                  >
                    <Square className="h-3.5 w-3.5" />
                  </button>
                </>
              ) : (
                <button
                  type="button"
                  onClick={handleSend}
                  disabled={!hasContent || disabled}
                  title={t("sendMessageTitle")}
                  className="flex h-11 w-11 items-center justify-center rounded-2xl bg-primary text-primary-foreground transition-colors hover:bg-primary/90 disabled:cursor-not-allowed disabled:opacity-30"
                >
                  <Send className="h-4 w-4" />
                </button>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
