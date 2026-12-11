"use client";

import { type FormEvent, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select } from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import type { Module } from "./api";
import { type ModuleForm, moduleFormSchema, zodFields } from "./schemas";

export function moduleToForm(m?: Module): ModuleForm {
  return {
    name: m?.name ?? "",
    type: m?.type ?? "mcq",
    complexity: m?.complexity ?? "easy",
    totalMinutes: m ? Math.round(m.total_time_sec / 60) : 30,
    tags: m?.tags.join(", ") ?? "",
    intro: m?.intro ?? "",
    shuffleQuestions: m?.settings.shuffle_questions ?? false,
    shuffleOptions: m?.settings.shuffle_options ?? false,
    pointsCorrect: m?.settings.points.correct ?? 1,
    pointsWrong: m?.settings.points.wrong ?? 0,
    pointsBlank: m?.settings.points.blank ?? 0,
  };
}

function FieldError({ message }: { message?: string }) {
  return message ? <p className="text-sm text-destructive">{message}</p> : null;
}

/**
 * Module settings: name, type (only when creating), complexity, total time,
 * tags, introduction and, for multiple choice, shuffle and points.
 */
export function ModuleFormFields({
  initial,
  creating,
  disabled,
  submitLabel,
  pending,
  serverError,
  onSubmit,
}: {
  initial: ModuleForm;
  creating?: boolean;
  disabled?: boolean;
  submitLabel: string;
  pending: boolean;
  serverError?: string | null;
  onSubmit: (v: ModuleForm) => void;
}) {
  const [form, setForm] = useState(initial);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const set = <K extends keyof ModuleForm>(k: K, v: ModuleForm[K]) => setForm((f) => ({ ...f, [k]: v }));

  function submit(e: FormEvent) {
    e.preventDefault();
    const parsed = moduleFormSchema.safeParse(form);
    if (!parsed.success) {
      setErrors(zodFields(parsed.error));
      return;
    }
    setErrors({});
    onSubmit(parsed.data);
  }

  return (
    <form onSubmit={submit} className="grid gap-4" noValidate>
      <fieldset disabled={disabled} className="grid gap-4">
        <div className="grid gap-2">
          <Label htmlFor="m-name">Name</Label>
          <Input id="m-name" value={form.name} onChange={(e) => set("name", e.target.value)} maxLength={200} />
          <FieldError message={errors.name} />
        </div>
        <div className="grid gap-4 sm:grid-cols-3">
          {creating && (
            <div className="grid gap-2">
              <Label htmlFor="m-type">Type</Label>
              <Select id="m-type" value={form.type} onChange={(e) => set("type", e.target.value as ModuleForm["type"])}>
                <option value="mcq">Multiple choice</option>
                <option value="programming">Programming</option>
              </Select>
            </div>
          )}
          <div className="grid gap-2">
            <Label htmlFor="m-complexity">Complexity</Label>
            <Select
              id="m-complexity"
              value={form.complexity}
              onChange={(e) => set("complexity", e.target.value as ModuleForm["complexity"])}
            >
              <option value="easy">Easy</option>
              <option value="medium">Medium</option>
              <option value="complex">Complex</option>
            </Select>
          </div>
          <div className="grid gap-2">
            <Label htmlFor="m-time">Total time (minutes)</Label>
            <Input
              id="m-time"
              type="number"
              min={1}
              max={1440}
              value={form.totalMinutes}
              onChange={(e) => set("totalMinutes", e.target.valueAsNumber || 0)}
            />
            <FieldError message={errors.totalMinutes} />
          </div>
        </div>
        <div className="grid gap-2">
          <Label htmlFor="m-tags">Tags (comma separated)</Label>
          <Input id="m-tags" value={form.tags} onChange={(e) => set("tags", e.target.value)} placeholder="go, arrays" />
        </div>
        {!creating && (
          <>
            <div className="grid gap-2">
              <Label htmlFor="m-intro">Introduction</Label>
              <Textarea id="m-intro" value={form.intro} onChange={(e) => set("intro", e.target.value)} rows={4} />
            </div>
            <div className="flex flex-wrap gap-6 text-sm">
              <label className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={form.shuffleQuestions}
                  onChange={(e) => set("shuffleQuestions", e.target.checked)}
                />
                Shuffle question order
              </label>
              {form.type === "mcq" && (
                <label className="flex items-center gap-2">
                  <input
                    type="checkbox"
                    checked={form.shuffleOptions}
                    onChange={(e) => set("shuffleOptions", e.target.checked)}
                  />
                  Shuffle options
                </label>
              )}
            </div>
            {form.type === "mcq" && (
              <div className="grid gap-4 sm:grid-cols-3">
                {(
                  [
                    ["pointsCorrect", "Points: correct"],
                    ["pointsWrong", "Points: wrong"],
                    ["pointsBlank", "Points: blank"],
                  ] as const
                ).map(([k, label]) => (
                  <div key={k} className="grid gap-2">
                    <Label htmlFor={`m-${k}`}>{label}</Label>
                    <Input
                      id={`m-${k}`}
                      type="number"
                      step="0.5"
                      value={form[k]}
                      onChange={(e) => set(k, e.target.valueAsNumber || 0)}
                    />
                  </div>
                ))}
              </div>
            )}
          </>
        )}
        {serverError && (
          <p role="alert" className="text-sm text-destructive">
            {serverError}
          </p>
        )}
        <div>
          <Button type="submit" disabled={pending}>
            {pending ? "Saving…" : submitLabel}
          </Button>
        </div>
      </fieldset>
    </form>
  );
}
