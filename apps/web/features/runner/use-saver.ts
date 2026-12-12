"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { type SaveAnswerRequest, errorText, idempotencyKey, isClosed, isNetwork, saveAnswer } from "./api";
import { enqueue, pending, remove } from "./offline-queue";

export type SaveStatus = "idle" | "saving" | "saved" | "offline" | "error";

const RETRY_MS = 3000;

/**
 * Sends answers through the offline queue: every save is written to
 * IndexedDB first, then sent in order. A lost connection leaves it queued
 * and retries every 3 s and on the browser's online event; saves queued
 * before a refresh are sent when the page loads again. When the server says
 * the module is closed (time up or submitted), its queued saves are dropped
 * and onClosed runs.
 */
export function useSaver(attemptId: string, onClosed: (message: string) => void) {
  const [status, setStatus] = useState<SaveStatus>("idle");
  const [error, setError] = useState<string | null>(null);
  const running = useRef<Promise<boolean> | null>(null);
  const retry = useRef<ReturnType<typeof setTimeout> | null>(null);
  const closedRef = useRef(onClosed);
  useEffect(() => {
    closedRef.current = onClosed;
  }, [onClosed]);

  const run = useCallback(async (): Promise<boolean> => {
    const items = await pending(attemptId);
    if (items.length === 0) return true;
    setStatus("saving");
    for (const item of items) {
      try {
        await saveAnswer(item.questionId, item.body, item.key);
        await remove(item.seq!);
      } catch (err) {
        if (isClosed(err)) {
          for (const other of await pending(attemptId)) {
            if (other.moduleId === item.moduleId) await remove(other.seq!);
          }
          setStatus("error");
          setError(errorText(err));
          closedRef.current(errorText(err));
          return false;
        }
        if (isNetwork(err)) {
          setStatus("offline");
          retry.current ??= setTimeout(() => {
            retry.current = null;
            void flushRef.current();
          }, RETRY_MS);
          return false;
        }
        // Refused for good (for example an option that no longer exists): drop it.
        await remove(item.seq!);
        setStatus("error");
        setError(errorText(err));
        return false;
      }
    }
    setStatus("saved");
    setError(null);
    return true;
  }, [attemptId]);

  /** Sends everything queued; resolves true when the queue is empty. */
  const flush = useCallback((): Promise<boolean> => {
    if (running.current) {
      return running.current.then(() => run());
    }
    const p = run().finally(() => {
      running.current = null;
    });
    running.current = p;
    return p;
  }, [run]);
  const flushRef = useRef(flush);
  useEffect(() => {
    flushRef.current = flush;
  }, [flush]);

  const save = useCallback(
    async (moduleId: string, questionId: string, body: SaveAnswerRequest) => {
      await enqueue({ attemptId, moduleId, questionId, key: idempotencyKey(), body, queuedAt: Date.now() });
      return flush();
    },
    [attemptId, flush],
  );

  useEffect(() => {
    const online = () => void flush();
    window.addEventListener("online", online);
    return () => {
      window.removeEventListener("online", online);
      if (retry.current) clearTimeout(retry.current);
    };
  }, [flush]);

  return { save, flush, status, error };
}
