"use client";

import { type ChangeEvent, type FormEvent, useState } from "react";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { errorMessage } from "@/features/library/schemas";
import { type InviteResult, type TestStatus, useInvitations, useInvite, useResend } from "./api";
import { InvitationStatusBadge } from "./badges";
import { formatDateTime } from "./schemas";

/** Paste addresses or upload a CSV; shows who was invited and who was skipped. */
export function InvitePanel({ testId }: { testId: string }) {
  const [emails, setEmails] = useState("");
  const [csv, setCsv] = useState<{ name: string; text: string } | null>(null);
  const [result, setResult] = useState<InviteResult | null>(null);
  const invite = useInvite(testId);

  async function onFile(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    setCsv(file ? { name: file.name, text: await file.text() } : null);
  }

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    invite.mutate(
      { emails: emails.trim() || undefined, csv: csv?.text },
      {
        onSuccess: (r) => {
          setResult(r);
          setEmails("");
          setCsv(null);
          form.reset();
        },
      },
    );
  }

  return (
    <form onSubmit={submit} className="grid gap-3 rounded-lg border p-4">
      <div className="grid gap-2">
        <Label htmlFor="i-emails">Invite candidates</Label>
        <Textarea
          id="i-emails"
          rows={4}
          value={emails}
          onChange={(e) => setEmails(e.target.value)}
          placeholder={"ada@example.com, Grace Hopper <grace@example.com>\none address per line also works"}
        />
      </div>
      <div className="grid gap-2">
        <Label htmlFor="i-csv">Or upload a CSV (columns: email, name)</Label>
        <input id="i-csv" type="file" accept=".csv,text/csv" onChange={onFile} className="text-sm" />
      </div>
      {invite.error && (
        <p role="alert" className="text-sm text-destructive">
          {errorMessage(invite.error)}
        </p>
      )}
      <div>
        <Button type="submit" disabled={invite.isPending || (!emails.trim() && !csv)}>
          {invite.isPending ? "Inviting…" : "Send invitations"}
        </Button>
      </div>
      {result && (
        <div role="status" className="grid gap-1 text-sm">
          <p>
            Invited {result.invited.length} candidate{result.invited.length === 1 ? "" : "s"}; emails are on their way.
          </p>
          {result.skipped.length > 0 && (
            <>
              <p className="text-muted-foreground">Skipped {result.skipped.length}:</p>
              <ul className="list-inside list-disc text-muted-foreground">
                {result.skipped.map((s) => (
                  <li key={`${s.email}-${s.reason}`}>
                    {s.email || "(empty)"}: {s.reason}
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>
      )}
    </form>
  );
}

function CopyLink({ link }: { link: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      onClick={async () => {
        await navigator.clipboard.writeText(link);
        setCopied(true);
        setTimeout(() => setCopied(false), 2000);
      }}
    >
      {copied ? "Copied" : "Copy link"}
    </Button>
  );
}

/** The test's invitations with delivery state, personal link and resend. */
export function InvitationTable({ testId, status }: { testId: string; status: TestStatus }) {
  const list = useInvitations(testId);
  const resend = useResend(testId);

  if (list.isPending) return <p className="text-muted-foreground">Loading invitations…</p>;
  if (list.error) return <p className="text-destructive">{errorMessage(list.error)}</p>;
  if (list.data.items.length === 0) return <p className="text-muted-foreground">No one is invited yet.</p>;

  return (
    <div className="grid gap-2">
      {resend.error && (
        <p role="alert" className="text-sm text-destructive">
          {errorMessage(resend.error)}
        </p>
      )}
      <div className="overflow-x-auto rounded-lg border">
        <table className="w-full text-sm">
          <thead className="bg-muted/50 text-left text-muted-foreground">
            <tr>
              <th className="px-3 py-2 font-medium">Candidate</th>
              <th className="px-3 py-2 font-medium">Status</th>
              <th className="px-3 py-2 font-medium">Last sent</th>
              <th className="px-3 py-2">
                <span className="sr-only">Actions</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {list.data.items.map((inv) => (
              <tr key={inv.id} className="border-t align-top">
                <td className="px-3 py-2">
                  <div>{inv.candidate.name || inv.candidate.email}</div>
                  {inv.candidate.name && <div className="text-muted-foreground">{inv.candidate.email}</div>}
                </td>
                <td className="px-3 py-2">
                  <InvitationStatusBadge status={inv.status} failed={!!inv.last_error} />
                  {inv.last_error && <div className="mt-1 max-w-xs text-xs text-destructive">{inv.last_error}</div>}
                </td>
                <td className="px-3 py-2 text-muted-foreground">
                  {inv.sent_at ? formatDateTime(inv.sent_at) : "Not yet"}
                  {inv.send_count > 1 && <div className="text-xs">{inv.send_count} times</div>}
                </td>
                <td className="px-3 py-2 text-right whitespace-nowrap">
                  {inv.link && <CopyLink link={inv.link} />}
                  {status === "open" && inv.status !== "completed" && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={resend.isPending && resend.variables === inv.id}
                      onClick={() => resend.mutate(inv.id)}
                    >
                      Resend
                    </Button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {list.data.next_cursor && (
        <p className="text-xs text-muted-foreground">Showing the first 100 invitations.</p>
      )}
    </div>
  );
}
