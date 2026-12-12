import type { Metadata } from "next";
import type { ReactNode } from "react";
import { CandidateSessionProvider } from "@/features/runner/session";

export const metadata: Metadata = { title: "Your test", robots: { index: false, follow: false } };

// Every runner page opens the link first (GET /api/v1/c/:token), which sets
// the attempt cookie, so a refresh or a new tab resumes where it left off.
export default async function RunnerLayout({
  children,
  params,
}: {
  children: ReactNode;
  params: Promise<{ token: string }>;
}) {
  const { token } = await params;
  return <CandidateSessionProvider token={token}>{children}</CandidateSessionProvider>;
}
