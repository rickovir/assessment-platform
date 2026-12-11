import type { Metadata } from "next";
import { ModuleList } from "@/features/library/module-list";

export const metadata: Metadata = { title: "Library" };

export default function LibraryPage() {
  return <ModuleList />;
}
