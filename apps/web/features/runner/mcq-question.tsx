"use client";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import type { CandidateQuestion } from "./api";

/** One multiple-choice question: pick one option, or clear it. */
export function McqQuestion({
  question,
  value,
  disabled,
  onChange,
}: {
  question: CandidateQuestion;
  value: string | null;
  disabled: boolean;
  onChange: (optionId: string | null) => void;
}) {
  return (
    <fieldset className="space-y-2" disabled={disabled}>
      <legend className="sr-only">Choose one answer</legend>
      {question.options.map((o) => (
        <label
          key={o.id}
          className={cn(
            "flex cursor-pointer items-start gap-3 rounded-md border p-3 text-sm",
            value === o.id && "border-primary bg-secondary",
          )}
        >
          <input
            type="radio"
            name={`q-${question.id}`}
            value={o.id}
            checked={value === o.id}
            onChange={() => onChange(o.id)}
            className="mt-1"
          />
          <span className="whitespace-pre-wrap">{o.body}</span>
        </label>
      ))}
      {value && (
        <Button type="button" variant="ghost" size="sm" onClick={() => onChange(null)}>
          Clear my answer
        </Button>
      )}
    </fieldset>
  );
}
