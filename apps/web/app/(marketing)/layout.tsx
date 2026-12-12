import type { ReactNode } from "react";

// Public pages. `.theme-scope` makes them follow the visitor's light/dark preference (globals.css).
export default function MarketingLayout({ children }: { children: ReactNode }) {
  return <div className="theme-scope min-h-dvh bg-background text-foreground">{children}</div>;
}
