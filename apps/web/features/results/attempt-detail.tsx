"use client";

import Link from "next/link";
import { useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage } from "@/features/library/schemas";
import { formatDateTime } from "@/features/tests/schemas";
import { cn } from "@/lib/utils";
import {
  type AttemptDetail,
  type CaseReview,
  type ModuleDetail,
  type QuestionReview,
  type Review,
  useAttempt,
  useRegrade,
  useSaveReview,
} from "./api";
import {
  AttemptStatusBadge,
  ModuleStatusLabel,
  PassBadge,
  Stars,
  formatDuration,
  formatPoints,
  formatScore,
} from "./format";

const finishReasons: Record<string, string> = {
  candidate: "pressed Finish",
  all_submitted: "submitted every module",
  deadline: "the test's deadline passed",
};

/** /tests/[id]/candidates/[attemptId]: one candidate's attempt with answers, code, integrity and review. */
export function AttemptDetailView({ testId, attemptId }: { testId: string; attemptId: string }) {
  const attempt = useAttempt(attemptId);
  if (attempt.isPending) return <p className="text-muted-foreground">Loading attempt…</p>;
  if (attempt.error) return <p className="text-destructive">{errorMessage(attempt.error)}</p>;
  const a = attempt.data;

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-6">
      <header className="grid gap-1">
        <Link href={`/tests/${testId}?tab=results`} className="text-sm text-muted-foreground hover:underline">
          ← {a.test.name}
        </Link>
        <div className="flex flex-wrap items-center gap-2">
          <h1 className="text-2xl font-semibold">{a.candidate.name || a.candidate.email}</h1>
          <AttemptStatusBadge status={a.status} />
          <PassBadge passed={a.passed} />
        </div>
        <p className="text-sm text-muted-foreground">
          {a.candidate.name && `${a.candidate.email} · `}Started {formatDateTime(a.started_at)}
          {a.finished_at && ` · finished ${formatDateTime(a.finished_at)}`}
          {a.finish_reason && ` (${finishReasons[a.finish_reason] ?? a.finish_reason})`}
        </p>
      </header>

      <div className="grid gap-4 md:grid-cols-[1fr_20rem]">
        <section aria-label="Scores" className="grid gap-3 rounded-lg border p-4">
          <div className="flex items-baseline gap-3">
            <span className="text-3xl font-semibold tabular-nums">{formatScore(a.total_score)}</span>
            {a.total_earned !== null && (
              <span className="text-sm text-muted-foreground">
                {formatPoints(a.total_earned)} of {formatPoints(a.total_possible)} points
              </span>
            )}
          </div>
          <ul className="grid gap-1 text-sm">
            {a.modules.map((m) => (
              <li key={m.test_module_id} className="flex flex-wrap items-center gap-2">
                <a href={`#module-${m.test_module_id}`} className="hover:underline">
                  {m.name}
                </a>
                <span className="tabular-nums">{m.status === "submitted" ? formatScore(m.score) : ""}</span>
                <PassBadge passed={m.passed} />
                <ModuleStatusLabel status={m.status} />
              </li>
            ))}
          </ul>
        </section>
        <ReviewPanel attemptId={attemptId} review={a.review} />
      </div>

      <IntegrityPanel integrity={a.integrity} attempt={a} />

      {a.modules.map((m) => (
        <ModuleSection key={m.test_module_id} module={m} attemptId={attemptId} />
      ))}
    </div>
  );
}

function ReviewPanel({ attemptId, review }: { attemptId: string; review: Review }) {
  const save = useSaveReview(attemptId);
  const [rating, setRating] = useState<number | null>(review.rating);
  const [notes, setNotes] = useState(review.notes);
  const dirty = rating !== review.rating || notes !== review.notes;

  return (
    <form
      aria-label="Review"
      className="grid content-start gap-3 rounded-lg border p-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate({ rating, notes });
      }}
    >
      <div className="grid gap-1">
        <span className="text-sm font-medium">Your rating</span>
        <Stars value={rating} onChange={setRating} disabled={save.isPending} />
      </div>
      <div className="grid gap-1">
        <Label htmlFor="r-notes">Notes</Label>
        <Textarea
          id="r-notes"
          rows={4}
          maxLength={10000}
          value={notes}
          onChange={(e) => setNotes(e.target.value)}
          placeholder="Strengths, concerns, interview follow-ups"
        />
      </div>
      {save.error && (
        <p role="alert" className="text-sm text-destructive">
          {errorMessage(save.error)}
        </p>
      )}
      <div className="flex items-center gap-3">
        <Button type="submit" size="sm" disabled={!dirty || save.isPending}>
          {save.isPending ? "Saving…" : "Save review"}
        </Button>
        {review.updated_at && !dirty && (
          <span className="text-xs text-muted-foreground">Saved {formatDateTime(review.updated_at)}</span>
        )}
      </div>
    </form>
  );
}

const eventLabels: Record<string, string> = {
  tab_hidden: "Left the tab",
  window_blur: "Window lost focus",
  paste: "Pasted text",
};

function IntegrityPanel({ integrity, attempt }: { integrity: AttemptDetail["integrity"]; attempt: AttemptDetail }) {
  const numbers = new Map<string, string>();
  for (const m of attempt.modules) for (const q of m.questions) numbers.set(q.id, `${m.name} Q${q.number}`);
  return (
    <section aria-label="Integrity" className="grid gap-2 rounded-lg border p-4">
      <h2 className="font-medium">
        Integrity events{" "}
        <Badge variant={integrity.flag_count > 0 ? "destructive" : "secondary"}>{integrity.flag_count} flagged</Badge>
      </h2>
      {integrity.events.length === 0 ? (
        <p className="text-sm text-muted-foreground">No events recorded. Events are signals to review, never a verdict.</p>
      ) : (
        <ol className="grid gap-1 text-sm">
          {integrity.events.map((e, i) => (
            <li key={`${e.occurred_at}-${i}`} className="flex flex-wrap gap-2">
              <span className="tabular-nums text-muted-foreground">{formatDateTime(e.occurred_at)}</span>
              <span>{eventLabels[e.type] ?? e.type}</span>
              {e.paste_length !== null && <span className="text-muted-foreground">{e.paste_length} characters</span>}
              {e.question_id && <span className="text-muted-foreground">{numbers.get(e.question_id) ?? ""}</span>}
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}

function ModuleSection({ module: m, attemptId }: { module: ModuleDetail; attemptId: string }) {
  return (
    <section id={`module-${m.test_module_id}`} aria-label={m.name} className="grid gap-3">
      <div className="flex flex-wrap items-baseline gap-2 border-b pb-2">
        <h2 className="text-lg font-semibold">
          {m.position + 1}. {m.name}
        </h2>
        <span className="text-sm tabular-nums">
          {m.status === "submitted" ? `${formatScore(m.score)} (${formatPoints(m.earned)} / ${formatPoints(m.max_score)})` : ""}
        </span>
        <PassBadge passed={m.passed} />
        <span className="text-xs text-muted-foreground">
          pass at {m.passing_grade}% · {formatDuration(m.time_spent_sec)} on questions
          {m.submit_reason === "time_up" && " · time ran out"}
        </span>
        <ModuleStatusLabel status={m.status} />
      </div>
      {m.questions.map((q) => (
        <QuestionCard key={q.id} q={q} attemptId={attemptId} />
      ))}
    </section>
  );
}

function QuestionCard({ q, attemptId }: { q: QuestionReview; attemptId: string }) {
  return (
    <article className="grid gap-3 rounded-lg border p-4">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="grid gap-1">
          <span className="text-xs font-medium text-muted-foreground">Question {q.number}</span>
          <p className="whitespace-pre-wrap text-sm">{q.body}</p>
        </div>
        <div className="text-right text-sm">
          <div className="font-medium tabular-nums">
            {formatPoints(q.score)} / {formatPoints(q.max_score)}
          </div>
          {q.time_spent_sec > 0 && <div className="text-xs text-muted-foreground">{formatDuration(q.time_spent_sec)}</div>}
        </div>
      </div>
      {q.type === "mcq" ? <OptionsReview q={q} /> : <CodeReview q={q} attemptId={attemptId} />}
    </article>
  );
}

function OptionsReview({ q }: { q: QuestionReview }) {
  return (
    <ul className="grid gap-1 text-sm">
      {q.options.map((o) => (
        <li
          key={o.id}
          className={cn(
            "flex items-start gap-2 rounded-md border px-3 py-2",
            o.correct && "border-success bg-success/10",
            o.selected && !o.correct && "border-destructive bg-destructive/10",
          )}
        >
          <span className="font-medium">{o.label}.</span>
          <span className="flex-1 whitespace-pre-wrap">{o.body}</span>
          {o.selected && <Badge variant={o.correct ? "success" : "destructive"}>Chosen</Badge>}
          {o.correct && !o.selected && <Badge variant="outline">Correct</Badge>}
        </li>
      ))}
      {!q.answered && <li className="text-muted-foreground">Not answered.</li>}
    </ul>
  );
}

function CodeReview({ q, attemptId }: { q: QuestionReview; attemptId: string }) {
  const regrade = useRegrade(attemptId);
  const code = q.code;
  const sub = code?.submission ?? null;
  if (!code || (!sub && !code.source)) return <p className="text-sm text-muted-foreground">Not answered.</p>;
  const shown = sub?.source ?? code.source;
  const grading = sub && (sub.status === "queued" || sub.status === "running");

  return (
    <div className="grid gap-3">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        {code.language && <Badge variant="outline">{code.language}</Badge>}
        {sub ? (
          <>
            <span className="text-muted-foreground">
              Last submit {formatDateTime(sub.created_at)}
              {sub.revision > 1 && ` · re-graded ${sub.revision - 1}×`}
            </span>
            {grading && <Badge variant="secondary">Grading…</Badge>}
            {sub.status === "error" && <Badge variant="destructive">Grading failed</Badge>}
            {!grading && (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={regrade.isPending}
                onClick={() => regrade.mutate(sub.id)}
                title="Run the code again against the question's current test cases"
              >
                Re-grade
              </Button>
            )}
          </>
        ) : (
          <span className="text-muted-foreground">Never submitted; this is the last saved code.</span>
        )}
      </div>
      {regrade.error && <p className="text-sm text-destructive">{errorMessage(regrade.error)}</p>}
      {sub?.error && <p className="text-sm text-destructive">{sub.error}</p>}
      <pre className="max-h-96 overflow-auto rounded-md bg-muted p-3 font-mono text-xs">{shown}</pre>
      {sub && code.source && code.source !== sub.source && (
        <details className="text-sm">
          <summary className="cursor-pointer text-muted-foreground">Code in the editor after the last submit</summary>
          <pre className="mt-2 max-h-96 overflow-auto rounded-md bg-muted p-3 font-mono text-xs">{code.source}</pre>
        </details>
      )}
      {sub && sub.cases.length > 0 && <CaseList cases={sub.cases} />}
    </div>
  );
}

const caseLabels: Record<CaseReview["status"], string> = {
  accepted: "Passed",
  wrong_answer: "Wrong answer",
  time_limit_exceeded: "Time limit exceeded",
  runtime_error: "Runtime error",
  compilation_error: "Compilation error",
  ran: "Ran",
};

function CaseList({ cases }: { cases: CaseReview[] }) {
  const passed = cases.filter((c) => c.passed).length;
  return (
    <div className="grid gap-2">
      <p className="text-sm">
        {passed} of {cases.length} cases passed
      </p>
      <ol className="grid gap-2">
        {cases.map((c) => (
          <li key={c.position}>
            <details open={!c.passed} className={cn("rounded-md border text-sm", !c.passed && "border-destructive/60")}>
              <summary className="flex cursor-pointer flex-wrap items-center gap-2 px-3 py-2">
                <span className="font-medium">
                  Case {c.position + 1} {c.is_sample ? "(sample)" : "(hidden)"}
                </span>
                <Badge variant={c.passed ? "success" : "destructive"}>{caseLabels[c.status]}</Badge>
                <span className="text-xs text-muted-foreground">
                  weight {c.weight} · {c.time_ms} ms · {Math.round(c.memory_kb / 1024)} MB
                </span>
              </summary>
              <div className="grid gap-2 border-t p-3 md:grid-cols-3">
                <IO label="Input" value={c.stdin} />
                <IO label="Expected output" value={c.expected_output} />
                <IO label="Output" value={c.stdout} />
                {c.stderr && <IO label="Error output" value={c.stderr} wide />}
                {c.compile_output && <IO label="Compiler output" value={c.compile_output} wide />}
                {c.message && <IO label="Message" value={c.message} wide />}
                {c.truncated && <p className="text-xs text-muted-foreground md:col-span-3">Output was cut to 4 KB.</p>}
              </div>
            </details>
          </li>
        ))}
      </ol>
    </div>
  );
}

function IO({ label, value, wide }: { label: string; value: string | null; wide?: boolean }) {
  return (
    <div className={cn("grid gap-1", wide && "md:col-span-3")}>
      <span className="text-xs font-medium text-muted-foreground">{label}</span>
      <pre className="max-h-48 overflow-auto rounded bg-muted p-2 font-mono text-xs whitespace-pre-wrap">
        {value === null ? <span className="text-muted-foreground">(case changed since)</span> : value || " "}
      </pre>
    </div>
  );
}
