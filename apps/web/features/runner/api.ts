"use client";

import { ApiError, type Schemas, createApiClient, unwrap } from "@assessment/api-client";

export type CandidateSession = Schemas["CandidateSession"];
export type AttemptState = Schemas["AttemptState"];
export type ModuleSlot = Schemas["ModuleSlot"];
export type ModuleRun = Schemas["ModuleRun"];
export type CandidateQuestion = Schemas["CandidateQuestion"];
export type SavedAnswer = Schemas["SavedAnswer"];
export type AnswerResponse = Schemas["AnswerResponse"];
export type SaveAnswerRequest = Schemas["SaveAnswerRequest"];
export type CodeRequest = Schemas["CodeRequest"];
export type CodeSubmission = Schemas["CodeSubmission"];
export type Language = Schemas["Language"];

/**
 * The candidate's client. Unlike the recruiter client it never refreshes a
 * session or redirects to /login: the attempt cookie comes from opening the
 * link (GET /c/{token}), which the runner layout does on every load.
 */
export const candidateApi = createApiClient({ baseUrl: "" });

/** A fresh Idempotency-Key for one write; retries of that write reuse it. */
export function idempotencyKey(): string {
  return crypto.randomUUID();
}

export function openLink(token: string) {
  return unwrap(candidateApi.GET("/api/v1/c/{token}", { params: { path: { token } }, cache: "no-store" }));
}

export function getAttempt() {
  return unwrap(candidateApi.GET("/api/v1/c/attempt", { cache: "no-store" }));
}

export function getModule(id: string) {
  return unwrap(candidateApi.GET("/api/v1/c/modules/{id}", { params: { path: { id } }, cache: "no-store" }));
}

export function startModule(id: string) {
  return unwrap(
    candidateApi.POST("/api/v1/c/modules/{id}/start", {
      params: { path: { id }, header: { "Idempotency-Key": idempotencyKey() } },
    }),
  );
}

export function submitModule(id: string) {
  return unwrap(
    candidateApi.POST("/api/v1/c/modules/{id}/submit", {
      params: { path: { id }, header: { "Idempotency-Key": idempotencyKey() } },
    }),
  );
}

export function finishAttempt() {
  return unwrap(
    candidateApi.POST("/api/v1/c/finish", { params: { header: { "Idempotency-Key": idempotencyKey() } } }),
  );
}

export function saveAnswer(questionId: string, body: SaveAnswerRequest, key: string) {
  return unwrap(
    candidateApi.PUT("/api/v1/c/answers/{questionId}", {
      params: { path: { questionId }, header: { "Idempotency-Key": key } },
      body,
    }),
  );
}

export function runCode(questionId: string, body: CodeRequest) {
  return unwrap(
    candidateApi.POST("/api/v1/c/questions/{questionId}/run", {
      params: { path: { questionId }, header: { "Idempotency-Key": idempotencyKey() } },
      body,
    }),
  );
}

export function submitCode(questionId: string, body: CodeRequest) {
  return unwrap(
    candidateApi.POST("/api/v1/c/questions/{questionId}/submit-code", {
      params: { path: { questionId }, header: { "Idempotency-Key": idempotencyKey() } },
      body,
    }),
  );
}

export function getSubmission(id: string) {
  return unwrap(candidateApi.GET("/api/v1/c/submissions/{id}", { params: { path: { id } }, cache: "no-store" }));
}

/** A message for the candidate from any error. */
export function errorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.code === "network_error") return "You are offline. We will keep trying.";
    if (err.fields) return Object.values(err.fields).join(" ");
    return err.message;
  }
  return "Something went wrong. Please try again.";
}

/** True when the server refused because time is up or the module is closed. */
export function isClosed(err: unknown): boolean {
  return err instanceof ApiError && (err.status === 409 || err.status === 403);
}

/** True for a lost connection (fetch failed), which the offline queue retries. */
export function isNetwork(err: unknown): boolean {
  return !(err instanceof ApiError) || err.code === "network_error" || err.status >= 500 || err.status === 429;
}
