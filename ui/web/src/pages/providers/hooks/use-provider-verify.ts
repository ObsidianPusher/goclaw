import { useState, useCallback } from "react";
import { useHttp } from "@/hooks/use-ws";
import { userFriendlyError } from "@/lib/error-utils";
import { useRequestGuard } from "@/hooks/use-request-guard";

export interface VerifyResult {
  valid: boolean;
  error?: string;
  dimensions?: number;
  dimension_mismatch?: boolean; // true when output dims != 1536
}

export function useProviderVerify() {
  const http = useHttp();
  const verifyGuard = useRequestGuard();
  const embeddingGuard = useRequestGuard();
  const [verifying, setVerifying] = useState(false);
  const [result, setResult] = useState<VerifyResult | null>(null);

  const verify = useCallback(
    async (providerId: string, model: string) => {
      const requestId = verifyGuard.begin();
      setVerifying(true);
      setResult(null);
      try {
        const res = await http.post<VerifyResult>(
          `/v1/providers/${providerId}/verify`,
          { model },
        );
        if (verifyGuard.isCurrent(requestId)) {
          setResult(res);
        }
        return res;
      } catch (err) {
        const r: VerifyResult = {
          valid: false,
          error: userFriendlyError(err),
        };
        if (verifyGuard.isCurrent(requestId)) {
          setResult(r);
        }
        return r;
      } finally {
        if (verifyGuard.isCurrent(requestId)) {
          setVerifying(false);
        }
      }
    },
    [http, verifyGuard],
  );

  const reset = useCallback(() => setResult(null), []);

  // Verify embedding model
  const [embVerifying, setEmbVerifying] = useState(false);
  const [embResult, setEmbResult] = useState<VerifyResult | null>(null);

  const verifyEmbedding = useCallback(
    async (providerId: string, model?: string, dimensions?: number) => {
      const requestId = embeddingGuard.begin();
      setEmbVerifying(true);
      setEmbResult(null);
      try {
        const body: Record<string, unknown> = {};
        if (model) body.model = model;
        if (dimensions && dimensions > 0) body.dimensions = dimensions;
        const res = await http.post<VerifyResult>(
          `/v1/providers/${providerId}/verify-embedding`,
          body,
        );
        if (embeddingGuard.isCurrent(requestId)) {
          setEmbResult(res);
        }
        return res;
      } catch (err) {
        const r: VerifyResult = {
          valid: false,
          error: userFriendlyError(err),
        };
        if (embeddingGuard.isCurrent(requestId)) {
          setEmbResult(r);
        }
        return r;
      } finally {
        if (embeddingGuard.isCurrent(requestId)) {
          setEmbVerifying(false);
        }
      }
    },
    [embeddingGuard, http],
  );

  const resetEmb = useCallback(() => setEmbResult(null), []);

  return { verify, verifying, result, reset, verifyEmbedding, embVerifying, embResult, resetEmb };
}
