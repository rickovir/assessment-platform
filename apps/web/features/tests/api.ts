"use client";

import { type Schemas, unwrap } from "@assessment/api-client";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";

export type Test = Schemas["Test"];
export type TestDetail = Schemas["TestDetail"];
export type TestStatus = Schemas["TestStatus"];
export type TestModule = Schemas["TestModule"];
export type TestModuleInput = Schemas["TestModuleInput"];
export type CreateTestRequest = Schemas["CreateTestRequest"];
export type UpdateTestRequest = Schemas["UpdateTestRequest"];
export type Invitation = Schemas["Invitation"];
export type InvitationStatus = Schemas["InvitationStatus"];
export type InviteRequest = Schemas["InviteRequest"];
export type InviteResult = Schemas["InviteResult"];

export const testKeys = {
  all: ["tests"] as const,
  list: (status?: TestStatus) => ["tests", "list", status ?? "all"] as const,
  test: (id: string) => ["tests", "test", id] as const,
  invitations: (id: string) => ["tests", "test", id, "invitations"] as const,
};

export function useTests(status?: TestStatus) {
  return useQuery({
    queryKey: testKeys.list(status),
    queryFn: () => unwrap(api.GET("/api/v1/tests", { params: { query: { status, limit: 100 } } })),
  });
}

export function useTest(id: string) {
  return useQuery({
    queryKey: testKeys.test(id),
    queryFn: () => unwrap(api.GET("/api/v1/tests/{id}", { params: { path: { id } } })),
  });
}

/** A test's invitations; polls every 5 s while any email is still queued. */
export function useInvitations(testId: string) {
  return useQuery({
    queryKey: testKeys.invitations(testId),
    queryFn: () =>
      unwrap(api.GET("/api/v1/tests/{id}/invitations", { params: { path: { id: testId }, query: { limit: 100 } } })),
    refetchInterval: (q) => (q.state.data?.items.some((i) => i.status === "pending" && !i.last_error) ? 5000 : false),
  });
}

export function useCreateTest() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateTestRequest) => unwrap(api.POST("/api/v1/tests", { body })),
    onSuccess: (t) => {
      qc.setQueryData(testKeys.test(t.id), t);
      return qc.invalidateQueries({ queryKey: ["tests", "list"] });
    },
  });
}

/** Saves the test form: its fields, then (drafts only) its modules. */
export function useSaveTest(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async ({ fields, modules }: { fields: UpdateTestRequest; modules?: TestModuleInput[] }) => {
      let t = await unwrap(api.PATCH("/api/v1/tests/{id}", { params: { path: { id } }, body: fields }));
      if (modules) {
        t = await unwrap(api.PUT("/api/v1/tests/{id}/modules", { params: { path: { id } }, body: { modules } }));
      }
      return t;
    },
    onSuccess: (t) => {
      qc.setQueryData(testKeys.test(id), t);
      return qc.invalidateQueries({ queryKey: ["tests", "list"] });
    },
  });
}

export function usePublishTest(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/tests/{id}/publish", { params: { path: { id } } })),
    onSuccess: (t) => {
      qc.setQueryData(testKeys.test(id), t);
      // Publishing locks modules in the library.
      return Promise.all([
        qc.invalidateQueries({ queryKey: ["tests", "list"] }),
        qc.invalidateQueries({ queryKey: ["library"] }),
      ]);
    },
  });
}

export function useDeleteTest(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const { response, error } = await api.DELETE("/api/v1/tests/{id}", { params: { path: { id } } });
      if (!response.ok) throw new Error(error?.error.message ?? "Delete failed");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: testKeys.all }),
  });
}

export function useInvite(testId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: InviteRequest) =>
      unwrap(api.POST("/api/v1/tests/{id}/invitations", { params: { path: { id: testId } }, body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: testKeys.test(testId) }),
  });
}

export function useResend(testId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => unwrap(api.POST("/api/v1/invitations/{id}/resend", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: testKeys.invitations(testId) }),
  });
}
