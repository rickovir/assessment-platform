import type { ReactNode } from "react";

// Candidate area: no dashboard chrome. The runner (M5) is a client-side app
// under this layout, so timers, autosave and the editor live in the browser.
export default function CandidateLayout({ children }: { children: ReactNode }) {
  return <div className="mx-auto flex min-h-dvh max-w-5xl flex-col p-4 md:p-8">{children}</div>;
}
