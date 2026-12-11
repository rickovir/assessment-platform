"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { type ModuleFilters, type ModuleType, useCreateModule, useModules } from "./api";
import { LockedBadge, ModuleTypeBadge } from "./badges";
import { ModuleFormFields, moduleToForm } from "./module-form";
import { errorMessage, parseTags } from "./schemas";

/** /library: search the company's modules and create new ones. */
export function ModuleList() {
  const router = useRouter();
  const [filters, setFilters] = useState<ModuleFilters>({});
  const [creating, setCreating] = useState(false);
  const modules = useModules(filters);
  const create = useCreateModule();

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-6">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold">Library</h1>
          <p className="text-muted-foreground">Reusable modules of multiple-choice and programming questions.</p>
        </div>
        <Button onClick={() => setCreating((v) => !v)} variant={creating ? "outline" : "default"}>
          {creating ? "Cancel" : "New module"}
        </Button>
      </header>

      {creating && (
        <Card>
          <CardHeader>
            <CardTitle>New module</CardTitle>
          </CardHeader>
          <CardContent>
            <ModuleFormFields
              initial={moduleToForm()}
              creating
              submitLabel="Create module"
              pending={create.isPending}
              serverError={create.error ? errorMessage(create.error) : null}
              onSubmit={(v) =>
                create.mutate(
                  {
                    type: v.type,
                    name: v.name,
                    complexity: v.complexity,
                    total_time_sec: v.totalMinutes * 60,
                    tags: parseTags(v.tags),
                  },
                  { onSuccess: (m) => router.push(`/library/${m.id}`) },
                )
              }
            />
          </CardContent>
        </Card>
      )}

      <div className="grid gap-3 sm:grid-cols-[1fr_180px_180px]">
        <Input
          placeholder="Search by name"
          aria-label="Search by name"
          value={filters.q ?? ""}
          onChange={(e) => setFilters((f) => ({ ...f, q: e.target.value }))}
        />
        <Select
          aria-label="Type"
          value={filters.type ?? ""}
          onChange={(e) => setFilters((f) => ({ ...f, type: (e.target.value || undefined) as ModuleType | undefined }))}
        >
          <option value="">All types</option>
          <option value="mcq">Multiple choice</option>
          <option value="programming">Programming</option>
        </Select>
        <Input
          placeholder="Tag"
          aria-label="Tag"
          value={filters.tag ?? ""}
          onChange={(e) => setFilters((f) => ({ ...f, tag: e.target.value.trim().toLowerCase() }))}
        />
      </div>

      {modules.isPending && <p className="text-muted-foreground">Loading modules…</p>}
      {modules.error && <p className="text-destructive">{errorMessage(modules.error)}</p>}
      {modules.data && modules.data.items.length === 0 && (
        <p className="text-muted-foreground">No modules yet. Create one to start building questions.</p>
      )}
      <ul className="grid gap-3">
        {modules.data?.items.map((m) => (
          <li key={m.id}>
            <Link href={`/library/${m.id}`} className="block rounded-lg border p-4 transition-colors hover:bg-accent">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium">{m.name}</span>
                <ModuleTypeBadge type={m.type} />
                <Badge variant="outline">{m.complexity}</Badge>
                <LockedBadge module={m} />
              </div>
              <div className="mt-1 flex flex-wrap gap-3 text-sm text-muted-foreground">
                <span>
                  {m.question_count} question{m.question_count === 1 ? "" : "s"}
                </span>
                <span>{Math.round(m.total_time_sec / 60)} min</span>
                {m.tags.length > 0 && <span>{m.tags.map((t) => `#${t}`).join(" ")}</span>}
              </div>
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}
