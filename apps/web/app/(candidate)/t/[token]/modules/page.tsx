import { ModuleList } from "@/features/runner/module-list";

export default async function CandidateModulesPage({
  searchParams,
}: {
  searchParams: Promise<{ notice?: string | string[] }>;
}) {
  const { notice } = await searchParams;
  return <ModuleList notice={Array.isArray(notice) ? notice[0] : notice} />;
}
