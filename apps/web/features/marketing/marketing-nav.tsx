"use client";

import { Menu, X } from "lucide-react";
import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import { NAV, REQUEST_ACCESS_HREF, SITE } from "./content";

export function Wordmark({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2 font-semibold tracking-tight whitespace-nowrap", className)}>
      <span aria-hidden className="grid size-6 place-items-center rounded-md bg-foreground text-background">
        <span className="size-2.5 rounded-[3px] bg-brand" />
      </span>
      {SITE.name}
    </span>
  );
}

/** Sticky top bar. Transparent over the hero, blurred once the page scrolls. */
export function MarketingNav({ signedIn }: { signedIn: boolean }) {
  const [scrolled, setScrolled] = useState(false);
  const dialog = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const sentinel = document.getElementById("top-sentinel");
    if (!sentinel) return;
    const io = new IntersectionObserver(([e]) => setScrolled(!e?.isIntersecting));
    io.observe(sentinel);
    return () => io.disconnect();
  }, []);

  const account = signedIn ? { href: "/dashboard", label: "Open dashboard" } : { href: "/login", label: "Sign in" };

  return (
    <header
      className={cn(
        "sticky top-0 z-40 border-b border-transparent transition-colors duration-300",
        scrolled && "border-border bg-background/80 backdrop-blur-lg",
      )}
    >
      <div className="mx-auto flex h-14 max-w-6xl items-center gap-6 px-6">
        <Link href="/" className="rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand">
          <Wordmark />
        </Link>
        <nav aria-label="Sections" className="hidden items-center gap-1 md:flex">
          {NAV.map((n) => (
            <a
              key={n.href}
              href={n.href}
              className="rounded-md px-3 py-1.5 text-sm text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand"
            >
              {n.label}
            </a>
          ))}
        </nav>
        <div className="ml-auto flex items-center gap-2">
          <Button asChild variant="ghost" size="sm" className="hidden sm:inline-flex">
            <Link href={account.href}>{account.label}</Link>
          </Button>
          {/* On phones the hero's own button is right below; the bar keeps only the menu. */}
          <Button asChild size="sm" className="hidden sm:inline-flex">
            <a href={REQUEST_ACCESS_HREF}>Request access</a>
          </Button>
          <Button
            variant="ghost"
            size="icon"
            className="md:hidden"
            aria-label="Open menu"
            aria-haspopup="dialog"
            onClick={() => dialog.current?.showModal()}
          >
            <Menu className="size-5" />
          </Button>
        </div>
      </div>

      {/* Mobile menu: a native modal dialog traps focus, closes on Esc and returns focus to the button. */}
      <dialog
        ref={dialog}
        aria-label="Menu"
        onClick={(e) => e.target === e.currentTarget && dialog.current?.close()}
        className="theme-scope m-0 ml-auto h-dvh max-h-none w-72 max-w-[85vw] bg-background p-0 text-foreground backdrop:bg-black/40 backdrop:backdrop-blur-sm"
      >
        <div className="flex h-14 items-center justify-between border-b px-4">
          <Wordmark className="text-sm" />
          <Button variant="ghost" size="icon" aria-label="Close menu" onClick={() => dialog.current?.close()}>
            <X className="size-5" />
          </Button>
        </div>
        <nav aria-label="Sections" className="grid gap-1 p-4">
          {NAV.map((n) => (
            <a
              key={n.href}
              href={n.href}
              onClick={() => dialog.current?.close()}
              className="rounded-md px-3 py-3 text-base hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand"
            >
              {n.label}
            </a>
          ))}
          <Link
            href={account.href}
            className="rounded-md px-3 py-3 text-base hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-brand"
          >
            {account.label}
          </Link>
          <Button asChild className="mt-4">
            <a href={REQUEST_ACCESS_HREF}>Request access</a>
          </Button>
        </nav>
      </dialog>
    </header>
  );
}
