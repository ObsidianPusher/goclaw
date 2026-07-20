import { useCallback, useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useHttp } from "@/hooks/use-ws";
import { useSseProgress, type UseSseProgressReturn } from "@/hooks/use-sse-progress";

export interface RestoreResult {
  manifest_version: number;
  schema_version: number;
  database_restored: boolean;
  files_extracted: number;
  bytes_extracted: number;
  warnings: string[];
  dry_run: boolean;
}

export interface UseSystemRestoreReturn extends UseSseProgressReturn {
  startRestore: (opts?: { fileName?: string; skipDb?: boolean; skipFiles?: boolean; dryRun?: boolean }) => void;
  files: RestoreArchiveInfo[];
  outputDir: string;
  refreshFiles: () => Promise<void>;
}

export interface RestoreArchiveInfo {
  file_name: string;
  size_bytes: number;
  modified_at: string;
  created_at?: string;
  created_by?: string;
  schema_version?: number;
}

export function useSystemRestore(): UseSystemRestoreReturn {
  const http = useHttp();
  const authHeaders = useCallback(() => http.getAuthHeaders(), [http]);
  const sse = useSseProgress(authHeaders);
  const [files, setFiles] = useState<RestoreArchiveInfo[]>([]);
  const [outputDir, setOutputDir] = useState("");

  const filesQuery = useQuery({
    queryKey: ["system-restore-files"],
    queryFn: () => http.get<{ files: RestoreArchiveInfo[]; output_dir: string }>("/v1/system/restore/files"),
    staleTime: 30_000,
  });

  useEffect(() => {
    if (filesQuery.data) {
      setFiles(filesQuery.data.files ?? []);
      setOutputDir(filesQuery.data.output_dir ?? "");
    }
  }, [filesQuery.data]);

  const refreshFiles = useCallback(async () => {
    const data = await filesQuery.refetch();
    if (data.data) {
      setFiles(data.data.files ?? []);
      setOutputDir(data.data.output_dir ?? "");
    }
  }, [filesQuery]);

  const startRestore = useCallback(
    (opts?: { fileName?: string; skipDb?: boolean; skipFiles?: boolean; dryRun?: boolean }) => {
      const params = new URLSearchParams({ stream: "true" });
      if (opts?.fileName) params.set("file", opts.fileName);
      if (opts?.skipDb) params.set("skip_db", "true");
      if (opts?.skipFiles) params.set("skip_files", "true");
      if (opts?.dryRun) params.set("dry_run", "true");

      const url = `${window.location.origin}/v1/system/restore?${params}`;
      sse.startGet(url);
    },
    [sse],
  );

  return { ...sse, startRestore, files, outputDir, refreshFiles };
}
