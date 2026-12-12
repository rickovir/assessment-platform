"use client";

import Link from "next/link";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { errorMessage } from "@/features/library/schemas";
import { formatDateTime } from "@/features/tests/schemas";
import { cn } from "@/lib/utils";
import { type ResultsQuery, type SortKey, defaultOrder, downloadCsv, useResults } from "./api";
import { AttemptStatusBadge, PassBadge, Stars, formatScore } from "./format";

const sortLabels: Record<SortKey, string> = {
  score: "Score",
  name: "Candidate",
  started_at: "Started",
  finished_at: "Finished",
  rating: "Rating",
  flags: "Flags",
};

/** The Results tab of /tests/[id]: every attempt, sortable and filterable, with CSV export. */
export function ResultsTable({ testId }: { testId: string }) {
  const [q, setQ] = useState<ResultsQuery>({ sort: "score", order: "desc" });
  const [search, setSearch] = useState("");
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState<unknown>(null);
  const results = useResults(testId, q);

  function sortBy(sort: SortKey) {
    setQ((p) => ({ ...p, sort, order: p.sort === sort ? (p.order === "asc" ? "desc" : "asc") : defaultOrder(sort) }));
  }

  async function exportCsv() {
    setExporting(true);
    setExportError(null);
    try {
      await downloadCsv(testId, q);
    } catch (e) {
      setExportError(e);
    } finally {
      setExporting(false);
    }
  }

  const header = (key: SortKey, className?: string) => (
    <th className={cn("px-3 py-2 font-medium", className)} aria-sort={q.sort === key ? (q.order === "asc" ? "ascending" : "descending") : "none"}>
      <button type="button" onClick={() => sortBy(key)} className="inline-flex items-center gap-1 hover:text-foreground">
        {sortLabels[key]}
        {q.sort === key && <span aria-hidden>{q.order === "asc" ? "↑" : "↓"}</span>}
      </button>
    </th>
  );

  return (
    <div className="grid gap-3">
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          setQ((p) => ({ ...p, q: search.trim() || undefined }));
        }}
      >
        <Input
          aria-label="Search candidates"
          placeholder="Search name or email"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          onBlur={() => setQ((p) => ({ ...p, q: search.trim() || undefined }))}
          className="w-56"
        />
        <Select
          aria-label="Status"
          className="w-40"
          value={q.status ?? ""}
          onChange={(e) => setQ((p) => ({ ...p, status: (e.target.value || undefined) as ResultsQuery["status"] }))}
        >
          <option value="">All statuses</option>
          <option value="finished">Finished</option>
          <option value="in_progress">In progress</option>
        </Select>
        <Select
          aria-label="Result"
          className="w-36"
          value={q.passed === undefined ? "" : String(q.passed)}
          onChange={(e) => setQ((p) => ({ ...p, passed: e.target.value === "" ? undefined : e.target.value === "true" }))}
        >
          <option value="">Pass and fail</option>
          <option value="true">Passed</option>
          <option value="false">Failed</option>
        </Select>
        <div className="ml-auto">
          <Button type="button" variant="outline" disabled={exporting || !results.data?.items.length} onClick={exportCsv}>
            {exporting ? "Exporting…" : "Export CSV"}
          </Button>
        </div>
      </form>
      {exportError !== null && (
        <p role="alert" className="text-sm text-destructive">
          {errorMessage(exportError)}
        </p>
      )}

      {results.isPending && <p className="text-muted-foreground">Loading results…</p>}
      {results.error && <p className="text-destructive">{errorMessage(results.error)}</p>}
      {results.data && (
        <>
          <p className="text-sm text-muted-foreground">
            {results.data.items.length} attempt{results.data.items.length === 1 ? "" : "s"} shown ·{" "}
            {results.data.invited} invited
          </p>
          {results.data.items.length === 0 ? (
            <p className="text-muted-foreground">
              {q.q || q.status || q.passed !== undefined
                ? "No attempt matches these filters."
                : "No candidate has started yet. Results appear here as soon as someone opens their link."}
            </p>
          ) : (
            <div className="overflow-x-auto rounded-lg border">
              <table className="w-full text-sm">
                <thead className="bg-muted/50 text-left text-muted-foreground">
                  <tr>
                    {header("name")}
                    <th className="px-3 py-2 font-medium">Status</th>
                    {header("score", "text-right")}
                    {results.data.test.modules.map((m) => (
                      <th key={m.id} className="px-3 py-2 text-right font-medium" title={`Pass at ${m.passing_grade}%`}>
                        {m.name}
                      </th>
                    ))}
                    {header("flags", "text-right")}
                    {header("rating")}
                    {header("finished_at")}
                  </tr>
                </thead>
                <tbody>
                  {results.data.items.map((r) => (
                    <tr key={r.attempt_id} className="border-t align-top hover:bg-muted/30">
                      <td className="px-3 py-2">
                        <Link
                          href={`/tests/${testId}/candidates/${r.attempt_id}`}
                          className="font-medium hover:underline"
                        >
                          {r.candidate.name || r.candidate.email}
                        </Link>
                        {r.candidate.name && <div className="text-muted-foreground">{r.candidate.email}</div>}
                      </td>
                      <td className="px-3 py-2">
                        <div className="flex flex-wrap gap-1">
                          <AttemptStatusBadge status={r.status} />
                          <PassBadge passed={r.passed} />
                        </div>
                      </td>
                      <td className="px-3 py-2 text-right font-medium tabular-nums">{formatScore(r.total_score)}</td>
                      {r.modules.map((m) => (
                        <td
                          key={m.test_module_id}
                          className={cn(
                            "px-3 py-2 text-right tabular-nums",
                            m.passed === false && "text-destructive",
                            m.status !== "submitted" && "text-muted-foreground",
                          )}
                        >
                          {m.status === "submitted" ? formatScore(m.score) : m.status === "in_progress" ? "…" : "–"}
                        </td>
                      ))}
                      <td className={cn("px-3 py-2 text-right tabular-nums", r.flag_count > 0 && "text-amber-600")}>
                        {r.flag_count}
                      </td>
                      <td className="px-3 py-2">
                        <Stars value={r.rating} />
                      </td>
                      <td className="px-3 py-2 whitespace-nowrap text-muted-foreground">
                        {r.finished_at ? formatDateTime(r.finished_at) : "–"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </div>
  );
}
