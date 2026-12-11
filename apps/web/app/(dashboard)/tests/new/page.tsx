import type { Metadata } from "next";
import { NewTestView } from "@/features/tests/test-detail";

export const metadata: Metadata = { title: "New test" };

export default function NewTestPage() {
  return <NewTestView />;
}
