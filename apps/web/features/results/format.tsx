import { Badge } from "@/components/ui/badge";
import type { AttemptStatus, ModuleProgress } from "./api";

/** A percent with up to two decimals, or a dash when there is none yet. */
export function formatScore(v: number | null | undefined): string {
  if (v === null || v === undefined) return "–";
  return `${Number(v.toFixed(2))}%`;
}

export function formatPoints(v: number | null | undefined): string {
  return v === null || v === undefined ? "–" : String(Number(v.toFixed(2)));
}

export function formatDuration(sec: number): string {
  if (sec < 60) return `${sec}s`;
  const m = Math.floor(sec / 60);
  if (m < 60) return `${m}m ${sec % 60}s`;
  return `${Math.floor(m / 60)}h ${m % 60}m`;
}

export function PassBadge({ passed }: { passed: boolean | null }) {
  if (passed === null) return null;
  return <Badge variant={passed ? "success" : "destructive"}>{passed ? "Pass" : "Fail"}</Badge>;
}

const attemptLabels: Record<AttemptStatus, string> = { in_progress: "In progress", finished: "Finished" };

export function AttemptStatusBadge({ status }: { status: AttemptStatus }) {
  return <Badge variant={status === "finished" ? "secondary" : "outline"}>{attemptLabels[status]}</Badge>;
}

const moduleLabels: Record<ModuleProgress, string> = {
  not_started: "Not started",
  in_progress: "In progress",
  submitted: "Submitted",
};

export function ModuleStatusLabel({ status }: { status: ModuleProgress }) {
  return <span className="text-xs text-muted-foreground">{moduleLabels[status]}</span>;
}

/** Five stars; read-only unless onChange is given. Clicking the current rating clears it. */
export function Stars({
  value,
  onChange,
  disabled,
}: {
  value: number | null;
  onChange?: (v: number | null) => void;
  disabled?: boolean;
}) {
  if (!onChange) {
    if (value === null) return <span className="text-muted-foreground">–</span>;
    return (
      <span aria-label={`${value} of 5`} className="whitespace-nowrap text-amber-500">
        {"★".repeat(value)}
        <span className="text-muted-foreground/40">{"★".repeat(5 - value)}</span>
      </span>
    );
  }
  return (
    <div role="radiogroup" aria-label="Rating" className="flex gap-1">
      {[1, 2, 3, 4, 5].map((n) => (
        <button
          key={n}
          type="button"
          role="radio"
          aria-checked={value === n}
          aria-label={`${n} of 5`}
          disabled={disabled}
          onClick={() => onChange(value === n ? null : n)}
          className={`text-2xl leading-none ${value !== null && n <= value ? "text-amber-500" : "text-muted-foreground/40"} hover:text-amber-400 disabled:opacity-50`}
        >
          ★
        </button>
      ))}
    </div>
  );
}
