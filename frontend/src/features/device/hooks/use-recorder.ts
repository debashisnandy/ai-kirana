import { useEffect, useRef, useState } from "react";
import { useToast } from "@/components/ui/toast/toast-context";
import { getToken } from "@/lib/api";
import { isoWithOffset } from "@/lib/dates";
import {
  CHUNK_TARGET_SEC,
  deriveDeviceStatus,
  normalizeChunkDurationSec,
} from "@/lib/helpers";
import { useLanguage } from "@/lib/i18n";
import { useSession } from "@/lib/session/session-context";
import type { ChunkItem } from "@/lib/types";
import { useUploadChunk } from "../api/upload";

const RESTART_GAP_MS = 300;

/** Records shop audio in chunks and uploads each one as it closes. */
export function useRecorder() {
  const toast = useToast();
  const { t } = useLanguage();
  const uploadChunk = useUploadChunk();
  const { shop } = useSession();
  // Read when a chunk closes, which may be after a re-render.
  const shopZone = useRef(shop.timezone);
  shopZone.current = shop.timezone;
  const [recording, setRecording] = useState(false);
  const [open, setOpenState] = useState(true);
  const [chunks, setChunks] = useState<ChunkItem[]>([]);
  const [error, setError] = useState("");
  const recorder = useRef<MediaRecorder | null>(null);
  const timer = useRef<number | undefined>(undefined);
  const seq = useRef(0);
  // Bumped by every start and stop. Async work that began under an older value
  // must not touch the microphone.
  const session = useRef(0);

  async function push(
    blob: Blob,
    seconds: number,
    startedAt: string,
    token: string | null,
  ) {
    const item: ChunkItem = {
      id: crypto.randomUUID(),
      seq: seq.current++,
      startedAt,
      durationSec: normalizeChunkDurationSec(seconds),
      size: blob.size,
      // Its upload starts right away: the row says so, like the header status.
      status: "uploading",
      blob,
    };
    setChunks((prev) => [item, ...prev]);
    const res = await uploadChunk(blob, item, token, (uploadStep) => {
      setChunks((prev) =>
        prev.map((c) => (c.id === item.id ? { ...c, uploadStep } : c)),
      );
    });
    if (!res.ok) {
      const message = t("device.chunkNotStored", {
        seq: item.seq,
        error: res.error || t("device.uploadFailed"),
      });
      setError(message);
      toast.error(message);
    }
    setChunks((prev) =>
      prev.map((c) =>
        c.id === item.id ? { ...c, status: res.ok ? "uploaded" : "failed" } : c,
      ),
    );
  }

  /** Ends the run with a message. Ignored if it was already stopped or left. */
  function fail(id: number, message: string) {
    if (id !== session.current) return;
    release();
    setRecording(false);
    setError(message);
    toast.error(message);
  }

  async function recordChunk(id: number) {
    // Read now: the last chunk is uploaded after signing out has cleared it.
    const token = getToken();
    let stream: MediaStream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: true });
    } catch {
      fail(id, t("device.micDenied"));
      return;
    }
    const closeStream = () =>
      stream.getTracks().forEach((track) => track.stop());
    // Stopped, or left the page, while the permission prompt was open.
    if (id !== session.current) {
      closeStream();
      return;
    }
    try {
      const rec = new MediaRecorder(stream);
      const began = Date.now();
      const parts: Blob[] = [];
      rec.ondataavailable = (e) => {
        if (e.data.size) parts.push(e.data);
      };
      rec.onerror = () => {
        // Here too: an errored recorder may already be inactive and never stop.
        closeStream();
        fail(id, t("device.recorderFailed"));
      };
      rec.onstop = () => {
        closeStream();
        if (parts.length)
          void push(
            new Blob(parts, { type: rec.mimeType || "audio/webm" }),
            (Date.now() - began) / 1000,
            isoWithOffset(new Date(began), shopZone.current),
            token,
          );
      };
      rec.start(1000);
      recorder.current = rec;
      setRecording(true);
      timer.current = window.setTimeout(() => {
        if (rec.state === "recording") rec.stop();
        timer.current = window.setTimeout(
          () => void recordChunk(id),
          RESTART_GAP_MS,
        );
      }, CHUNK_TARGET_SEC * 1000);
    } catch {
      // Unsupported browser, or the device was taken away.
      closeStream();
      fail(id, t("device.recorderFailed"));
    }
  }

  /** Releases the microphone. The chunk in progress is still uploaded. */
  function release() {
    session.current++;
    window.clearTimeout(timer.current);
    if (recorder.current?.state === "recording") recorder.current.stop();
    recorder.current = null;
  }

  function start() {
    setError("");
    if (!open) {
      setError(t("device.closedErr"));
      toast.error(t("device.closedErr"));
      return;
    }
    release();
    void recordChunk(session.current);
  }
  function stop() {
    release();
    setRecording(false);
  }
  function setOpen(next: boolean) {
    setOpenState(next);
    if (!next) stop();
  }

  // Leaving the page must not leave the microphone on with no way to stop it.
  // `release` only touches refs, so the first render's copy stays correct.
  useEffect(() => release, []);

  const status = deriveDeviceStatus(
    open,
    recording,
    chunks.some((c) => c.status === "uploading" || c.status === "queued"),
  );
  return { recording, open, setOpen, chunks, error, status, start, stop };
}
