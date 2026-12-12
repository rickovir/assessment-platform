"use client";

import { ApiError } from "@assessment/api-client";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { errorMessage } from "@/features/library/schemas";
import { ResultsTable } from "@/features/results/results-table";
import { cn, plural } from "@/lib/utils";
import { useDeleteTest, usePublishTest, useTest } from "./api";
import { TestStatusBadge } from "./badges";
import { InvitationTable, InvitePanel } from "./invitations";
import { formatDateTime, publishProblems } from "./schemas";
import { TestFormView } from "./test-form";

type Tab = "overview" | "invitations" | "results";

/** /tests/[id]: overview with publish, invitations, and (M7) results. */
export function TestDetailView({ id }: { id: string }) {
  const router = useRouter();
  const test = useTest(id);
  const publish = usePublishTest(id);
  const del = useDeleteTest(id);
  const initialTab = useSearchParams().get("tab");
  const [tab, setTab] = useState<Tab>(
    initialTab === "invitations" || initialTab === "results" ? initialTab : "overview",
  );

  if (test.isPending) return <p className="text-muted-foreground">Loading test…</p>;
  if (test.error) return <p className="text-destructive">{errorMessage(test.error)}</p>;
  const t = test.data;
  const draft = t.status === "draft";
  const names = t.modules.map((m) => m.module.name);
  const problems =
    publish.error instanceof ApiError && publish.error.fields ? publishProblems(publish.error.fields, names) : [];
  const counts = t.invitations;

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-6">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div className="grid gap-1">
          <Link href="/tests" className="text-sm text-muted-foreground hover:underline">
            ← Tests
          </Link>
          <div className="flex items-center gap-2">
            <h1 className="text-2xl font-semibold">{t.name}</h1>
            <TestStatusBadge status={t.status} />
          </div>
          <p className="text-sm text-muted-foreground">
            Deadline {formatDateTime(t.deadline_at)}
            {t.sequential ? " · modules in order" : ""}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button asChild variant="outline">
            <Link href={`/tests/${id}/edit`}>Edit</Link>
          </Button>
          {draft && (
            <>
              <Button
                variant="ghost"
                disabled={del.isPending}
                onClick={() => {
                  if (confirm(`Delete the draft "${t.name}"? This cannot be undone.`)) {
                    del.mutate(undefined, { onSuccess: () => router.push("/tests") });
                  }
                }}
              >
                Delete
              </Button>
              <Button disabled={publish.isPending} onClick={() => publish.mutate()}>
                {publish.isPending ? "Publishing…" : "Publish"}
              </Button>
            </>
          )}
        </div>
      </header>

      {del.error && <p className="text-sm text-destructive">{errorMessage(del.error)}</p>}
      {publish.error && (
        <div role="alert" className="grid gap-1 rounded-lg border border-destructive p-4 text-sm">
          <p className="font-medium text-destructive">
            {problems.length > 0 ? "The test cannot be published yet:" : errorMessage(publish.error)}
          </p>
          {problems.length > 0 && (
            <ul className="list-inside list-disc">
              {problems.map((p) => (
                <li key={p}>{p}</li>
              ))}
            </ul>
          )}
        </div>
      )}
      {draft && !publish.error && (
        <p className="text-sm text-muted-foreground">
          Publishing locks the modules in the library and lets you invite candidates. Every question must pass Verify.
        </p>
      )}

      <div role="tablist" aria-label="Sections" className="flex gap-1 border-b">
        {(
          [
            ["overview", "Overview"],
            ["invitations", `Invitations (${counts.pending + counts.sent + counts.started + counts.completed})`],
            ["results", "Results"],
          ] as const
        ).map(([value, label]) => (
          <button
            key={value}
            type="button"
            role="tab"
            aria-selected={tab === value}
            onClick={() => setTab(value)}
            className={cn(
              "-mb-px border-b-2 border-transparent px-3 py-2 text-sm font-medium text-muted-foreground hover:text-foreground",
              tab === value && "border-primary text-foreground",
            )}
          >
            {label}
          </button>
        ))}
      </div>

      {tab === "overview" && (
        <div className="grid gap-4">
          {t.intro && <p className="whitespace-pre-wrap text-sm">{t.intro}</p>}
          {t.modules.length === 0 ? (
            <p className="text-muted-foreground">No modules yet. Edit the test to add some.</p>
          ) : (
            <ol className="grid gap-2">
              {t.modules.map((m) => (
                <li key={m.id} className="rounded-lg border p-4 text-sm">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-muted-foreground">{m.position + 1}.</span>
                    <Link href={`/library/${m.module_id}`} className="font-medium hover:underline">
                      {m.module.name}
                    </Link>
                    <span className="text-xs text-muted-foreground">
                      {m.module.type === "mcq" ? "Multiple choice" : "Programming"} ·{" "}
                      {plural(m.module.question_count, "question")}
                    </span>
                    {m.module.archived_at && <span className="text-xs text-destructive">Archived</span>}
                  </div>
                  <div className="mt-1 text-muted-foreground">
                    {Math.round(m.time_limit_sec / 60)} min · pass at {m.passing_grade}%
                    {m.module.type === "programming" && ` · ${plural(m.allowed_language_ids.length, "language")}`}
                  </div>
                </li>
              ))}
            </ol>
          )}
        </div>
      )}

      {tab === "invitations" && (
        <div className="grid gap-4">
          {t.status === "open" && <InvitePanel testId={id} />}
          {t.status === "draft" && <p className="text-muted-foreground">Publish the test to invite candidates.</p>}
          {t.status === "closed" && (
            <p className="text-muted-foreground">
              The deadline has passed. Move it to a later date to invite or resend again.
            </p>
          )}
          {t.status !== "draft" && <InvitationTable testId={id} status={t.status} />}
        </div>
      )}

      {tab === "results" &&
        (draft ? (
          <p className="text-muted-foreground">Publish the test and invite candidates to see results.</p>
        ) : (
          <ResultsTable testId={id} />
        ))}
    </div>
  );
}

/** /tests/[id]/edit */
export function TestEditView({ id }: { id: string }) {
  const test = useTest(id);
  if (test.isPending) return <p className="text-muted-foreground">Loading test…</p>;
  if (test.error) return <p className="text-destructive">{errorMessage(test.error)}</p>;
  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <h1 className="text-2xl font-semibold">Edit {test.data.name}</h1>
      <TestFormView test={test.data} />
    </div>
  );
}

/** /tests/new */
export function NewTestView() {
  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <h1 className="text-2xl font-semibold">New test</h1>
      <TestFormView />
    </div>
  );
}
