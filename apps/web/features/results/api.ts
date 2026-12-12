"use client";

import { ApiError, type ApiErrorBody, type Schemas, unwrap } from "@assessment/api-client";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";

export type ResultsList = Schemas["ResultsList"];
export type ResultRow = Schemas["ResultRow"];
export type ResultModule = Schemas["ResultModule"];
export type AttemptDetail = Schemas["AttemptDetail"];
export type ModuleDetail = Schemas["ModuleDetail"];
export type QuestionReview = Schemas["QuestionReview"];
export type SubmissionReview = Schemas["SubmissionReview"];
export type CaseReview = Schemas["CaseReview"];
export type Review = Schemas["Review"];
export type SaveReviewRequest = Schemas["SaveReviewRequest"];
export type ModuleProgress = Schemas["ModuleProgress"];
export type AttemptStatus = Schemas["AttemptStatus"];

export type SortKey = "score" | "name" | "started_at" | "finished_at" | "rating" | "flags";

/** The results list's sort and filters; the CSV export takes the same. */
export interface ResultsQuery {
  sort: SortKey;
  order: "asc" | "desc";
  status?: AttemptStatus;
  passed?: boolean;
  q?: string;
}

/** Score, rating and flags sort highest first; the rest A to Z / oldest first. */
export function defaultOrder(sort: SortKey): "asc" | "desc" {
  return sort === "score" || sort === "rating" || sort === "flags" ? "desc" : "asc";
}

export const resultKeys = {
  all: ["results"] as const,
  list: (testId: string, q: ResultsQuery) => ["results", "list", testId, q] as const,
  attempt: (id: string) => ["results", "attempt", id] as const,
};

function query(q: ResultsQuery) {
  return { sort: q.sort, order: q.order, status: q.status, passed: q.passed, q: q.q || undefined };
}

/** A test's results; polls every 10 s while an attempt is in progress or grading. */
export function useResults(testId: string, q: ResultsQuery) {
  return useQuery({
    queryKey: resultKeys.list(testId, q),
    queryFn: () =>
      unwrap(api.GET("/api/v1/tests/{id}/results", { params: { path: { id: testId }, query: query(q) } })),
    placeholderData: keepPreviousData,
    refetchInterval: (r) =>
      r.state.data?.items.some((i) => i.status === "in_progress" || (i.status === "finished" && i.total_score === null))
        ? 10_000
        : false,
  });
}

/** One attempt; polls every 5 s while a code submit is grading. */
export function useAttempt(id: string) {
  return useQuery({
    queryKey: resultKeys.attempt(id),
    queryFn: () => unwrap(api.GET("/api/v1/attempts/{id}", { params: { path: { id } } })),
    refetchInterval: (r) =>
      r.state.data?.modules.some((m) =>
        m.questions.some((q) => q.code?.submission && ["queued", "running"].includes(q.code.submission.status)),
      )
        ? 5000
        : false,
  });
}

export function useSaveReview(attemptId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: SaveReviewRequest) =>
      unwrap(api.PUT("/api/v1/attempts/{id}/review", { params: { path: { id: attemptId } }, body })),
    onSuccess: (review) => {
      qc.setQueryData<AttemptDetail>(resultKeys.attempt(attemptId), (d) => (d ? { ...d, review } : d));
      return qc.invalidateQueries({ queryKey: ["results", "list"] });
    },
  });
}

/** Re-grades a code submit (M6) and refreshes the attempt. */
export function useRegrade(attemptId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (submissionId: string) =>
      unwrap(api.POST("/api/v1/code-submissions/{id}/regrade", { params: { path: { id: submissionId } } })),
    onSuccess: () =>
      Promise.all([
        qc.invalidateQueries({ queryKey: resultKeys.attempt(attemptId) }),
        qc.invalidateQueries({ queryKey: ["results", "list"] }),
      ]),
  });
}

/** Downloads the CSV export through the API client, so an expired session refreshes first. */
export async function downloadCsv(testId: string, q: ResultsQuery) {
  const { data, error, response } = await api.GET("/api/v1/tests/{id}/export.csv", {
    params: { path: { id: testId }, query: query(q) },
    parseAs: "blob",
  });
  if (!response.ok || !data) throw new ApiError(response.status, error as ApiErrorBody | undefined, "Export failed");
  const name = /filename="([^"]+)"/.exec(response.headers.get("Content-Disposition") ?? "")?.[1] ?? "results.csv";
  const url = URL.createObjectURL(data);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  a.click();
  URL.revokeObjectURL(url);
}
