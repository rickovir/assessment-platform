import { redirect } from "next/navigation";
import type { ReactNode } from "react";
import { DashboardNav } from "@/components/layout/dashboard-nav";
import { SignOutButton } from "@/features/auth/sign-out-button";
import { getMe } from "@/lib/session";

// Recruiter area. Auth guard: no valid access token -> /login, where a live
// refresh cookie renews the session silently. The API enforces auth and
// company scope on every call; this guard only keeps signed-out visitors
// off the dashboard pages.
export default async function DashboardLayout({ children }: { children: ReactNode }) {
  const me = await getMe();
  if (!me) redirect("/login");

  return (
    <div className="grid min-h-dvh grid-cols-1 md:grid-cols-[220px_1fr]">
      <aside className="flex flex-col border-b p-4 md:border-r md:border-b-0">
        <div className="mb-6 px-3">
          <div className="text-sm font-semibold">Assessment Platform</div>
          <div className="truncate text-xs text-muted-foreground">{me.company.name}</div>
        </div>
        <DashboardNav />
        <div className="mt-6 border-t pt-4 md:mt-auto">
          <div className="mb-2 px-3 text-xs text-muted-foreground">
            <div className="truncate font-medium text-foreground">{me.user.name || me.user.email}</div>
            {me.user.name && <div className="truncate">{me.user.email}</div>}
          </div>
          <SignOutButton />
        </div>
      </aside>
      <main className="p-6 md:p-10">{children}</main>
    </div>
  );
}
