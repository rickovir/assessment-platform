"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { type ModuleSlot, errorText, finishAttempt, getAttempt, startModule } from "./api";
import { Centered, formatDuration, runnerKeys, useRunnerSession, useServerNow } from "./session";

/** /t/[token]/modules: every module with its state and time. */
export function ModuleList({ notice }: { notice?: string }) {
  const { token, session, syncClock } = useRunnerSession();
  const router = useRouter();
  const qc = useQueryClient();
  const attempt = useQuery({
    queryKey: runnerKeys.attempt,
    queryFn: async () => {
      const a = await getAttempt();
      syncClock(a.server_time);
      return a;
    },
    initialData: session.attempt,
    initialDataUpdatedAt: 0, // refetch on mount: a module may have been submitted since
  });
  const [error, setError] = useState<string | null>(null);

  const start = useMutation({
    mutationFn: (m: ModuleSlot) => startModule(m.id),
    onSuccess: (run) => {
      qc.setQueryData(runnerKeys.module(run.module.id), run);
      router.push(`/t/${token}/modules/${run.module.id}`);
    },
    onError: (err) => setError(errorText(err)),
  });
  const finish = useMutation({
    mutationFn: finishAttempt,
    onSuccess: (a) => {
      qc.setQueryData(runnerKeys.attempt, a);
      router.push(`/t/${token}/done`);
    },
    onError: (err) => setError(errorText(err)),
  });

  const finished = attempt.data.status === "finished";
  useEffect(() => {
    if (finished) router.replace(`/t/${token}/done`);
  }, [finished, router, token]);
  if (finished) return <Centered>You have finished this test.</Centered>;

  const modules = attempt.data.modules;
  const left = modules.filter((m) => m.state !== "submitted").length;
  return (
    <main className="mx-auto flex w-full max-w-2xl flex-col gap-4 px-4 py-6">
      <header className="space-y-1">
        <h1 className="text-2xl font-semibold">{session.test.name}</h1>
        <p className="text-sm text-muted-foreground">
          {left === 0 ? "Every module is submitted." : `${left} of ${modules.length} modules left.`}
        </p>
      </header>
      {(notice || error) && (
        <p role="status" className="rounded-md border border-amber-300 bg-amber-50 p-3 text-sm text-amber-900">
          {error ?? notice}
        </p>
      )}
      <ol className="space-y-3">
        {modules.map((m) => (
          <li key={m.id}>
            <ModuleCard
              m={m}
              busy={start.isPending && start.variables?.id === m.id}
              onOpen={() => (m.state === "in_progress" ? router.push(`/t/${token}/modules/${m.id}`) : start.mutate(m))}
            />
          </li>
        ))}
      </ol>
      <div className="flex items-center gap-3 border-t pt-4">
        <Button
          variant={left === 0 ? "default" : "outline"}
          disabled={finish.isPending}
          onClick={() => {
            const msg =
              left === 0
                ? "Finish the test?"
                : "Finish the test now? Modules you have not submitted are submitted as they are, and modules you have not started score nothing.";
            if (window.confirm(msg)) finish.mutate();
          }}
        >
          Finish test
        </Button>
      </div>
    </main>
  );
}

function ModuleCard({ m, busy, onOpen }: { m: ModuleSlot; busy: boolean; onOpen: () => void }) {
  const now = useServerNow(1000);
  const remaining = m.deadline_at ? Date.parse(m.deadline_at) - now : 0;
  return (
    <Card data-testid={`module-${m.position + 1}`}>
      <CardHeader className="flex flex-row items-start justify-between gap-4">
        <div className="space-y-1">
          <CardTitle>
            {m.position + 1}. {m.name}
          </CardTitle>
          <CardDescription>
            {m.type === "mcq" ? "Multiple choice" : "Programming"} · {m.question_count} question
            {m.question_count === 1 ? "" : "s"} · {formatDuration(m.time_limit_sec * 1000)}
          </CardDescription>
        </div>
        <Badge variant={m.state === "submitted" ? "secondary" : "outline"}>
          {m.state === "submitted" ? "Submitted" : m.state === "in_progress" ? "In progress" : "Not started"}
        </Badge>
      </CardHeader>
      <CardContent className="flex items-center justify-between gap-4">
        <p className="text-sm text-muted-foreground">
          {m.state === "in_progress" && `${formatDuration(remaining)} left`}
          {m.state === "not_started" && !m.can_start && "Available after the module before it"}
        </p>
        {m.state !== "submitted" && (
          <Button onClick={onOpen} disabled={busy || !m.can_start}>
            {m.state === "in_progress" ? "Continue" : "Start"}
          </Button>
        )}
      </CardContent>
    </Card>
  );
}
