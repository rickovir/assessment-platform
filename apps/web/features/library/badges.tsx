import { Badge } from "@/components/ui/badge";
import type { Module, Question } from "./api";

export function ModuleTypeBadge({ type }: { type: Module["type"] }) {
  return <Badge variant="secondary">{type === "mcq" ? "Multiple choice" : "Programming"}</Badge>;
}

export function LockedBadge({ module }: { module: Module }) {
  if (module.archived_at) return <Badge variant="outline">Archived</Badge>;
  if (module.locked_at) return <Badge variant="outline">Locked</Badge>;
  return null;
}

const verifyLabels: Record<Question["verification"]["status"], string> = {
  unverified: "Not verified",
  pending: "Verifying…",
  passed: "Verified",
  failed: "Verify failed",
  error: "Verify error",
};

export function VerifyBadge({ status }: { status: Question["verification"]["status"] }) {
  const variant = status === "passed" ? "success" : status === "failed" || status === "error" ? "destructive" : "outline";
  return <Badge variant={variant}>{verifyLabels[status]}</Badge>;
}
