import type { Metadata } from "next";
import { AttemptDetailView } from "@/features/results/attempt-detail";

export const metadata: Metadata = { title: "Candidate" };

export default async function CandidatePage({ params }: { params: Promise<{ id: string; attemptId: string }> }) {
  const { id, attemptId } = await params;
  return <AttemptDetailView testId={id} attemptId={attemptId} />;
}
