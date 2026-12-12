"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { formatDate, formatDuration, useRunnerSession } from "./session";

/** /t/[token]: the test, who it is for, and the rules, before starting. */
export function Landing() {
  const { token, session } = useRunnerSession();
  const router = useRouter();
  const finished = session.attempt.status === "finished";
  useEffect(() => {
    if (finished) router.replace(`/t/${token}/done`);
  }, [finished, router, token]);

  const totalSec = session.attempt.modules.reduce((n, m) => n + m.time_limit_sec, 0);
  return (
    <main className="mx-auto flex w-full max-w-2xl flex-col gap-6 px-4 py-6">
      <header className="space-y-1">
        <p className="text-sm text-muted-foreground">Your test</p>
        <h1 className="text-3xl font-semibold">{session.test.name}</h1>
        <p className="text-sm text-muted-foreground">
          Open until {formatDate(session.test.deadline_at)} · {session.attempt.modules.length} module
          {session.attempt.modules.length === 1 ? "" : "s"} · about {formatDuration(totalSec * 1000)} in total
        </p>
      </header>

      <Card>
        <CardHeader>
          <CardTitle>Is this you?</CardTitle>
          <CardDescription>
            This test was sent to <strong>{session.candidate.name || session.candidate.email}</strong>
            {session.candidate.name ? ` (${session.candidate.email})` : ""}. If that is not you, close this page.
          </CardDescription>
        </CardHeader>
      </Card>

      {session.test.intro && (
        <section className="space-y-2">
          <h2 className="text-lg font-medium">Introduction</h2>
          <p className="whitespace-pre-wrap text-sm">{session.test.intro}</p>
        </section>
      )}

      <section className="space-y-2">
        <h2 className="text-lg font-medium">Before you start</h2>
        <ul className="list-disc space-y-1 pl-5 text-sm">
          <li>Each module has its own timer. It starts when you open the module and keeps running if you close the page.</li>
          <li>Your answers save automatically. If you lose your connection, keep going: they are sent when you are back online.</li>
          <li>When a module&apos;s time runs out it is submitted for you.</li>
          {session.test.sequential && <li>Modules must be taken in order.</li>}
        </ul>
      </section>

      <section aria-labelledby="integrity-notice" className="space-y-2 rounded-lg border p-4">
        <h2 id="integrity-notice" className="text-lg font-medium">
          What we record while you answer
        </h2>
        <ul className="list-disc space-y-1 pl-5 text-sm">
          <li>When this page is hidden, for example when you switch to another tab or minimise the window.</li>
          <li>When the window loses focus while the page stays open, for example when you click another app.</li>
          <li>When you paste text: only the number of characters, never the text itself.</li>
          <li>The time of each event and the question that was on screen.</li>
        </ul>
        <p className="text-sm text-muted-foreground">
          We do not use your camera or record your screen. The recruiter for this test sees these events next to your
          answers. They are signals to review, never an automatic fail. We process this data under Indonesia&apos;s
          Personal Data Protection Law (UU PDP) only to assess this application.
        </p>
      </section>

      <div>
        <Button asChild size="lg">
          <Link href={`/t/${token}/modules`}>
            {session.attempt.modules.some((m) => m.state !== "not_started") ? "Continue" : "I understand, show the modules"}
          </Link>
        </Button>
      </div>
    </main>
  );
}
