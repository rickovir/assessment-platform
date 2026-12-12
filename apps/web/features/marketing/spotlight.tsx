"use client";

import { type ReactNode, useRef } from "react";
import { cn } from "@/lib/utils";

/** A card whose soft brand highlight follows the mouse. No effect on touch or under reduced motion. */
export function Spotlight({ children, className }: { children: ReactNode; className?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const frame = useRef(0);
  return (
    <div
      ref={ref}
      onPointerMove={(e) => {
        if (e.pointerType !== "mouse") return;
        const el = ref.current;
        if (!el) return;
        const { clientX, clientY } = e;
        cancelAnimationFrame(frame.current);
        frame.current = requestAnimationFrame(() => {
          const r = el.getBoundingClientRect();
          el.style.setProperty("--x", `${clientX - r.left}px`);
          el.style.setProperty("--y", `${clientY - r.top}px`);
        });
      }}
      className={cn(
        "group relative overflow-hidden rounded-xl border bg-card text-card-foreground transition-colors hover:border-brand/30",
        "before:pointer-events-none before:absolute before:inset-0 before:opacity-0 before:transition-opacity before:duration-300 hover:before:opacity-100 motion-reduce:before:hidden",
        "before:bg-[radial-gradient(400px_circle_at_var(--x,50%)_var(--y,50%),color-mix(in_oklch,var(--color-brand)_12%,transparent),transparent_70%)]",
        className,
      )}
    >
      {children}
    </div>
  );
}
