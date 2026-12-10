// Typed API client generated from packages/api-contract/openapi.yaml.
// Do not hand-write request types: add the path to openapi.yaml and run `make gen`.
import createClient, { type Middleware } from "openapi-fetch";
import type { components, paths } from "./schema";

export type { components, paths };
export type Schemas = components["schemas"];
export type ApiErrorBody = Schemas["ErrorResponse"];
export type ApiErrorCode = ApiErrorBody["error"]["code"];

export type ApiClient = ReturnType<typeof createApiClient>;

export interface ApiClientOptions {
  /** "" in the browser (same origin, proxied by Next); the API URL on the server. */
  baseUrl: string;
  /** Extra headers for every request, e.g. a forwarded request ID. */
  headers?: Record<string, string>;
  /** Custom fetch, e.g. one that refreshes the session on 401. openapi-fetch calls it with a Request. */
  fetch?: (input: Request) => Promise<Response>;
}

/** Thrown by `unwrap` so callers (and TanStack Query) see one error shape. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: ApiErrorCode | "network_error";
  readonly fields?: Record<string, string>;

  constructor(status: number, body: ApiErrorBody | undefined, fallback: string) {
    super(body?.error.message ?? fallback);
    this.name = "ApiError";
    this.status = status;
    this.code = body?.error.code ?? (status === 0 ? "network_error" : "internal");
    this.fields = body?.error.fields;
  }
}

export function createApiClient(opts: ApiClientOptions) {
  const client = createClient<paths>({
    baseUrl: opts.baseUrl,
    headers: opts.headers,
    fetch: opts.fetch,
    credentials: "include",
  });
  const json: Middleware = {
    onRequest({ request }) {
      if (!request.headers.has("Accept")) request.headers.set("Accept", "application/json");
      return request;
    },
  };
  client.use(json);
  return client;
}

/**
 * Returns `data` or throws ApiError, for use inside TanStack Query functions:
 *   queryFn: () => unwrap(api.GET("/healthz"))
 */
export async function unwrap<T>(
  call: Promise<{ data?: T; error?: unknown; response: Response }>,
): Promise<T> {
  const { data, error, response } = await call;
  if (response.ok && data !== undefined) return data;
  throw new ApiError(response.status, error as ApiErrorBody | undefined, response.statusText);
}
