"use client";

import { ApiError } from "@assessment/api-client";
import { useQuery } from "@tanstack/react-query";
import { type ReactNode, createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { type CandidateSession, errorText, isNetwork, openLink } from "./api";

interface RunnerSession {
  token: string;
  session: CandidateSession;
  /** Milliseconds to add to Date.now() to get the server's time. */
  offsetMs: number;
  /** Records a server_time from a response to keep the offset current. */
  syncClock: (serverTime: string) => void;
}

const Ctx = createContext<RunnerSession | null>(null);

export const runnerKeys = {
  session: (token: string) => ["runner", "session", token] as const,
  attempt: ["runner", "attempt"] as const,
  module: (id: string) => ["runner", "module", id] as const,
  submission: (id: string) => ["runner", "submission", id] as const,
};

/**
 * Opens the candidate's link on every page load: the API sets the attempt
 * cookie that the other /c/ calls need, so a refresh or a new tab always
 * works. Children render once the link is open.
 */
export function CandidateSessionProvider({ token, children }: { token: string; children: ReactNode }) {
  const query = useQuery({
    queryKey: runnerKeys.session(token),
    queryFn: async () => {
      const sentAt = Date.now();
      const session = await openLink(token);
      // Half the round trip is the best guess of when the server read its clock.
      const offsetMs = Date.parse(session.server_time) + (Date.now() - sentAt) / 2 - Date.now();
      return { session, offsetMs };
    },
    staleTime: Infinity,
    retry: (n, err) => isNetwork(err) && n < 5,
  });
  const [synced, setSynced] = useState<number | null>(null);
  const syncClock = useCallback((serverTime: string) => {
    const server = Date.parse(serverTime);
    if (!Number.isNaN(server)) setSynced(server - Date.now());
  }, []);

  const value = useMemo(
    () =>
      query.data
        ? { token, session: query.data.session, offsetMs: synced ?? query.data.offsetMs, syncClock }
        : null,
    [token, query.data, synced, syncClock],
  );

  if (query.isPending) {
    return <Centered>Opening your test…</Centered>;
  }
  if (query.isError || !value) {
    const err = query.error;
    const title =
      err instanceof ApiError && err.status === 404
        ? "This link does not work"
        : err instanceof ApiError && err.status === 403
          ? "This test is closed"
          : "We could not open your test";
    return (
      <Centered>
        <h1 className="text-xl font-semibold">{title}</h1>
        <p className="text-muted-foreground">
          {err instanceof ApiError && err.status === 404
            ? "Check that you opened the whole link from your invitation email."
            : errorText(err)}
        </p>
      </Centered>
    );
  }
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useRunnerSession(): RunnerSession {
  const v = useContext(Ctx);
  if (!v) throw new Error("useRunnerSession outside CandidateSessionProvider");
  return v;
}

/** The server's time now, updated every `everyMs`. */
export function useServerNow(everyMs = 500): number {
  const { offsetMs } = useRunnerSession();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), everyMs);
    return () => clearInterval(id);
  }, [everyMs]);
  return now + offsetMs;
}

export function Centered({ children }: { children: ReactNode }) {
  return (
    <main className="flex flex-1 flex-col items-center justify-center gap-2 text-center" aria-live="polite">
      {children}
    </main>
  );
}

/** "12:05" or "1:02:05" for a duration in milliseconds (never negative). */
export function formatDuration(ms: number): string {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const mm = h > 0 ? String(m).padStart(2, "0") : String(m);
  return `${h > 0 ? `${h}:` : ""}${mm}:${String(s).padStart(2, "0")}`;
}

/** A date in the viewer's time zone. */
export function formatDate(iso: string): string {
  return new Date(iso).toLocaleString(undefined, { dateStyle: "full", timeStyle: "short" });
}
