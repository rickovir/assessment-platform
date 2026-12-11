import type { Metadata } from "next";
import { TestDetailView } from "@/features/tests/test-detail";

export const metadata: Metadata = { title: "Test" };

export default async function TestPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <TestDetailView id={id} />;
}
