import type { Metadata } from "next";
import { HealthStatus } from "@/features/system/health-status";

export const metadata: Metadata = { title: "Overview" };

export default function OverviewPage() {
  return (
    <div className="mx-auto flex max-w-3xl flex-col gap-6">
      <header>
        <h1 className="text-2xl font-semibold">Overview</h1>
        <p className="text-muted-foreground">
          The app shell is running. Module pages arrive with M1 to M8.
        </p>
      </header>
      <HealthStatus />
    </div>
  );
}
