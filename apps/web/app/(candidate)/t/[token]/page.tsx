import type { Metadata } from "next";

export const metadata: Metadata = { title: "Your test", robots: { index: false } };

// M5 replaces this with the candidate landing page (GET /api/v1/c/:token).
export default function CandidateLandingPage() {
  return (
    <main className="flex flex-1 flex-col items-center justify-center gap-2 text-center">
      <h1 className="text-2xl font-semibold">Your test</h1>
      <p className="text-muted-foreground">The test runner is not available yet.</p>
    </main>
  );
}
