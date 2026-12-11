import { RunnerShell } from "@/features/runner/runner-shell";

export default async function CandidateModulePage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <RunnerShell moduleId={id} />;
}
