import { createApiClient } from "@assessment/api-client";

const AUTH_PATHS = ["/api/v1/auth/login", "/api/v1/auth/refresh", "/api/v1/auth/logout"];

let refreshing: Promise<boolean> | null = null;

/**
 * Renews the session with the httpOnly refresh cookie. Concurrent callers
 * share one request, so a burst of 401s rotates the refresh token once.
 */
export function refreshSession(): Promise<boolean> {
  refreshing ??= fetch("/api/v1/auth/refresh", { method: "POST", credentials: "include" })
    .then((res) => res.ok)
    .catch(() => false)
    .finally(() => {
      refreshing = null;
    });
  return refreshing;
}

/**
 * fetch for the browser client: when a recruiter call gets 401 (the 15-minute
 * access token expired), refresh once and retry; if refresh fails too, go to
 * the login page.
 */
async function fetchWithRefresh(input: Request): Promise<Response> {
  const path = new URL(input.url, window.location.origin).pathname;
  if (AUTH_PATHS.includes(path) || !path.startsWith("/api/")) return fetch(input);

  const retry = input.clone();
  const res = await fetch(input);
  if (res.status !== 401) return res;
  if (await refreshSession()) return fetch(retry);
  const next = window.location.pathname + window.location.search;
  window.location.assign(new URL(`/login?next=${encodeURIComponent(next)}`, window.location.origin).href);
  return res;
}

/** Browser client: same origin; Next rewrites /api and /healthz to the Go API. */
export const api = createApiClient({
  baseUrl: "",
  fetch: typeof window === "undefined" ? undefined : fetchWithRefresh,
});

/** Server client for server components and route handlers. */
export function serverApi(headers?: Record<string, string>) {
  return createApiClient({
    baseUrl: process.env.API_INTERNAL_URL ?? "http://localhost:8080",
    headers,
  });
}
