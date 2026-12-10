import { createApiClient } from "@assessment/api-client";

/** Browser client: same origin; Next rewrites /api and /healthz to the Go API. */
export const api = createApiClient({ baseUrl: "" });

/** Server client for server components and route handlers. */
export function serverApi(headers?: Record<string, string>) {
  return createApiClient({
    baseUrl: process.env.API_INTERNAL_URL ?? "http://localhost:8080",
    headers,
  });
}
