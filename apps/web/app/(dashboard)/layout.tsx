import type { ReactNode } from "react";
import { DashboardNav } from "@/components/layout/dashboard-nav";

// Recruiter area. Pages render on the server; M1 adds the auth guard here.
export default function DashboardLayout({ children }: { children: ReactNode }) {
  return (
    <div className="grid min-h-dvh grid-cols-1 md:grid-cols-[220px_1fr]">
      <aside className="border-b p-4 md:border-r md:border-b-0">
        <div className="mb-6 px-3 text-sm font-semibold">Assessment Platform</div>
        <DashboardNav />
      </aside>
      <main className="p-6 md:p-10">{children}</main>
    </div>
  );
}
