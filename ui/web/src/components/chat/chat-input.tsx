import { useState, useRef, useCallback, useLayoutEffect, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { Send, Square, Paperclip, X, Mic } from "lucide-react";
import { useVoiceRecorder } from "@/hooks/use-voice-recorder";
import { useIsTablet } from "@/hooks/use-media-query";

export interface AttachedFile {
  file: File;
  /** Server path after upload, set during send */
  serverPath?: string;
}

interface ChatInputProps {
  onSend: (message: string, files?: AttachedFile[]) => void;
  onAbort: () => void;
  /** True when main agent or team tasks are active — controls stop button, file attach */
  isBusy: boolean;
  disabled?: boolean;
  files: AttachedFile[];
  onFilesChange: (files: AttachedFile[]) => void;
}

export function ChatInput({
  onSend,
  onAbort,
  isBusy,
  disabled,
  files,
  onFilesChange,
}: ChatInputProps) {
  const { t } = useTranslation("common");
  const isMobile = useIsTablet();
  const [value, setValue] = useState("");
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const voiceRecorder = useVoiceRecorder();
  const composingRef = useRef(false);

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
        onFilesChange([...files, { file }]);
      }
    } else {
      await voiceRecorder.startRecording();
    }
  }, [voiceRecorder, files, onFilesChange]);

  const handleCancelRecording = useCallback(() => {
    voiceRecorder.cancelRecording();
  }, [voiceRecorder]);

  const handleSend = useCallback(() => {
    if ((!value.trim() && files.length === 0) || disabled) return;
    onSend(value, files.length > 0 ? files : undefined);
    setValue("");
    onFilesChange([]);
    if (textareaRef.current) {
      textareaRef.current.style.height = "auto";
    }
  }, [value, files, onSend, onFilesChange, disabled]);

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

  const handleFileSelect = useCallback(() => {
    fileInputRef.current?.click();
  }, []);

  const handleFileChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
    const selected = e.target.files;
    if (!selected) return;
    const newFiles: AttachedFile[] = Array.from(selected).map((f) => ({ file: f }));
    onFilesChange([...files, ...newFiles]);
    e.target.value = "";
  }, [files, onFilesChange]);

  const removeFile = useCallback((index: number) => {
    onFilesChange(files.filter((_, i) => i !== index));
  }, [files, onFilesChange]);

  const hasContent = value.trim().length > 0 || files.length > 0;
  const placeholder = isMobile ? t("sendMessageMobile") : t("sendMessage");

  return (
    <div
      className="safe-bottom shrink-0 border-t border-border/70 bg-background/94 px-2.5 py-2.5 backdrop-blur-xl supports-[backdrop-filter]:bg-background/88 sm:px-4 sm:py-4 lg:bg-background/96"
      style={{ paddingBottom: "calc(0.75rem + env(safe-area-inset-bottom))" }}
    >
      <input
        ref={fileInputRef}
        type="file"
        multiple
        onChange={handleFileChange}
        className="hidden"
      />

      <div className="mx-auto w-full max-w-5xl">
        {files.length > 0 && (
          <div className="mb-3 flex flex-wrap gap-2">
            {files.map((af, i) => (
              <span
                key={`${af.file.name}-${i}`}
                className="inline-flex max-w-full items-center gap-2 rounded-full border border-border/70 bg-card/92 px-3 py-1.5 text-xs shadow-sm"
              >
                <span className="max-w-[220px] truncate">{af.file.name}</span>
                <button
                  type="button"
                  onClick={() => removeFile(i)}
                  className="rounded-full p-0.5 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
                >
                  <X className="h-3 w-3" />
                </button>
              </span>
            ))}
          </div>
        )}

        <div className="rounded-[1.35rem] border border-border/70 bg-card/96 p-1.5 shadow-[0_16px_48px_-28px_rgba(0,0,0,0.45)] backdrop-blur-sm transition-colors focus-within:border-primary/40 focus-within:ring-2 focus-within:ring-primary/15 sm:rounded-[1.6rem] sm:p-2 lg:rounded-[1.75rem] lg:px-2.5 lg:py-2.5">
          <div className="flex min-w-0 items-end gap-1.5 lg:gap-2">
            {/* Attach button inside input */}
            <button
              type="button"
              onClick={handleFileSelect}
              disabled={disabled || isBusy || voiceRecorder.isRecording}
              title={t("attachFile")}
              className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl text-muted-foreground transition-colors hover:bg-accent hover:text-foreground disabled:cursor-not-allowed disabled:opacity-40"
            >
              <Paperclip className="h-4.5 w-4.5" />
            </button>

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
                onChange={(e) => setValue(e.target.value)}
                onKeyDown={handleKeyDown}
                onCompositionStart={() => {
                  composingRef.current = true;
                }}
                onCompositionEnd={() => {
                  // Wait until the composition is fully committed before allowing Enter to send.
                  composingRef.current = false;
                }}
                onInput={handleInput}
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
