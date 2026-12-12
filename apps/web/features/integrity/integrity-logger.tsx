"use client";

import { ApiError, type Schemas, unwrap } from "@assessment/api-client";
import { useEffect, useRef } from "react";
import { candidateApi } from "@/features/runner/api";

export type NewIntegrityEvent = Schemas["NewIntegrityEvent"];

/** Send queued events this often (FR-17), and whenever the page is hidden. */
export const FLUSH_MS = 10_000;
/** A window blur this soon before the page is hidden is the same tab switch. */
const BLUR_SETTLE_MS = 300;
const MAX_BATCH = 100;
/** Events kept on the device while offline; the oldest go first past it. */
const MAX_QUEUED = 500;

const storageKey = (attemptId: string) => `assessment-integrity:${attemptId}`;

function load(attemptId: string): NewIntegrityEvent[] {
  try {
    const raw = window.localStorage.getItem(storageKey(attemptId));
    return raw ? (JSON.parse(raw) as NewIntegrityEvent[]) : [];
  } catch {
    return [];
  }
}

function persist(attemptId: string, queue: NewIntegrityEvent[]) {
  try {
    if (queue.length === 0) window.localStorage.removeItem(storageKey(attemptId));
    else window.localStorage.setItem(storageKey(attemptId), JSON.stringify(queue));
  } catch {
    // Storage full or blocked: the queue still lives in memory.
  }
}

export function recordIntegrityEvents(events: NewIntegrityEvent[], keepalive = false) {
  return unwrap(candidateApi.POST("/api/v1/c/integrity-events", { body: { events }, keepalive }));
}

/**
 * Records integrity events while a candidate answers questions (M8):
 * the page hidden (another tab, minimised), the window losing focus while
 * the page stays visible, and pastes (their length, never the text). Events
 * queue in localStorage, so a lost connection or a refresh keeps them, and
 * are sent every 10 seconds and when the page is hidden. Each carries a
 * client_id, so a batch retried after a reconnect is stored once.
 */
export function useIntegrityLogger(attemptId: string, questionId: string | null) {
  const question = useRef(questionId);
  useEffect(() => {
    question.current = questionId;
  }, [questionId]);

  useEffect(() => {
    let queue = load(attemptId);
    let sending = false;
    let stopped = false;

    const save = () => persist(attemptId, queue);

    const flush = async (keepalive = false) => {
      if (sending || stopped || queue.length === 0) return;
      sending = true;
      const batch = queue.slice(0, MAX_BATCH);
      const sent = new Set(batch.map((e) => e.client_id));
      try {
        await recordIntegrityEvents(batch, keepalive);
        queue = queue.filter((e) => !sent.has(e.client_id));
      } catch (err) {
        if (err instanceof ApiError && err.code !== "network_error" && err.status < 500 && err.status !== 429) {
          if (err.status === 422) {
            queue = queue.filter((e) => !sent.has(e.client_id)); // malformed: never accepted
          } else {
            queue = []; // the attempt is over or the cookie is gone
            stopped = true;
          }
        }
        // Offline, 5xx or rate-limited: keep the batch for the next flush.
      } finally {
        save();
        sending = false;
      }
    };

    const record = (type: NewIntegrityEvent["type"], extra?: Partial<NewIntegrityEvent>) => {
      if (stopped) return;
      queue.push({
        client_id: crypto.randomUUID(),
        type,
        occurred_at: new Date().toISOString(),
        question_id: question.current,
        ...extra,
      });
      if (queue.length > MAX_QUEUED) queue = queue.slice(queue.length - MAX_QUEUED);
      save();
    };

    let blurTimer: ReturnType<typeof setTimeout> | undefined;
    const onVisibility = () => {
      if (document.visibilityState !== "hidden") return;
      clearTimeout(blurTimer);
      record("tab_hidden");
      void flush(true);
    };
    const onBlur = () => {
      clearTimeout(blurTimer);
      // Switching tabs blurs the window first; record only a blur that
      // leaves the page visible (another app, a second screen).
      blurTimer = setTimeout(() => {
        if (document.visibilityState === "visible" && !document.hasFocus()) record("window_blur");
      }, BLUR_SETTLE_MS);
    };
    const onPaste = (e: ClipboardEvent) => {
      const text = e.clipboardData?.getData("text") ?? "";
      record("paste", { paste_length: text.length });
    };
    const onPageHide = () => void flush(true);
    const onOnline = () => void flush();

    document.addEventListener("visibilitychange", onVisibility);
    window.addEventListener("blur", onBlur);
    document.addEventListener("paste", onPaste, true); // capture: Monaco stops propagation
    window.addEventListener("pagehide", onPageHide);
    window.addEventListener("online", onOnline);
    const timer = setInterval(() => void flush(), FLUSH_MS);
    void flush(); // events left from before a refresh or a lost connection

    return () => {
      clearInterval(timer);
      clearTimeout(blurTimer);
      document.removeEventListener("visibilitychange", onVisibility);
      window.removeEventListener("blur", onBlur);
      document.removeEventListener("paste", onPaste, true);
      window.removeEventListener("pagehide", onPageHide);
      window.removeEventListener("online", onOnline);
      void flush(true); // leaving the module: send what is left
    };
  }, [attemptId]);
}

/** Renders nothing; mount it inside the runner's question screen. */
export function IntegrityLogger({ attemptId, questionId }: { attemptId: string; questionId: string | null }) {
  useIntegrityLogger(attemptId, questionId);
  return null;
}
