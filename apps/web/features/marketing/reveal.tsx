"use client";

import { type ReactNode, useEffect, useRef } from "react";
import { cn } from "@/lib/utils";

/**
 * Fades its content up when it first scrolls into view. Content is visible by default (no JS, reduced
 * motion); the hidden start state is only applied once JS runs and motion is allowed.
 */
export function Reveal({ children, className, delay = 0 }: { children: ReactNode; className?: string; delay?: number }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = ref.current;
    if (!el || !window.matchMedia("(prefers-reduced-motion: no-preference)").matches) return;
    if (el.getBoundingClientRect().top < window.innerHeight) return; // already on screen: don't flash it
    el.dataset.reveal = "pending";
    const io = new IntersectionObserver(
      ([entry]) => {
        if (!entry?.isIntersecting) return;
        el.dataset.reveal = "in";
        io.disconnect();
      },
      // The huge top margin counts anything already scrolled past as "in", so a jump (an anchor link,
      // End key) never leaves content above the viewport hidden.
      { rootMargin: "100000px 0px -10% 0px" },
    );
    io.observe(el);
    return () => io.disconnect();
  }, []);
  return (
    <div
      ref={ref}
      style={{ transitionDelay: `${delay}ms` }}
      className={cn(
        "transition-[opacity,transform] duration-500 ease-out data-[reveal=pending]:translate-y-2 data-[reveal=pending]:opacity-0",
        className,
      )}
    >
      {children}
    </div>
  );
}

/** Calls `onIn` once when the element is mostly in view; immediately under reduced motion. */
export function useInViewOnce(onIn: () => void) {
  const ref = useRef<HTMLDivElement>(null);
  const cb = useRef(onIn);
  useEffect(() => {
    cb.current = onIn;
  });
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const io = new IntersectionObserver(
      ([entry]) => {
        if (!entry?.isIntersecting) return;
        cb.current();
        io.disconnect();
      },
      { rootMargin: "100000px 0px 0px 0px", threshold: 0.4 },
    );
    io.observe(el);
    return () => io.disconnect();
  }, []);
  return ref;
}

export function prefersReducedMotion() {
  return typeof window !== "undefined" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}
