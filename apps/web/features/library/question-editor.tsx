"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, useState } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import {
  type Language,
  type Question,
  type TestCaseInput,
  useDeleteQuestion,
  useLanguages,
  useModule,
  useQuestion,
  useReplaceTestCases,
  useUpdateQuestion,
  useVerifyQuestion,
} from "./api";
import { VerifyBadge } from "./badges";
import {
  type McqForm,
  type ProgrammingForm,
  errorMessage,
  mcqFormSchema,
  programmingFormSchema,
  testCasesSchema,
  zodFields,
} from "./schemas";

const LABELS = ["A", "B", "C", "D", "E"];

function FieldError({ message }: { message?: string }) {
  return message ? <p className="text-sm text-destructive">{message}</p> : null;
}

/** /library/[id]/questions/[qid]: one form per module type. */
export function QuestionEditor({ moduleId, questionId }: { moduleId: string; questionId: string }) {
  const router = useRouter();
  const mod = useModule(moduleId);
  const question = useQuestion(questionId);
  const del = useDeleteQuestion(questionId, moduleId);

  if (mod.isPending || question.isPending) return <p className="text-muted-foreground">Loading question…</p>;
  if (mod.error || question.error) return <p className="text-destructive">{errorMessage(mod.error ?? question.error)}</p>;
  const q = question.data;
  const readOnly = Boolean(mod.data.locked_at || mod.data.archived_at);

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-6">
      <div>
        <Link href={`/library/${moduleId}`} className="text-sm text-muted-foreground hover:underline">
          ← {mod.data.name}
        </Link>
      </div>
      <header className="flex flex-wrap items-center justify-between gap-4">
        <h1 className="text-2xl font-semibold">Question {q.position + 1}</h1>
        {!readOnly && (
          <Button
            variant="outline"
            disabled={del.isPending}
            onClick={() => {
              if (window.confirm("Delete this question?")) {
                del.mutate(undefined, { onSuccess: () => router.push(`/library/${moduleId}`) });
              }
            }}
          >
            Delete
          </Button>
        )}
      </header>
      {del.error && <p className="text-sm text-destructive">{errorMessage(del.error)}</p>}
      {readOnly && (
        <p className="rounded-md border border-dashed p-3 text-sm text-muted-foreground">
          This module is locked or archived, so its questions can&apos;t be edited. Copy the module to make changes.
        </p>
      )}
      {q.type === "mcq" ? (
        <McqEditor key={q.updated_at} question={q} readOnly={readOnly} />
      ) : (
        <ProgrammingEditor question={q} readOnly={readOnly} />
      )}
    </div>
  );
}

// ---------- multiple choice ----------

function McqEditor({ question: q, readOnly }: { question: Question; readOnly: boolean }) {
  const update = useUpdateQuestion(q.id);
  const [form, setForm] = useState<McqForm>({
    body: q.body,
    imageUrl: q.image_url ?? "",
    maxScore: q.max_score,
    explanation: q.explanation,
    options: q.options.length
      ? q.options.map((o) => ({ body: o.body, isCorrect: o.is_correct }))
      : [
          { body: "", isCorrect: true },
          { body: "", isCorrect: false },
        ],
  });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [saved, setSaved] = useState(false);

  function setOption(i: number, patch: Partial<McqForm["options"][number]>) {
    setForm((f) => ({
      ...f,
      options: f.options.map((o, j) =>
        j === i ? { ...o, ...patch } : patch.isCorrect ? { ...o, isCorrect: false } : o,
      ),
    }));
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    const parsed = mcqFormSchema.safeParse(form);
    if (!parsed.success) {
      setErrors(zodFields(parsed.error));
      return;
    }
    setErrors({});
    const v = parsed.data;
    update.mutate(
      {
        body: v.body,
        image_url: v.imageUrl,
        max_score: v.maxScore,
        explanation: v.explanation,
        options: v.options.map((o) => ({ body: o.body, is_correct: o.isCorrect })),
      },
      { onSuccess: () => setSaved(true) },
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Multiple choice</CardTitle>
      </CardHeader>
      <CardContent>
        <form onSubmit={submit} onChange={() => setSaved(false)} className="grid gap-4" noValidate>
          <fieldset disabled={readOnly} className="grid gap-4">
            <QuestionTextFields
              body={form.body}
              imageUrl={form.imageUrl}
              errors={errors}
              onBody={(body) => setForm((f) => ({ ...f, body }))}
              onImage={(imageUrl) => setForm((f) => ({ ...f, imageUrl }))}
            />
            <div className="grid gap-2">
              <Label>Options (select the correct one)</Label>
              {form.options.map((o, i) => (
                <div key={i} className="flex items-center gap-2">
                  <input
                    type="radio"
                    name="correct"
                    aria-label={`Option ${LABELS[i]} is correct`}
                    checked={o.isCorrect}
                    onChange={() => setOption(i, { isCorrect: true })}
                  />
                  <span className="w-4 font-medium">{LABELS[i]}</span>
                  <Input
                    aria-label={`Option ${LABELS[i]}`}
                    value={o.body}
                    onChange={(e) => setOption(i, { body: e.target.value })}
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={form.options.length <= 2}
                    onClick={() => setForm((f) => ({ ...f, options: f.options.filter((_, j) => j !== i) }))}
                  >
                    Remove
                  </Button>
                </div>
              ))}
              <FieldError message={errors.options ?? Object.entries(errors).find(([k]) => k.startsWith("options."))?.[1]} />
              {form.options.length < 5 && (
                <div>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => setForm((f) => ({ ...f, options: [...f.options, { body: "", isCorrect: false }] }))}
                  >
                    Add option
                  </Button>
                </div>
              )}
            </div>
            <div className="grid gap-4 sm:grid-cols-[160px_1fr]">
              <div className="grid gap-2">
                <Label htmlFor="q-score">Points if correct</Label>
                <Input
                  id="q-score"
                  type="number"
                  step="0.5"
                  min={0}
                  value={form.maxScore}
                  onChange={(e) => setForm((f) => ({ ...f, maxScore: e.target.valueAsNumber || 0 }))}
                />
              </div>
              <div className="grid gap-2">
                <Label htmlFor="q-expl">Explanation (shown to recruiters only)</Label>
                <Textarea
                  id="q-expl"
                  rows={2}
                  value={form.explanation}
                  onChange={(e) => setForm((f) => ({ ...f, explanation: e.target.value }))}
                />
              </div>
            </div>
            <SaveRow pending={update.isPending} saved={saved} error={update.error} />
          </fieldset>
        </form>
      </CardContent>
    </Card>
  );
}

// ---------- programming ----------

function ProgrammingEditor({ question: q, readOnly }: { question: Question; readOnly: boolean }) {
  const languages = useLanguages();
  if (languages.isPending) return <p className="text-muted-foreground">Loading languages…</p>;
  if (languages.error) return <p className="text-destructive">{errorMessage(languages.error)}</p>;
  const langs = languages.data.items;
  return (
    <>
      <ProgrammingSettings key={`s-${q.updated_at}`} question={q} languages={langs} readOnly={readOnly} />
      <TestCasesEditor key={`c-${q.test_cases.map((c) => c.id).join()}`} question={q} readOnly={readOnly} />
      <VerifyPanel question={q} readOnly={readOnly} />
    </>
  );
}

function ProgrammingSettings({
  question: q,
  languages,
  readOnly,
}: {
  question: Question;
  languages: Language[];
  readOnly: boolean;
}) {
  const update = useUpdateQuestion(q.id);
  const [form, setForm] = useState<ProgrammingForm>({
    body: q.body,
    imageUrl: q.image_url ?? "",
    referenceLanguageId: q.reference_language_id ?? languages[0]?.id ?? 0,
    referenceSource: q.reference_source,
    starterCode: q.starter_code,
    compareMode: q.compare_mode,
    cpuTimeMs: q.cpu_time_ms ?? 0,
    memoryMb: q.memory_kb ? Math.round(q.memory_kb / 1024) : 0,
  });
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [saved, setSaved] = useState(false);
  const set = <K extends keyof ProgrammingForm>(k: K, v: ProgrammingForm[K]) => setForm((f) => ({ ...f, [k]: v }));

  function submit(e: FormEvent) {
    e.preventDefault();
    const parsed = programmingFormSchema.safeParse(form);
    if (!parsed.success) {
      setErrors(zodFields(parsed.error));
      return;
    }
    setErrors({});
    const v = parsed.data;
    update.mutate(
      {
        body: v.body,
        image_url: v.imageUrl,
        reference_language_id: v.referenceLanguageId,
        reference_source: v.referenceSource,
        starter_code: v.starterCode,
        compare_mode: v.compareMode,
        cpu_time_ms: v.cpuTimeMs,
        memory_kb: v.memoryMb * 1024,
      },
      { onSuccess: () => setSaved(true) },
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Programming question</CardTitle>
      </CardHeader>
      <CardContent>
        <form onSubmit={submit} onChange={() => setSaved(false)} className="grid gap-4" noValidate>
          <fieldset disabled={readOnly} className="grid gap-4">
            <QuestionTextFields
              body={form.body}
              imageUrl={form.imageUrl}
              errors={errors}
              onBody={(body) => set("body", body)}
              onImage={(imageUrl) => set("imageUrl", imageUrl)}
            />
            <p className="text-sm text-muted-foreground">
              The candidate&apos;s program reads stdin and prints to stdout. Score: the sum of the weights of the
              passed test cases ({q.max_score} points now).
            </p>
            <div className="grid gap-4 sm:grid-cols-3">
              <div className="grid gap-2">
                <Label htmlFor="q-cpu">CPU time limit (ms, 0 = 2,000)</Label>
                <Input
                  id="q-cpu"
                  type="number"
                  min={0}
                  max={15000}
                  value={form.cpuTimeMs}
                  onChange={(e) => set("cpuTimeMs", e.target.valueAsNumber || 0)}
                />
                <FieldError message={errors.cpuTimeMs} />
              </div>
              <div className="grid gap-2">
                <Label htmlFor="q-mem">Memory limit (MB, 0 = 64)</Label>
                <Input
                  id="q-mem"
                  type="number"
                  min={0}
                  max={512}
                  value={form.memoryMb}
                  onChange={(e) => set("memoryMb", e.target.valueAsNumber || 0)}
                />
                <FieldError message={errors.memoryMb} />
              </div>
              <div className="grid gap-2">
                <Label htmlFor="q-compare">Output comparison</Label>
                <Select
                  id="q-compare"
                  value={form.compareMode}
                  onChange={(e) => set("compareMode", e.target.value as ProgrammingForm["compareMode"])}
                >
                  <option value="trimmed">Ignore trailing whitespace</option>
                  <option value="exact">Exact</option>
                </Select>
              </div>
            </div>
            <div className="grid gap-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <Label htmlFor="q-ref">Reference solution</Label>
                <Select
                  aria-label="Reference solution language"
                  className="w-56"
                  value={form.referenceLanguageId}
                  onChange={(e) => set("referenceLanguageId", Number(e.target.value))}
                >
                  {languages.map((l) => (
                    <option key={l.id} value={l.id}>
                      {l.display_name}
                    </option>
                  ))}
                </Select>
              </div>
              <Textarea
                id="q-ref"
                rows={10}
                spellCheck={false}
                className="font-mono"
                value={form.referenceSource}
                onChange={(e) => set("referenceSource", e.target.value)}
              />
              <FieldError message={errors.referenceSource ?? errors.referenceLanguageId} />
            </div>
            <details className="grid gap-2">
              <summary className="cursor-pointer text-sm font-medium">Starter code per language</summary>
              {languages.map((l) => (
                <div key={l.id} className="mt-2 grid gap-2">
                  <Label htmlFor={`q-starter-${l.slug}`}>{l.display_name}</Label>
                  <Textarea
                    id={`q-starter-${l.slug}`}
                    rows={5}
                    spellCheck={false}
                    className="font-mono"
                    value={form.starterCode[l.slug] ?? ""}
                    onChange={(e) => set("starterCode", { ...form.starterCode, [l.slug]: e.target.value })}
                  />
                </div>
              ))}
            </details>
            <SaveRow
              pending={update.isPending}
              saved={saved}
              error={update.error}
              note="Changing the reference solution, limits or comparison resets Verify."
            />
          </fieldset>
        </form>
      </CardContent>
    </Card>
  );
}

type CaseRow = Required<TestCaseInput>;

function TestCasesEditor({ question: q, readOnly }: { question: Question; readOnly: boolean }) {
  const replace = useReplaceTestCases(q.id);
  const [cases, setCases] = useState<CaseRow[]>(
    q.test_cases.map((c) => ({ stdin: c.stdin, expected_output: c.expected_output, weight: c.weight, is_sample: c.is_sample })),
  );
  const [error, setError] = useState<string | null>(null);
  const setCase = (i: number, patch: Partial<CaseRow>) =>
    setCases((cs) => cs.map((c, j) => (j === i ? { ...c, ...patch } : c)));

  function save() {
    const parsed = testCasesSchema.safeParse(cases);
    if (!parsed.success) {
      setError(Object.values(zodFields(parsed.error))[0] ?? "Check the test cases");
      return;
    }
    setError(null);
    replace.mutate(parsed.data);
  }

  const samples = cases.filter((c) => c.is_sample).length;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Test cases</CardTitle>
      </CardHeader>
      <CardContent className="grid gap-4">
        <p className="text-sm text-muted-foreground">
          Sample cases show their input and output to the candidate; hidden cases show only pass or fail. Recommended:
          1 sample and 9 hidden. At most 20.
        </p>
        <fieldset disabled={readOnly} className="grid gap-3">
          {cases.map((c, i) => (
            <div key={i} className="grid gap-2 rounded-md border p-3">
              <div className="flex flex-wrap items-center gap-4 text-sm">
                <span className="font-medium">Case {i + 1}</span>
                <label className="flex items-center gap-2">
                  <input type="checkbox" checked={c.is_sample} onChange={(e) => setCase(i, { is_sample: e.target.checked })} />
                  Sample
                </label>
                <label className="flex items-center gap-2">
                  Weight
                  <Input
                    type="number"
                    className="w-24"
                    min={0.5}
                    step="0.5"
                    value={c.weight}
                    onChange={(e) => setCase(i, { weight: e.target.valueAsNumber || 0 })}
                  />
                </label>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  className="ml-auto"
                  onClick={() => setCases((cs) => cs.filter((_, j) => j !== i))}
                >
                  Remove
                </Button>
              </div>
              <div className="grid gap-2 sm:grid-cols-2">
                <Textarea
                  aria-label={`Case ${i + 1} input`}
                  placeholder="stdin"
                  rows={3}
                  spellCheck={false}
                  className="font-mono"
                  value={c.stdin}
                  onChange={(e) => setCase(i, { stdin: e.target.value })}
                />
                <Textarea
                  aria-label={`Case ${i + 1} expected output`}
                  placeholder="expected output"
                  rows={3}
                  spellCheck={false}
                  className="font-mono"
                  value={c.expected_output}
                  onChange={(e) => setCase(i, { expected_output: e.target.value })}
                />
              </div>
            </div>
          ))}
          <div className="flex flex-wrap items-center gap-3">
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={cases.length >= 20}
              onClick={() =>
                setCases((cs) => [...cs, { stdin: "", expected_output: "", weight: 1, is_sample: cs.length === 0 }])
              }
            >
              Add case
            </Button>
            <Button type="button" size="sm" disabled={replace.isPending} onClick={save}>
              {replace.isPending ? "Saving…" : "Save test cases"}
            </Button>
            <span className="text-sm text-muted-foreground">
              {cases.length} cases, {samples} sample
            </span>
          </div>
          {(error || replace.error) && (
            <p role="alert" className="text-sm text-destructive">
              {error ?? errorMessage(replace.error)}
            </p>
          )}
        </fieldset>
      </CardContent>
    </Card>
  );
}

function VerifyPanel({ question: q, readOnly }: { question: Question; readOnly: boolean }) {
  const verify = useVerifyQuestion(q.id);
  const v = q.verification;
  return (
    <Card>
      <CardHeader className="flex flex-row items-center justify-between gap-4">
        <div className="flex items-center gap-3">
          <CardTitle>Verify</CardTitle>
          <VerifyBadge status={v.status} />
        </div>
        {!readOnly && (
          <Button size="sm" disabled={verify.isPending || v.status === "pending"} onClick={() => verify.mutate()}>
            {v.status === "pending" ? "Running…" : "Run Verify"}
          </Button>
        )}
      </CardHeader>
      <CardContent className="grid gap-3">
        <p className="text-sm text-muted-foreground">
          Runs the saved reference solution against every saved test case in the sandbox. A module can be used in a
          test only when every programming question has passed.
        </p>
        {verify.error && <p className="text-sm text-destructive">{errorMessage(verify.error)}</p>}
        {v.message && <p className="text-sm text-destructive">{v.message}</p>}
        {v.cases.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="text-muted-foreground">
                <tr>
                  <th className="py-1 pr-4 font-medium">Case</th>
                  <th className="py-1 pr-4 font-medium">Result</th>
                  <th className="py-1 pr-4 font-medium">Time</th>
                  <th className="py-1 pr-4 font-medium">Memory</th>
                  <th className="py-1 font-medium">Output</th>
                </tr>
              </thead>
              <tbody>
                {v.cases.map((c) => (
                  <tr key={c.position} className="border-t align-top">
                    <td className="py-1 pr-4">
                      {c.position + 1}
                      {c.is_sample ? " (sample)" : ""}
                    </td>
                    <td className={c.status === "accepted" ? "py-1 pr-4 text-success" : "py-1 pr-4 text-destructive"}>
                      {c.status.replaceAll("_", " ")}
                    </td>
                    <td className="py-1 pr-4">{c.time_ms} ms</td>
                    <td className="py-1 pr-4">{Math.round(c.memory_kb / 1024)} MB</td>
                    <td className="py-1">
                      <pre className="max-h-32 max-w-md overflow-auto font-mono text-xs whitespace-pre-wrap">
                        {c.compile_output || c.stderr || c.stdout}
                      </pre>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

// ---------- shared ----------

function QuestionTextFields({
  body,
  imageUrl,
  errors,
  onBody,
  onImage,
}: {
  body: string;
  imageUrl: string;
  errors: Record<string, string>;
  onBody: (v: string) => void;
  onImage: (v: string) => void;
}) {
  return (
    <>
      <div className="grid gap-2">
        <Label htmlFor="q-body">Question</Label>
        <Textarea id="q-body" rows={6} value={body} onChange={(e) => onBody(e.target.value)} />
        <FieldError message={errors.body} />
      </div>
      <div className="grid gap-2">
        <Label htmlFor="q-image">Image URL (optional)</Label>
        <Input id="q-image" value={imageUrl} onChange={(e) => onImage(e.target.value)} placeholder="https://" />
        <FieldError message={errors.imageUrl} />
      </div>
    </>
  );
}

function SaveRow({ pending, saved, error, note }: { pending: boolean; saved: boolean; error: unknown; note?: string }) {
  return (
    <div className="flex flex-wrap items-center gap-3">
      <Button type="submit" disabled={pending}>
        {pending ? "Saving…" : "Save"}
      </Button>
      {saved && <span className="text-sm text-muted-foreground">Saved</span>}
      {note && <span className="text-sm text-muted-foreground">{note}</span>}
      {error ? (
        <p role="alert" className="w-full text-sm text-destructive">
          {errorMessage(error)}
        </p>
      ) : null}
    </div>
  );
}
