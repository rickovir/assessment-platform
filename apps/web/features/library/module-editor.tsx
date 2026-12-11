"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  useArchiveModule,
  useCopyModule,
  useCreateQuestion,
  useModule,
  useQuestions,
  useUpdateModule,
} from "./api";
import { LockedBadge, ModuleTypeBadge, VerifyBadge } from "./badges";
import { ModuleFormFields, moduleToForm } from "./module-form";
import { errorMessage, parseTags } from "./schemas";

/** /library/[id]: module settings, its questions, copy and archive. */
export function ModuleEditor({ id }: { id: string }) {
  const router = useRouter();
  const mod = useModule(id);
  const questions = useQuestions(id);
  const update = useUpdateModule(id);
  const copy = useCopyModule(id);
  const archive = useArchiveModule(id);
  const addQuestion = useCreateQuestion(id);

  if (mod.isPending) return <p className="text-muted-foreground">Loading module…</p>;
  if (mod.error) return <p className="text-destructive">{errorMessage(mod.error)}</p>;
  const m = mod.data;
  const readOnly = Boolean(m.locked_at || m.archived_at);

  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-6">
      <div>
        <Link href="/library" className="text-sm text-muted-foreground hover:underline">
          ← Library
        </Link>
      </div>
      <header className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex flex-wrap items-center gap-2">
          <h1 className="text-2xl font-semibold">{m.name}</h1>
          <ModuleTypeBadge type={m.type} />
          <LockedBadge module={m} />
        </div>
        <div className="flex gap-2">
          <Button
            variant="outline"
            disabled={copy.isPending}
            onClick={() => copy.mutate(undefined, { onSuccess: (c) => router.push(`/library/${c.id}`) })}
          >
            {copy.isPending ? "Copying…" : "Copy"}
          </Button>
          {!m.archived_at && (
            <Button
              variant="outline"
              disabled={archive.isPending}
              onClick={() => {
                if (window.confirm(`Archive "${m.name}"? Tests that use it keep it.`)) {
                  archive.mutate(undefined, { onSuccess: () => router.push("/library") });
                }
              }}
            >
              Archive
            </Button>
          )}
        </div>
      </header>
      {(copy.error || archive.error) && (
        <p role="alert" className="text-sm text-destructive">
          {errorMessage(copy.error ?? archive.error)}
        </p>
      )}
      {m.locked_at && (
        <p className="rounded-md border border-dashed p-3 text-sm text-muted-foreground">
          A published test uses this module, so it can&apos;t be edited. Copy it to make changes.
        </p>
      )}

      <Card>
        <CardHeader>
          <CardTitle>Settings</CardTitle>
        </CardHeader>
        <CardContent>
          <ModuleFormFields
            key={m.updated_at}
            initial={moduleToForm(m)}
            disabled={readOnly}
            submitLabel="Save settings"
            pending={update.isPending}
            serverError={update.error ? errorMessage(update.error) : null}
            onSubmit={(v) =>
              update.mutate({
                name: v.name,
                complexity: v.complexity,
                total_time_sec: v.totalMinutes * 60,
                tags: parseTags(v.tags),
                intro: v.intro,
                settings: {
                  shuffle_questions: v.shuffleQuestions,
                  shuffle_options: v.shuffleOptions,
                  points: { correct: v.pointsCorrect, wrong: v.pointsWrong, blank: v.pointsBlank },
                },
              })
            }
          />
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex flex-row items-center justify-between">
          <CardTitle>Questions</CardTitle>
          {!readOnly && (
            <Button
              size="sm"
              disabled={addQuestion.isPending}
              onClick={() =>
                addQuestion.mutate(
                  {},
                  { onSuccess: (q) => router.push(`/library/${id}/questions/${q.id}`) },
                )
              }
            >
              Add question
            </Button>
          )}
        </CardHeader>
        <CardContent className="grid gap-2">
          {addQuestion.error && <p className="text-sm text-destructive">{errorMessage(addQuestion.error)}</p>}
          {questions.isPending && <p className="text-muted-foreground">Loading questions…</p>}
          {questions.data?.items.length === 0 && <p className="text-muted-foreground">No questions yet.</p>}
          <ol className="grid gap-2">
            {questions.data?.items.map((q, i) => (
              <li key={q.id}>
                <Link
                  href={`/library/${id}/questions/${q.id}`}
                  className="flex items-center gap-3 rounded-md border p-3 transition-colors hover:bg-accent"
                >
                  <span className="w-6 text-sm text-muted-foreground">{i + 1}.</span>
                  <span className="flex-1 truncate">{q.body || <em className="text-muted-foreground">Untitled</em>}</span>
                  <span className="text-sm text-muted-foreground">{q.max_score} pts</span>
                  {q.type === "programming" ? (
                    <VerifyBadge status={q.verification.status} />
                  ) : (
                    <span className="text-sm text-muted-foreground">{q.options.length} options</span>
                  )}
                </Link>
              </li>
            ))}
          </ol>
        </CardContent>
      </Card>
    </div>
  );
}
