import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

/** Window chrome around a product view: three dots and a path-only address bar. */
export function BrowserFrame({
  path,
  children,
  className,
  glow = false,
}: {
  path: string;
  children: ReactNode;
  className?: string;
  /** Slowly rotating gradient border (off under reduced motion). */
  glow?: boolean;
}) {
  return (
    <div
      className={cn(
        "relative rounded-xl p-px shadow-2xl shadow-black/10 dark:shadow-black/40",
        glow
          ? "animate-[border-spin_8s_linear_infinite] bg-[conic-gradient(from_var(--angle),var(--color-border)_0%,var(--color-brand)_12%,var(--color-border)_24%,var(--color-border)_100%)]"
          : "bg-border",
        className,
      )}
    >
      <div className="overflow-hidden rounded-[calc(var(--radius-lg)+1px)] bg-card">
        <div className="flex items-center gap-3 border-b bg-muted/50 px-4 py-2.5" aria-hidden>
          <div className="flex gap-1.5">
            <span className="size-2.5 rounded-full bg-foreground/15" />
            <span className="size-2.5 rounded-full bg-foreground/15" />
            <span className="size-2.5 rounded-full bg-foreground/15" />
          </div>
          <div className="mx-auto w-full max-w-xs truncate rounded-md bg-background px-3 py-1 text-center font-mono text-[11px] text-muted-foreground">
            {path}
          </div>
          <div className="w-10" />
        </div>
        {children}
      </div>
    </div>
  );
}
