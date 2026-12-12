"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { IntegrityLogger } from "@/features/integrity/integrity-logger";
import { cn } from "@/lib/utils";
import {
  type AnswerResponse,
  type ModuleRun,
  errorText,
  getModule,
  isClosed,
  isNetwork,
  submitModule,
} from "./api";
import { CodeQuestion } from "./code-question";
import { McqQuestion } from "./mcq-question";
import { Centered, formatDuration, runnerKeys, useRunnerSession, useServerNow } from "./session";
import { type SaveStatus, useSaver } from "./use-saver";

const AUTOSAVE_MS = 10_000;

/** /t/[token]/modules/[id]: loads the open module, then runs it. */
export function RunnerShell({ moduleId }: { moduleId: string }) {
  const { token, session, syncClock } = useRunnerSession();
  const router = useRouter();
  const goList = useCallback(
    (notice?: string) =>
      router.replace(`/t/${token}/modules${notice ? `?notice=${encodeURIComponent(notice)}` : ""}`),
    [router, token],
  );
  const saver = useSaver(session.attempt.id, goList);
  // Saves queued before a refresh or while offline go first, so the module
  // read next is the newest copy.
  const replay = useQuery({
    queryKey: ["runner", "replay", moduleId],
    queryFn: async () => {
      await saver.flush();
      return true;
    },
    staleTime: Infinity,
    retry: false,
  });
  const run = useQuery({
    queryKey: runnerKeys.module(moduleId),
    queryFn: async () => {
      const r = await getModule(moduleId);
      syncClock(r.server_time);
      return r;
    },
    enabled: replay.isFetched,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
    retry: (n, err) => isNetwork(err) && n < 3,
  });
  const closed = run.isError && isClosed(run.error);
  useEffect(() => {
    if (closed) goList("This module has been submitted.");
  }, [closed, goList]);

  if (run.isError && !closed) {
    return (
      <Centered>
        <p>{errorText(run.error)}</p>
        <Button variant="outline" onClick={() => run.refetch()}>
          Try again
        </Button>
      </Centered>
    );
  }
  if (!run.data) return <Centered>Loading the module…</Centered>;
  return <ModuleRunner key={run.data.module.id} run={run.data} saver={saver} goList={goList} />;
}

interface Draft {
  response: AnswerResponse;
  dirty: boolean;
}

function ModuleRunner({
  run,
  saver,
  goList,
}: {
  run: ModuleRun;
  saver: ReturnType<typeof useSaver>;
  goList: (notice?: string) => void;
}) {
  const { token, session } = useRunnerSession();
  const router = useRouter();
  const qc = useQueryClient();
  const moduleId = run.module.id;
  const questions = run.questions;

  const [index, setIndex] = useState(0);
  const [drafts, setDrafts] = useState<Record<string, Draft>>(() =>
    Object.fromEntries(run.answers.map((a) => [a.question_id, { response: a.response, dirty: false }])),
  );
  const draftsRef = useRef(drafts);
  const spent = useRef<Record<string, number>>(
    Object.fromEntries(run.answers.map((a) => [a.question_id, a.time_spent_sec])),
  );
  const enteredAt = useRef(0);
  const indexRef = useRef(0);
  useEffect(() => {
    enteredAt.current = Date.now();
  }, [index]);

  const now = useServerNow(250);
  const deadline = Date.parse(run.module.deadline_at ?? "");
  const remaining = deadline - now;
  const timeUp = remaining <= 0;
  const pastGrace = remaining <= -(run.grace_sec * 1000) - 1000;

  /** Seconds on question qid, counting the visit in progress. */
  const secondsOn = (qid: string) => {
    const current = questions[indexRef.current]?.id === qid;
    const extra = current && enteredAt.current ? (Date.now() - enteredAt.current) / 1000 : 0;
    return Math.round((spent.current[qid] ?? 0) + extra);
  };

  const saveQuestion = useCallback(
    (qid: string) => {
      const d = draftsRef.current[qid];
      if (!d?.dirty) return;
      const next = { ...draftsRef.current, [qid]: { ...d, dirty: false } };
      draftsRef.current = next;
      setDrafts(next);
      void saver.save(moduleId, qid, { response: d.response, time_spent_sec: secondsOn(qid) });
    },
    // secondsOn reads refs only
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [moduleId, saver.save],
  );

  const change = (qid: string, response: AnswerResponse) => {
    const next = { ...draftsRef.current, [qid]: { response, dirty: true } };
    draftsRef.current = next;
    setDrafts(next);
  };

  const goTo = (i: number) => {
    const current = questions[indexRef.current];
    if (current) {
      saveQuestion(current.id);
      spent.current[current.id] = secondsOn(current.id);
    }
    indexRef.current = i;
    setIndex(i);
  };

  // Autosave the open question every 10 seconds (FR-11).
  useEffect(() => {
    const id = setInterval(() => {
      const q = questions[indexRef.current];
      if (q) saveQuestion(q.id);
    }, AUTOSAVE_MS);
    return () => clearInterval(id);
  }, [questions, saveQuestion]);

  // At the deadline, send what is left; past the grace, the server has
  // submitted the module, so go back to the list.
  useEffect(() => {
    if (!timeUp) return;
    for (const q of questions) saveQuestion(q.id);
  }, [timeUp, questions, saveQuestion]);
  useEffect(() => {
    if (pastGrace) goList("Time is up. Your module was submitted.");
  }, [pastGrace, goList]);

  const submit = useMutation({
    mutationFn: async () => {
      for (const q of questions) saveQuestion(q.id);
      await saver.flush();
      return submitModule(moduleId);
    },
    onSuccess: (attempt) => {
      qc.setQueryData(runnerKeys.attempt, attempt);
      qc.removeQueries({ queryKey: runnerKeys.module(moduleId) });
      router.replace(attempt.status === "finished" ? `/t/${token}/done` : `/t/${token}/modules`);
    },
    onError: (err) => {
      if (isClosed(err)) goList(errorText(err));
    },
  });

  const q = questions[index];
  const answered = (qid: string) => {
    const r = drafts[qid]?.response;
    return Boolean(r && (r.option_id || r.source));
  };

  return (
    <main className="mx-auto flex w-full max-w-5xl flex-1 flex-col gap-4 px-4 sm:px-6">
      {/* M8: tab switches, focus loss and pastes, as the landing page says. */}
      <IntegrityLogger attemptId={session.attempt.id} questionId={q?.id ?? null} />
      <header className="sticky top-0 z-10 flex flex-wrap items-center justify-between gap-3 border-b bg-background py-3">
        <div>
          <h1 className="text-lg font-semibold">{run.module.name}</h1>
          <SaveIndicator status={saver.status} error={saver.error} />
        </div>
        <div className="flex items-center gap-3">
          <div
            data-testid="timer"
            data-deadline={run.module.deadline_at}
            aria-live="off"
            className={cn(
              "rounded-md border px-3 py-1 font-mono text-lg tabular-nums",
              remaining < 60_000 && "border-red-400 text-red-700",
            )}
          >
            {timeUp ? "Time is up" : formatDuration(remaining)}
          </div>
          <Button
            disabled={submit.isPending}
            onClick={() => {
              const open = questions.filter((x) => !answered(x.id)).length;
              const msg = open
                ? `Submit this module? ${open} question${open === 1 ? " is" : "s are"} unanswered. You cannot change answers after submitting.`
                : "Submit this module? You cannot change answers after submitting.";
              if (window.confirm(msg)) submit.mutate();
            }}
          >
            Submit module
          </Button>
        </div>
      </header>
      {submit.isError && !isClosed(submit.error) && (
        <p role="alert" className="text-sm text-red-700">
          {errorText(submit.error)}
        </p>
      )}

      <nav aria-label="Questions" className="flex flex-wrap gap-2">
        {questions.map((x, i) => (
          <button
            key={x.id}
            type="button"
            onClick={() => goTo(i)}
            aria-current={i === index ? "step" : undefined}
            aria-label={`Question ${i + 1}${answered(x.id) ? ", answered" : ""}`}
            className={cn(
              "size-9 rounded-md border text-sm",
              i === index && "ring-2 ring-ring",
              answered(x.id) && "bg-secondary",
            )}
          >
            {i + 1}
          </button>
        ))}
      </nav>

      {q && (
        <section aria-labelledby="question-title" className="flex flex-1 flex-col gap-4">
          <h2 id="question-title" className="text-sm font-medium text-muted-foreground">
            Question {index + 1} of {questions.length} · {q.max_score} point{q.max_score === 1 ? "" : "s"}
          </h2>
          <div className="whitespace-pre-wrap">{q.body}</div>
          {q.image_url && (
            // eslint-disable-next-line @next/next/no-img-element -- recruiter-provided URL on any host
            <img src={q.image_url} alt="" className="max-h-80 rounded-md border object-contain" />
          )}
          {q.type === "mcq" ? (
            <McqQuestion
              question={q}
              value={drafts[q.id]?.response.option_id ?? null}
              disabled={timeUp}
              onChange={(optionId) => change(q.id, { option_id: optionId })}
            />
          ) : (
            <CodeQuestion
              key={q.id}
              question={q}
              languages={run.languages}
              response={drafts[q.id]?.response}
              saved={run.answers.find((a) => a.question_id === q.id)}
              disabled={timeUp}
              onChange={(r) => change(q.id, r)}
              onClosed={goList}
            />
          )}
        </section>
      )}

      <footer className="flex justify-between border-t py-3">
        <Button variant="outline" disabled={index === 0} onClick={() => goTo(index - 1)}>
          Previous
        </Button>
        <Button variant="outline" disabled={index >= questions.length - 1} onClick={() => goTo(index + 1)}>
          Next
        </Button>
      </footer>
    </main>
  );
}

function SaveIndicator({ status, error }: { status: SaveStatus; error: string | null }) {
  const text: Record<SaveStatus, string> = {
    idle: "Answers save automatically",
    saving: "Saving…",
    saved: "All answers saved",
    offline: "Offline: answers are kept on this device and sent when you reconnect",
    error: error ?? "An answer could not be saved",
  };
  return (
    <p
      data-testid="save-status"
      data-status={status}
      role="status"
      className={cn("text-xs text-muted-foreground", status === "offline" && "text-amber-700", status === "error" && "text-red-700")}
    >
      {text[status]}
    </p>
  );
}
