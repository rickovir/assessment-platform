import type { Metadata } from "next";
import { ModuleEditor } from "@/features/library/module-editor";

export const metadata: Metadata = { title: "Module" };

export default async function ModulePage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return <ModuleEditor id={id} />;
}
