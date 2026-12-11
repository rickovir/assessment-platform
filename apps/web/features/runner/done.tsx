"use client";

import { useQuery } from "@tanstack/react-query";
import { getAttempt } from "./api";
import { Centered, runnerKeys, useRunnerSession } from "./session";

/** /t/[token]/done: the thank-you page. Scores are not shown to candidates. */
export function Done() {
  const { session } = useRunnerSession();
  const attempt = useQuery({ queryKey: runnerKeys.attempt, queryFn: getAttempt, initialData: session.attempt });
  const finished = attempt.data.status === "finished";
  return (
    <Centered>
      <h1 className="text-2xl font-semibold">{finished ? "Thank you!" : "Not finished yet"}</h1>
      <p className="max-w-md text-muted-foreground">
        {finished
          ? `Your answers to ${session.test.name} are in. The recruiter will contact you about the next steps.`
          : "Go back to your modules to finish the test."}
      </p>
    </Centered>
  );
}
