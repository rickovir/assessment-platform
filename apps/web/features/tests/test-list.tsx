"use client";

import Link from "next/link";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/features/library/schemas";
import { cn } from "@/lib/utils";
import { type TestStatus, useTests } from "./api";
import { TestStatusBadge } from "./badges";
import { formatDateTime } from "./schemas";

const tabs: { value?: TestStatus; label: string }[] = [
  { label: "All" },
  { value: "draft", label: "Draft" },
  { value: "open", label: "Open" },
  { value: "closed", label: "Closed" },
];

/** /tests: the company's tests by status. */
export function TestList() {
  const [status, setStatus] = useState<TestStatus | undefined>();
  const list = useTests(status);

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold">Tests</h1>
          <p className="text-muted-foreground">Combine library modules into a test, publish it and invite candidates.</p>
        </div>
        <Button asChild>
          <Link href="/tests/new">New test</Link>
        </Button>
      </header>

      <div role="tablist" aria-label="Status" className="flex gap-1 border-b">
        {tabs.map((t) => (
          <button
            key={t.label}
            type="button"
            role="tab"
            aria-selected={status === t.value}
            onClick={() => setStatus(t.value)}
            className={cn(
              "-mb-px border-b-2 border-transparent px-3 py-2 text-sm font-medium text-muted-foreground hover:text-foreground",
              status === t.value && "border-primary text-foreground",
            )}
          >
            {t.label}
          </button>
        ))}
      </div>

      {list.isPending && <p className="text-muted-foreground">Loading tests…</p>}
      {list.error && <p className="text-destructive">{errorMessage(list.error)}</p>}
      {list.data && list.data.items.length === 0 && (
        <p className="text-muted-foreground">
          {status ? `No ${status} tests.` : "No tests yet. Create one from your library modules."}
        </p>
      )}
      <ul className="grid gap-3">
        {list.data?.items.map((t) => (
          <li key={t.id}>
            <Link href={`/tests/${t.id}`} className="block rounded-lg border p-4 transition-colors hover:bg-accent">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium">{t.name}</span>
                <TestStatusBadge status={t.status} />
                {t.sequential && <span className="text-xs text-muted-foreground">Sequential</span>}
              </div>
              <div className="mt-1 flex flex-wrap gap-3 text-sm text-muted-foreground">
                <span>
                  {t.module_count} module{t.module_count === 1 ? "" : "s"}
                </span>
                <span>
                  {t.invitation_count} invitation{t.invitation_count === 1 ? "" : "s"}
                </span>
                <span>Deadline {formatDateTime(t.deadline_at)}</span>
              </div>
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}
