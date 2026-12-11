import { Badge } from "@/components/ui/badge";
import type { InvitationStatus, TestStatus } from "./api";

const testLabels: Record<TestStatus, string> = { draft: "Draft", open: "Open", closed: "Closed" };

export function TestStatusBadge({ status }: { status: TestStatus }) {
  const variant = status === "open" ? "success" : status === "closed" ? "secondary" : "outline";
  return <Badge variant={variant}>{testLabels[status]}</Badge>;
}

const invitationLabels: Record<InvitationStatus, string> = {
  pending: "Queued",
  sent: "Sent",
  started: "Started",
  completed: "Completed",
};

export function InvitationStatusBadge({ status, failed }: { status: InvitationStatus; failed?: boolean }) {
  if (failed && status === "pending") return <Badge variant="destructive">Not delivered</Badge>;
  const variant = status === "completed" ? "success" : status === "pending" ? "outline" : "secondary";
  return <Badge variant={variant}>{invitationLabels[status]}</Badge>;
}
