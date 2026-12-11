import type { Metadata } from "next";
import { TestList } from "@/features/tests/test-list";

export const metadata: Metadata = { title: "Tests" };

export default function TestsPage() {
  return <TestList />;
}
