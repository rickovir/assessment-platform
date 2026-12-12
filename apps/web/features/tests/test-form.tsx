"use client";

import { useRouter } from "next/navigation";
import { type FormEvent, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import { type Module, useLanguages, useModules } from "@/features/library/api";
import { errorMessage, zodFields } from "@/features/library/schemas";
import { plural } from "@/lib/utils";
import { type TestDetail, type TestModuleInput, useCreateTest, useSaveTest } from "./api";
import { type TestForm, type TestModuleRow, testFormSchema, toLocalInput } from "./schemas";

function FieldError({ message }: { message?: string }) {
  return message ? <p className="text-sm text-destructive">{message}</p> : null;
}

export function testToForm(t?: TestDetail): TestForm {
  const week = new Date(Date.now() + 7 * 24 * 3600_000);
  week.setHours(17, 0, 0, 0);
  return {
    name: t?.name ?? "",
    intro: t?.intro ?? "",
    deadline: toLocalInput(t ? new Date(t.deadline_at) : week),
    sequential: t?.sequential ?? false,
    modules:
      t?.modules.map((m) => ({
        moduleId: m.module_id,
        name: m.module.name,
        type: m.module.type,
        timeLimitMinutes: Math.round(m.time_limit_sec / 60),
        passingGrade: m.passing_grade,
        languageIds: m.allowed_language_ids,
      })) ?? [],
  };
}

function moduleRow(m: Module, allLanguageIds: number[]): TestModuleRow {
  return {
    moduleId: m.id,
    name: m.name,
    type: m.type,
    timeLimitMinutes: Math.max(1, Math.round(m.total_time_sec / 60)),
    passingGrade: 50,
    languageIds: m.type === "programming" ? allLanguageIds : [],
  };
}

function toInputs(rows: TestModuleRow[]): TestModuleInput[] {
  return rows.map((r) => ({
    module_id: r.moduleId,
    time_limit_sec: r.timeLimitMinutes * 60,
    passing_grade: r.passingGrade,
    ...(r.type === "programming" ? { allowed_language_ids: r.languageIds } : {}),
  }));
}

/**
 * The one-form test builder: name, introduction, deadline, order and the
 * modules with their time limit, passing grade and languages. Once a test is
 * published only name, introduction and deadline can change.
 */
export function TestFormView({ test }: { test?: TestDetail }) {
  const router = useRouter();
  const published = test ? test.status !== "draft" : false;
  const [form, setForm] = useState(() => testToForm(test));
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [pick, setPick] = useState("");
  const modules = useModules({});
  const languages = useLanguages();
  const create = useCreateTest();
  const save = useSaveTest(test?.id ?? "");
  const mutation = test ? save : create;

  const set = <K extends keyof TestForm>(k: K, v: TestForm[K]) => setForm((f) => ({ ...f, [k]: v }));
  const setRow = (i: number, patch: Partial<TestModuleRow>) =>
    setForm((f) => ({ ...f, modules: f.modules.map((r, j) => (j === i ? { ...r, ...patch } : r)) }));
  const move = (i: number, d: -1 | 1) =>
    setForm((f) => {
      const next = [...f.modules];
      const a = next[i];
      const b = next[i + d];
      if (!a || !b) return f;
      next[i] = b;
      next[i + d] = a;
      return { ...f, modules: next };
    });

  const allLanguageIds = languages.data?.items.map((l) => l.id) ?? [];
  const chosen = new Set(form.modules.map((r) => r.moduleId));
  const available = modules.data?.items.filter((m) => !m.archived_at && !chosen.has(m.id)) ?? [];

  function addModule() {
    const m = available.find((x) => x.id === pick);
    if (!m) return;
    set("modules", [...form.modules, moduleRow(m, allLanguageIds)]);
    setPick("");
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    const parsed = testFormSchema.safeParse(form);
    if (!parsed.success) {
      setErrors(zodFields(parsed.error));
      return;
    }
    setErrors({});
    const v = parsed.data;
    const deadline_at = new Date(v.deadline).toISOString();
    if (!test) {
      create.mutate(
        { name: v.name, intro: v.intro, deadline_at, sequential: v.sequential, modules: toInputs(v.modules) },
        { onSuccess: (t) => router.push(`/tests/${t.id}`) },
      );
      return;
    }
    save.mutate(
      {
        fields: published
          ? { name: v.name, intro: v.intro, deadline_at }
          : { name: v.name, intro: v.intro, deadline_at, sequential: v.sequential },
        modules: published ? undefined : toInputs(v.modules),
      },
      { onSuccess: () => router.push(`/tests/${test.id}`) },
    );
  }

  return (
    <form onSubmit={submit} className="grid gap-6" noValidate>
      <div className="grid gap-2">
        <Label htmlFor="t-name">Name</Label>
        <Input id="t-name" value={form.name} onChange={(e) => set("name", e.target.value)} maxLength={200} />
        <FieldError message={errors.name} />
      </div>
      <div className="grid gap-2">
        <Label htmlFor="t-intro">Introduction for candidates</Label>
        <Textarea id="t-intro" value={form.intro} onChange={(e) => set("intro", e.target.value)} rows={4} />
        <FieldError message={errors.intro} />
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <div className="grid gap-2">
          <Label htmlFor="t-deadline">Deadline</Label>
          <Input
            id="t-deadline"
            type="datetime-local"
            value={form.deadline}
            onChange={(e) => set("deadline", e.target.value)}
          />
          <FieldError message={errors.deadline} />
        </div>
        <label className="flex items-center gap-2 self-end pb-2 text-sm">
          <input
            type="checkbox"
            checked={form.sequential}
            disabled={published}
            onChange={(e) => set("sequential", e.target.checked)}
          />
          Candidates take the modules in order
        </label>
      </div>

      <fieldset disabled={published} className="grid gap-3">
        <legend className="mb-2 font-medium">Modules</legend>
        {published && (
          <p className="text-sm text-muted-foreground">The test is published: its modules can no longer change.</p>
        )}
        {form.modules.length === 0 && <p className="text-sm text-muted-foreground">No modules yet.</p>}
        <ol className="grid gap-3">
          {form.modules.map((r, i) => (
            <li key={r.moduleId} className="grid gap-3 rounded-lg border p-4">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-sm text-muted-foreground">{i + 1}.</span>
                <span className="font-medium">{r.name}</span>
                <span className="text-xs text-muted-foreground">
                  {r.type === "mcq" ? "Multiple choice" : "Programming"}
                </span>
                <span className="ml-auto flex gap-1">
                  <Button type="button" variant="ghost" size="sm" disabled={i === 0} onClick={() => move(i, -1)}>
                    Up
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={i === form.modules.length - 1}
                    onClick={() => move(i, 1)}
                  >
                    Down
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() => set("modules", form.modules.filter((_, j) => j !== i))}
                  >
                    Remove
                  </Button>
                </span>
              </div>
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="grid gap-2">
                  <Label htmlFor={`t-time-${i}`}>Time limit (minutes)</Label>
                  <Input
                    id={`t-time-${i}`}
                    type="number"
                    min={1}
                    max={1440}
                    value={r.timeLimitMinutes}
                    onChange={(e) => setRow(i, { timeLimitMinutes: e.target.valueAsNumber || 0 })}
                  />
                  <FieldError message={errors[`modules.${i}.timeLimitMinutes`]} />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor={`t-grade-${i}`}>Passing grade (%)</Label>
                  <Input
                    id={`t-grade-${i}`}
                    type="number"
                    min={0}
                    max={100}
                    value={r.passingGrade}
                    onChange={(e) => setRow(i, { passingGrade: e.target.valueAsNumber || 0 })}
                  />
                  <FieldError message={errors[`modules.${i}.passingGrade`]} />
                </div>
              </div>
              {r.type === "programming" && (
                <div className="grid gap-2">
                  <span className="text-sm font-medium">Allowed languages</span>
                  <div className="flex flex-wrap gap-4 text-sm">
                    {languages.data?.items.map((l) => (
                      <label key={l.id} className="flex items-center gap-2">
                        <input
                          type="checkbox"
                          checked={r.languageIds.includes(l.id)}
                          onChange={(e) =>
                            setRow(i, {
                              languageIds: e.target.checked
                                ? [...r.languageIds, l.id].sort((a, b) => a - b)
                                : r.languageIds.filter((x) => x !== l.id),
                            })
                          }
                        />
                        {l.display_name}
                      </label>
                    ))}
                  </div>
                  <FieldError message={errors[`modules.${i}.languageIds`]} />
                </div>
              )}
            </li>
          ))}
        </ol>
        {!published && (
          <div className="flex flex-wrap items-end gap-2">
            <div className="grid min-w-64 flex-1 gap-2">
              <Label htmlFor="t-add">Add a module from the library</Label>
              <Select id="t-add" value={pick} onChange={(e) => setPick(e.target.value)}>
                <option value="">{modules.isPending ? "Loading modules…" : "Choose a module"}</option>
                {available.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.name} ({m.type === "mcq" ? "multiple choice" : "programming"}, {plural(m.question_count, "question")})
                  </option>
                ))}
              </Select>
            </div>
            <Button type="button" variant="outline" disabled={!pick} onClick={addModule}>
              Add
            </Button>
          </div>
        )}
        <FieldError message={errors.modules} />
      </fieldset>

      {mutation.error && (
        <p role="alert" className="text-sm text-destructive">
          {errorMessage(mutation.error)}
        </p>
      )}
      <div className="flex gap-2">
        <Button type="submit" disabled={mutation.isPending}>
          {mutation.isPending ? "Saving…" : test ? "Save" : "Create test"}
        </Button>
        <Button type="button" variant="ghost" onClick={() => router.back()}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
