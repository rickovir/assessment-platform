import type { Metadata } from "next";
import { QuestionEditor } from "@/features/library/question-editor";

export const metadata: Metadata = { title: "Question" };

export default async function QuestionPage({ params }: { params: Promise<{ id: string; qid: string }> }) {
  const { id, qid } = await params;
  return <QuestionEditor moduleId={id} questionId={qid} />;
}
