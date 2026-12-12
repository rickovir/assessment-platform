import type { Schemas } from "@assessment/api-client";
import { cookies } from "next/headers";
import { cache } from "react";
import { serverApi } from "@/lib/api";

/** Cookie names set by the Go API (apps/api/internal/identity/handler.go). */
export const ACCESS_COOKIE = "ap_access";

export type Me = Schemas["Me"];

/**
 * The signed-in recruiter, or null when there is no valid access token.
 * Server components only: forwards the ap_access cookie to GET /api/v1/me.
 * Cached per request, so a layout and a page can both call it.
 */
export const getMe = cache(async (): Promise<Me | null> => {
  const access = (await cookies()).get(ACCESS_COOKIE)?.value;
  if (!access) return null;
  const { data, response } = await serverApi({ cookie: `${ACCESS_COOKIE}=${access}` }).GET("/api/v1/me", {
    cache: "no-store",
  });
  if (response.status === 401) return null;
  if (!data) throw new Error(`GET /api/v1/me failed with ${response.status}`);
  return data;
});

/** Keeps a post-login redirect on this site: only same-origin relative paths. */
export function safeNextPath(next: string | string[] | undefined): string {
  const value = Array.isArray(next) ? next[0] : next;
  if (!value || !value.startsWith("/") || value.startsWith("//") || value.startsWith("/\\")) return "/dashboard";
  return value;
}
