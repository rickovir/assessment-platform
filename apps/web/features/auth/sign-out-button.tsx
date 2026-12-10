"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { api } from "@/lib/api";

export function SignOutButton() {
  const router = useRouter();
  const [pending, setPending] = useState(false);

  async function signOut() {
    setPending(true);
    // Logout always clears the cookies; even if the call fails, leave.
    await api.POST("/api/v1/auth/logout").catch(() => undefined);
    router.replace("/login");
    router.refresh();
  }

  return (
    <Button variant="ghost" size="sm" className="w-full justify-start" onClick={signOut} disabled={pending}>
      {pending ? "Signing out…" : "Sign out"}
    </Button>
  );
}
