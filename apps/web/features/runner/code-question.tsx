"use client";

import { useMutation, useQuery } from "@tanstack/react-query";
import dynamic from "next/dynamic";
import { useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import {
  type AnswerResponse,
  type CandidateQuestion,
  type CodeSubmission,
  type Language,
  type SavedAnswer,
  errorText,
  getSubmission,
  isClosed,
  runCode,
  submitCode,
} from "./api";
import { runnerKeys } from "./session";

const Editor = dynamic(() => import("@monaco-editor/react").then((m) => m.Editor), {
  ssr: false,
  loading: () => <div className="h-80 rounded-md border bg-muted/30 p-3 text-sm">Loading the editor…</div>,
});

const POLL_MS = 2000;

/** A programming question: language, Monaco editor, Run and Submit. */
export function CodeQuestion({
  question,
  languages,
  response,
  saved,
  disabled,
  onChange,
  onClosed,
}: {
  question: CandidateQuestion;
  languages: Language[];
  response: AnswerResponse | undefined;
  saved: SavedAnswer | undefined;
  disabled: boolean;
  onChange: (r: AnswerResponse) => void;
  onClosed: (notice: string) => void;
}) {
  const languageId = response?.language_id ?? languages[0]?.id;
  const language = languages.find((l) => l.id === languageId) ?? languages[0];
  const starter = (l: Language | undefined) => (l ? (question.starter_code[l.slug] ?? "") : "");
  const source = response?.source ?? starter(language);

  const [runId, setRunId] = useState<string | null>(saved?.last_run_id ?? null);
  const [submitId, setSubmitId] = useState<string | null>(saved?.last_submit_id ?? null);
  const [customOn, setCustomOn] = useState(false);
  const [custom, setCustom] = useState("");

  const runResult = usePolled(runId);
  const submitResult = usePolled(submitId);
  const running = runId !== null && !done(runResult.data);

  const body = () => ({ language_id: language!.id, source });
  const run = useMutation({
    mutationFn: () => runCode(question.id, { ...body(), custom_stdin: customOn ? custom : null }),
    onSuccess: (s) => setRunId(s.id),
    onError: (err) => isClosed(err) && onClosed(errorText(err)),
  });
  const submit = useMutation({
    mutationFn: () => submitCode(question.id, body()),
    onSuccess: (s) => setSubmitId(s.id),
    onError: (err) => isClosed(err) && onClosed(errorText(err)),
  });

  if (!language) return <p className="text-sm text-red-700">No language is available for this module.</p>;
  return (
    <div className="flex flex-col gap-3">
      {question.samples.length > 0 && (
        <details open className="rounded-md border p-3 text-sm">
          <summary className="cursor-pointer font-medium">Sample cases</summary>
          {question.samples.map((s, i) => (
            <div key={i} className="mt-2 grid gap-2 md:grid-cols-2">
              <pre className="overflow-auto rounded bg-muted p-2">{s.stdin}</pre>
              <pre className="overflow-auto rounded bg-muted p-2">{s.expected_output}</pre>
            </div>
          ))}
          <p className="mt-2 text-xs text-muted-foreground">
            Your program reads standard input and prints to standard output. Submit also runs {question.hidden_case_count}{" "}
            hidden case{question.hidden_case_count === 1 ? "" : "s"}. Limits: {question.cpu_time_ms / 1000} s CPU,{" "}
            {Math.round(question.memory_kb / 1024)} MB memory.
          </p>
        </details>
      )}

      <div className="flex items-end gap-3">
        <div className="space-y-1">
          <Label htmlFor={`lang-${question.id}`}>Language</Label>
          <Select
            id={`lang-${question.id}`}
            value={language.id}
            disabled={disabled}
            onChange={(e) => {
              const next = languages.find((l) => l.id === Number(e.target.value));
              if (!next) return;
              // Swap in the new starter code unless the candidate has written their own.
              const untouched = source === starter(language);
              onChange({ language_id: next.id, source: untouched ? starter(next) : source });
            }}
          >
            {languages.map((l) => (
              <option key={l.id} value={l.id}>
                {l.display_name}
              </option>
            ))}
          </Select>
        </div>
      </div>

      <div className="overflow-hidden rounded-md border" data-testid="code-editor">
        <Editor
          height="20rem"
          language={language.monaco_mode}
          value={source}
          onChange={(v) => onChange({ language_id: language.id, source: v ?? "" })}
          options={{ readOnly: disabled, minimap: { enabled: false }, fontSize: 14, scrollBeyondLastLine: false }}
        />
      </div>

      <div className="space-y-2">
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={customOn} onChange={(e) => setCustomOn(e.target.checked)} />
          Run with my own input
        </label>
        {customOn && (
          <Textarea
            aria-label="Custom input"
            value={custom}
            onChange={(e) => setCustom(e.target.value)}
            rows={3}
            className="font-mono"
          />
        )}
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <Button variant="outline" disabled={disabled || running || run.isPending} onClick={() => run.mutate()}>
          {running ? "Running…" : "Run"}
        </Button>
        <Button disabled={disabled || submit.isPending} onClick={() => submit.mutate()}>
          Submit code
        </Button>
        {(run.error || submit.error) && (
          <p role="alert" className="text-sm text-red-700">
            {errorText(run.error ?? submit.error)}
          </p>
        )}
      </div>

      {runId && <Result title="Run" sub={runResult.data} />}
      {submitId && <Result title="Last submit" sub={submitResult.data} />}
    </div>
  );
}

function done(s: CodeSubmission | undefined) {
  return s?.status === "graded" || s?.status === "error";
}

/** Polls a run or submit every 2 s until it is graded. */
function usePolled(id: string | null) {
  return useQuery({
    queryKey: runnerKeys.submission(id ?? "none"),
    queryFn: () => getSubmission(id!),
    enabled: id !== null,
    refetchInterval: (q) => (done(q.state.data) ? false : POLL_MS),
  });
}

const STATUS_TEXT: Record<string, string> = {
  accepted: "Passed",
  wrong_answer: "Wrong answer",
  time_limit_exceeded: "Time limit exceeded",
  runtime_error: "Runtime error",
  compilation_error: "Compilation error",
  ran: "Ran",
};

function Result({ title, sub }: { title: string; sub: CodeSubmission | undefined }) {
  if (!sub || !done(sub)) {
    return (
      <p className="text-sm text-muted-foreground" role="status">
        {title}: running…
      </p>
    );
  }
  if (sub.status === "error") {
    return (
      <p className="text-sm text-red-700" role="status">
        {title}: we could not run your code ({sub.error ?? "sandbox error"}). Try again; a submit will be re-graded.
      </p>
    );
  }
  const passed = sub.cases.filter((c) => c.passed).length;
  const custom = sub.cases.every((c) => c.status === "ran");
  return (
    <section className="space-y-2 rounded-md border p-3 text-sm" data-testid={`result-${title.toLowerCase().replace(" ", "-")}`}>
      <h3 className="font-medium">
        {title}: {custom ? "finished" : `passed ${passed} of ${sub.cases.length}`}
      </h3>
      <ul className="space-y-2">
        {sub.cases.map((c) => (
          <li key={c.position} className="space-y-1">
            <div className="flex items-center gap-2">
              <span>{c.is_sample ? `Sample ${c.position + 1}` : `Hidden case ${c.position + 1}`}</span>
              <Badge variant={c.status === "ran" ? "secondary" : c.passed ? "success" : "destructive"}>
                {STATUS_TEXT[c.status] ?? c.status}
              </Badge>
              <span className="text-xs text-muted-foreground">
                {c.time_ms} ms · {Math.round(c.memory_kb / 1024)} MB
              </span>
            </div>
            {(c.stdout || c.stderr || c.compile_output) && (
              <pre className="max-h-40 overflow-auto rounded bg-muted p-2 text-xs">
                {c.compile_output || c.stdout}
                {c.stderr && `\n${c.stderr}`}
              </pre>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}
