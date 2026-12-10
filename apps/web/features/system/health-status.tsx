"use client";

import { ApiError, type Schemas } from "@assessment/api-client";
import { useQuery } from "@tanstack/react-query";
import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { api } from "@/lib/api";

type Health = Schemas["HealthResponse"];

// The M0 sample of the contract pipeline: openapi.yaml -> generated client -> TanStack Query.
async function fetchHealth(): Promise<Health> {
  const { data, error, response } = await api.GET("/healthz");
  if (data) return data;
  // 503 still carries a HealthResponse body describing what is down.
  if (error && response.status === 503) return error as Health;
  throw new ApiError(response.status, undefined, response.statusText);
}

export function HealthStatus() {
  const { data, error, isPending } = useQuery({
    queryKey: ["healthz"],
    queryFn: fetchHealth,
    refetchInterval: 10_000,
    retry: false,
  });

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          API status
          {isPending && <Badge variant="secondary">checking</Badge>}
          {data && <Badge variant={data.status === "ok" ? "success" : "destructive"}>{data.status}</Badge>}
          {error && <Badge variant="destructive">unreachable</Badge>}
        </CardTitle>
        <CardDescription>GET /healthz, refreshed every 10 seconds</CardDescription>
      </CardHeader>
      <CardContent>
        {data && (
          <ul className="grid gap-1 text-sm">
            {Object.entries(data.checks).map(([name, state]) => (
              <li key={name} className="flex justify-between">
                <span className="font-mono">{name}</span>
                <span className={state === "ok" ? "text-success" : "text-destructive"}>{state}</span>
              </li>
            ))}
          </ul>
        )}
        {error && (
          <p className="text-sm text-muted-foreground">
            Start the API with <code className="font-mono">make dev</code>.
          </p>
        )}
      </CardContent>
    </Card>
  );
}
