"use client";

import { useState } from "react";
import { CaseRow } from "./previews";
import { prefersReducedMotion, useInViewOnce } from "./reveal";

const SOURCE = `def two_sum(nums, target):
    seen = {}
    for i, n in enumerate(nums):
        if target - n in seen:
            return [seen[target - n], i]
        seen[n] = i`;

const CASES = [
  { name: "Finds a pair in a small list", ok: true },
  { name: "Handles negative numbers", ok: true },
  { name: "Uses each element once", ok: true },
  { name: "Large input within 2s", ok: false },
] as const;

/**
 * Types a short solution, then ticks the test cases one by one, once, when scrolled into view.
 * Server-rendered in its final state, so there is no layout shift and nothing hidden without JS.
 */
export function CodeResultTile() {
  const [typed, setTyped] = useState(SOURCE.length);
  const [cases, setCases] = useState<number>(CASES.length);
  const ref = useInViewOnce(() => {
    if (prefersReducedMotion()) return;
    setTyped(0);
    setCases(0);
    let n = 0;
    const typing = setInterval(() => {
      n += 3;
      setTyped(Math.min(n, SOURCE.length));
      if (n >= SOURCE.length) {
        clearInterval(typing);
        let c = 0;
        const ticking = setInterval(() => {
          c += 1;
          setCases(c);
          if (c >= CASES.length) clearInterval(ticking);
        }, 280);
      }
    }, 30);
  });

  return (
    <div ref={ref} aria-hidden className="grid gap-3 sm:grid-cols-[1.2fr_1fr]">
      <pre className="relative min-h-40 overflow-hidden rounded-lg border bg-background p-3 font-mono text-[11px] leading-relaxed">
        {/* Full text keeps the box's size; the typed part is drawn on top. */}
        <code className="invisible">{SOURCE}</code>
        <code className="absolute inset-3">
          {SOURCE.slice(0, typed)}
          {typed < SOURCE.length && <span className="ml-px inline-block h-3 w-1.5 translate-y-0.5 animate-pulse bg-brand" />}
        </code>
      </pre>
      <div className="grid content-start gap-1.5">
        {CASES.map((c, i) => (
          <CaseRow
            key={c.name}
            {...c}
            className={i < cases ? "opacity-100 transition-opacity duration-300" : "opacity-0"}
          />
        ))}
      </div>
    </div>
  );
}
