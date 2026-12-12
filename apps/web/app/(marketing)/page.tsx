import type { Metadata } from "next";
import Link from "next/link";
import { Button } from "@/components/ui/button";
import { ThemeToggle } from "@/features/theme/theme-toggle";

export const metadata: Metadata = {
  title: { absolute: "Assessment Platform: auto-graded coding tests for hiring engineers" },
};

// Placeholder until the full landing page (docs/landing-page-implementation-plan.md, PR 3).
export default function HomePage() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-3xl flex-col items-center justify-center gap-6 px-6 text-center">
      <h1 className="text-5xl font-semibold tracking-tight text-balance md:text-7xl">
        Hire engineers on the code they actually write.
      </h1>
      <Button asChild size="xl">
        <Link href="/login">Sign in</Link>
      </Button>
      <ThemeToggle />
    </main>
  );
}
