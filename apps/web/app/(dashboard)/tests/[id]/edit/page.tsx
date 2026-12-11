import type { Metadata } from "next";
import { TestEditView } from "@/features/tests/test-detail";

export const metadata: Metadata = { title: "Edit test" };

export default async function EditTestPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <TestEditView id={id} />;
}
