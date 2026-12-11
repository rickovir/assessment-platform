import type { Metadata } from "next";
import { LoginForm } from "@/features/auth/login-form";
import { safeNextPath } from "@/lib/session";

export const metadata: Metadata = { title: "Sign in" };

export default async function LoginPage({ searchParams }: { searchParams: Promise<{ next?: string | string[] }> }) {
  const next = safeNextPath((await searchParams).next);
  return (
    <main className="flex min-h-dvh items-center justify-center p-4">
      <LoginForm next={next} />
    </main>
  );
}
