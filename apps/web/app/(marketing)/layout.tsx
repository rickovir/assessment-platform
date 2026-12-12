import type { ReactNode } from "react";

// Public pages. `.theme-scope` makes them follow the visitor's light/dark preference (globals.css).
export default function MarketingLayout({ children }: { children: ReactNode }) {
  return (
    <div className="theme-scope min-h-dvh scroll-smooth bg-background text-foreground [color-scheme:light] dark:[color-scheme:dark]">
      <a
        href="#content"
        className="sr-only z-50 rounded-md bg-background px-4 py-2 focus:not-sr-only focus:fixed focus:top-3 focus:left-3 focus:ring-2 focus:ring-brand"
      >
        Skip to content
      </a>
      {children}
    </div>
  );
}
