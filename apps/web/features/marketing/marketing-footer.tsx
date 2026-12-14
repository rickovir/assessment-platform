import { ThemeToggle } from "@/features/theme/theme-toggle";
import { PHOTOS, SITE } from "./content";
import { Wordmark } from "./marketing-nav";

export function MarketingFooter() {
  const photographers = [...new Set(Object.values(PHOTOS).flatMap((p) => (p ? [p.by] : [])))];
  return (
    <footer className="border-t">
      <div className="mx-auto flex max-w-6xl flex-col gap-6 px-6 py-10 text-sm text-muted-foreground md:flex-row md:items-center">
        <Wordmark className="text-foreground" />
        <span>© {new Date().getFullYear()}</span>
        {SITE.legal.length > 0 && (
          <nav aria-label="Legal" className="flex gap-4">
            {SITE.legal.map((l) => (
              <a key={l.href} href={l.href} className="hover:text-foreground">
                {l.label}
              </a>
            ))}
          </nav>
        )}
        {photographers.length > 0 && (
          <span className="text-xs">
            Photos by {photographers.join(", ")} on{" "}
            <a href="https://unsplash.com" className="underline-offset-2 hover:text-foreground hover:underline">
              Unsplash
            </a>
          </span>
        )}
        <ThemeToggle className="self-start md:ml-auto md:self-auto" />
      </div>
    </footer>
  );
}
