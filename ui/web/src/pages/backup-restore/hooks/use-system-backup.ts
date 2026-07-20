import { useState, useCallback, useEffect } from "react";
import { useHttp } from "@/hooks/use-ws";
import { toast } from "@/stores/use-toast-store";
import { useSseProgress, type UseSseProgressReturn } from "@/hooks/use-sse-progress";

export interface UseSystemBackupReturn extends UseSseProgressReturn {
  startBackup: () => void;
  downloadReady: boolean;
  download: () => void;
  backupToken: string | null;
  outputDir: string;
  files: BackupArchiveInfo[];
  refreshFiles: () => Promise<void>;
}

export interface BackupArchiveInfo {
  file_name: string;
  size_bytes: number;
  modified_at: string;
  created_at?: string;
  created_by?: string;
  schema_version?: number;
}

/**
 * System backup hook. Uses SSE for progress tracking.
 * Backend POST /v1/system/backup uses decodeJSONOptional which silently
 * defaults to include everything (exclude_db=false, exclude_files=false)
 * when body is not JSON. We send empty FormData which triggers these defaults.
 */
export function useSystemBackup(): UseSystemBackupReturn {
  const http = useHttp();
  const [downloadUrl, setDownloadUrl] = useState<string | null>(null);
  const [downloadName, setDownloadName] = useState("");
  const [backupToken, setBackupToken] = useState<string | null>(null);
  const [files, setFiles] = useState<BackupArchiveInfo[]>([]);
  const [outputDir, setOutputDir] = useState("");

  const authHeaders = useCallback(() => http.getAuthHeaders(), [http]);
  const sse = useSseProgress(authHeaders);

  const refreshFiles = useCallback(async () => {
    const res = await http.get<{ files: BackupArchiveInfo[]; output_dir: string }>("/v1/system/backup/files");
    setFiles(res.files ?? []);
    setOutputDir(res.output_dir ?? "");
  }, [http]);

  useEffect(() => {
    if (sse.result?.download_url && !downloadUrl) {
      setDownloadUrl(sse.result.download_url as string);
      setDownloadName((sse.result.file_name as string) ?? "backup.tar.gz");
      const parts = (sse.result.download_url as string).split("/");
      setBackupToken(parts[parts.length - 1] ?? null);
    }
  }, [sse.result, downloadUrl]);

  useEffect(() => {
    void refreshFiles();
  }, [refreshFiles]);

  const startBackup = useCallback(() => {
    setDownloadUrl(null);
    setDownloadName("");
    setBackupToken(null);
    const url = `${window.location.origin}/v1/system/backup?stream=true`;
    sse.startPost(url, new FormData());
  }, [sse]);

  const download = useCallback(async () => {
    if (!downloadUrl) return;
    try {
      const blob = await http.downloadBlob(downloadUrl);
      const a = document.createElement("a");
      a.href = URL.createObjectURL(blob);
      a.download = downloadName;
      a.click();
      URL.revokeObjectURL(a.href);
    } catch {
      toast.error("Download failed");
    }
  }, [downloadUrl, downloadName, http]);

  return { ...sse, startBackup, downloadReady: !!downloadUrl, download, backupToken, outputDir, files, refreshFiles };
}
