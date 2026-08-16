import { useState, useRef, useEffect, useCallback } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useTranslation } from "react-i18next";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Methods, PROTOCOL_VERSION } from "@/api/protocol";
import { generateId } from "@/lib/utils";
import { pairingFormSchema, type PairingFormData } from "@/schemas/login.schema";
import { HttpClient } from "@/api/http-client";
import { ApiError } from "@/api/errors";

type PairingStatus = "idle" | "connecting" | "pending" | "approved";

interface PairingFormProps {
  onApproved: (senderID: string, userId: string) => void;
}

export function PairingForm({ onApproved }: PairingFormProps) {
  const { t } = useTranslation("login");
  const [code, setCode] = useState<string | null>(null);
  const senderIDRef = useRef<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState<PairingStatus>("idle");

  const pollRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const transportIdRef = useRef(generateId());
  const httpRef = useRef(new HttpClient("", () => "", () => "", () => ""));

  const { register, handleSubmit, watch } = useForm<PairingFormData>({
    resolver: zodResolver(pairingFormSchema),
    defaultValues: { userId: "" },
  });

  const userId = watch("userId");

  useEffect(() => {
    return () => {
      if (pollRef.current) clearTimeout(pollRef.current);
    };
  }, []);

  const handleApproved = useCallback(
    (sid: string) => {
      setStatus("approved");
      if (pollRef.current) clearTimeout(pollRef.current);
      onApproved(sid, userId.trim());
    },
    [userId, onApproved],
  );

  const requestRPC = useCallback(
    async <T,>(method: string, params?: Record<string, unknown>): Promise<T> => {
      return httpRef.current.postWithHeaders<T>(
        "/v1/rpc",
        { method, params },
        { "X-GoClaw-Transport-Id": transportIdRef.current },
      );
    },
    [],
  );

  const onValid = async (data: PairingFormData) => {
    setError(null);
    setStatus("connecting");
    try {
      const payload = await requestRPC<Record<string, unknown>>(Methods.CONNECT, {
        user_id: data.userId.trim(),
        protocolVersion: PROTOCOL_VERSION,
      });

      if (
        payload.status === "pending_pairing" &&
        payload.pairing_code &&
        payload.sender_id
      ) {
        setCode(payload.pairing_code as string);
        const sid = payload.sender_id as string;
        senderIDRef.current = sid;
        setStatus("pending");
        startPolling(sid);
        return;
      }

      if (payload.status === "approved" && senderIDRef.current) {
        handleApproved(senderIDRef.current);
        return;
      }

      setError(t("pairing.errorCannotConnect"));
      setStatus("idle");
    } catch (error) {
      setError(error instanceof ApiError ? error.message : t("pairing.errorCannotConnect"));
      setStatus("idle");
    }
  };

  function startPolling(sid: string) {
    const poll = async () => {
      try {
        const payload = await requestRPC<Record<string, unknown>>(Methods.BROWSER_PAIRING_STATUS, {
          sender_id: sid,
        });
        if (payload.status === "approved") {
          handleApproved(sid);
          return;
        }
        if (payload.status === "expired") {
          setError(t("pairing.errorConnectionLost"));
          setStatus("idle");
          setCode(null);
          return;
        }
      } catch {
        setError(t("pairing.errorConnectionLost"));
        setStatus("idle");
        setCode(null);
        return;
      }
      pollRef.current = setTimeout(poll, 3000);
    };
    pollRef.current = setTimeout(poll, 3000);
  }

  function handleCancel() {
    if (pollRef.current) clearTimeout(pollRef.current);
    setCode(null);
    senderIDRef.current = null;
    setStatus("idle");
  }

  // Waiting for admin approval
  if (code && status === "pending") {
    return <PairingCodeDisplay code={code} onCancel={handleCancel} />;
  }

  // Approved
  if (status === "approved") {
    return (
      <p className="text-center text-sm text-green-600">
        {t("pairing.approved")}
      </p>
    );
  }

  // Request form
  return (
    <form onSubmit={handleSubmit(onValid)} className="space-y-4">
      {error && (
        <p className="text-center text-sm text-destructive">{error}</p>
      )}

      <div className="space-y-2">
        <Label htmlFor="pairingUserId" className="text-sm font-medium">
          {t("pairing.userId")}
        </Label>
        <Input
          id="pairingUserId"
          type="text"
          {...register("userId")}
          placeholder={t("pairing.userIdPlaceholder")}
          className="text-base md:text-sm"
          autoFocus
        />
      </div>

      <p className="text-xs text-muted-foreground">
        {t("pairing.noTokenNeeded")}
      </p>

      <button
        type="submit"
        disabled={status === "connecting"}
        className="inline-flex h-9 w-full items-center justify-center rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground shadow transition-colors hover:bg-primary/90 disabled:pointer-events-none disabled:opacity-50"
      >
        {status === "connecting" ? t("pairing.connecting") : t("pairing.requestAccess")}
      </button>
    </form>
  );
}

function PairingCodeDisplay({
  code,
  onCancel,
}: {
  code: string;
  onCancel: () => void;
}) {
  const { t } = useTranslation("login");
  return (
    <div className="space-y-4">
      <p className="text-center text-sm text-muted-foreground">
        {t("pairing.askAdmin")}
      </p>

      <div className="flex justify-center gap-1.5">
        {code.split("").map((char, i) => (
          <span
            key={i}
            className="flex h-10 w-8 items-center justify-center rounded-md border bg-muted font-mono text-lg font-bold"
          >
            {char}
          </span>
        ))}
      </div>

      <p className="text-center text-xs text-muted-foreground">
        {t("pairing.orRun")}{" "}
        <code className="rounded bg-muted px-1.5 py-0.5">
          goclaw pairing approve {code}
        </code>
      </p>

      <div className="flex items-center justify-center gap-2 text-sm text-muted-foreground">
        <span className="inline-block h-2 w-2 animate-pulse rounded-full bg-amber-500" />
        {t("pairing.waitingForApproval")}
      </div>

      <button
        type="button"
        onClick={onCancel}
        className="inline-flex h-9 w-full items-center justify-center rounded-md border px-4 py-2 text-sm font-medium transition-colors hover:bg-accent"
      >
        {t("pairing.cancel")}
      </button>
    </div>
  );
}
