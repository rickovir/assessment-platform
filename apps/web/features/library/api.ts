"use client";

import { type Schemas, unwrap } from "@assessment/api-client";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "@/lib/api";

export type Module = Schemas["Module"];
export type ModuleType = Schemas["ModuleType"];
export type Question = Schemas["Question"];
export type QuestionInput = Schemas["QuestionInput"];
export type TestCaseInput = Schemas["TestCaseInput"];
export type Language = Schemas["Language"];
export type CreateModuleRequest = Schemas["CreateModuleRequest"];
export type UpdateModuleRequest = Schemas["UpdateModuleRequest"];

export interface ModuleFilters {
  type?: ModuleType;
  tag?: string;
  q?: string;
}

export const libraryKeys = {
  all: ["library"] as const,
  modules: (f: ModuleFilters) => ["library", "modules", f] as const,
  module: (id: string) => ["library", "module", id] as const,
  questions: (moduleId: string) => ["library", "module", moduleId, "questions"] as const,
  question: (id: string) => ["library", "question", id] as const,
  languages: ["library", "languages"] as const,
};

export function useModules(f: ModuleFilters) {
  return useQuery({
    queryKey: libraryKeys.modules(f),
    queryFn: () =>
      unwrap(
        api.GET("/api/v1/modules", {
          params: { query: { type: f.type, tag: f.tag || undefined, q: f.q || undefined, limit: 100 } },
        }),
      ),
  });
}

export function useModule(id: string) {
  return useQuery({
    queryKey: libraryKeys.module(id),
    queryFn: () => unwrap(api.GET("/api/v1/modules/{id}", { params: { path: { id } } })),
  });
}

export function useQuestions(moduleId: string) {
  return useQuery({
    queryKey: libraryKeys.questions(moduleId),
    queryFn: () => unwrap(api.GET("/api/v1/modules/{id}/questions", { params: { path: { id: moduleId } } })),
  });
}

/** One question; polls every 2 s while a Verify is pending. */
export function useQuestion(id: string) {
  return useQuery({
    queryKey: libraryKeys.question(id),
    queryFn: () => unwrap(api.GET("/api/v1/questions/{id}", { params: { path: { id } } })),
    refetchInterval: (q) => (q.state.data?.verification.status === "pending" ? 2000 : false),
  });
}

export function useLanguages() {
  return useQuery({
    queryKey: libraryKeys.languages,
    queryFn: () => unwrap(api.GET("/api/v1/languages")),
    staleTime: 5 * 60_000,
  });
}

export function useCreateModule() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateModuleRequest) => unwrap(api.POST("/api/v1/modules", { body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: libraryKeys.all }),
  });
}

export function useUpdateModule(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: UpdateModuleRequest) =>
      unwrap(api.PATCH("/api/v1/modules/{id}", { params: { path: { id } }, body })),
    onSuccess: (m) => {
      qc.setQueryData(libraryKeys.module(id), m);
      return qc.invalidateQueries({ queryKey: ["library", "modules"] });
    },
  });
}

export function useArchiveModule(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const { response, error } = await api.DELETE("/api/v1/modules/{id}", { params: { path: { id } } });
      if (!response.ok) throw new Error(error?.error.message ?? "Archive failed");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: libraryKeys.all }),
  });
}

export function useCopyModule(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => unwrap(api.POST("/api/v1/modules/{id}/copy", { params: { path: { id } } })),
    onSuccess: () => qc.invalidateQueries({ queryKey: libraryKeys.all }),
  });
}

export function useCreateQuestion(moduleId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: QuestionInput) =>
      unwrap(api.POST("/api/v1/modules/{id}/questions", { params: { path: { id: moduleId } }, body })),
    onSuccess: () => qc.invalidateQueries({ queryKey: libraryKeys.module(moduleId) }),
  });
}

function useQuestionMutation<T>(id: string, fn: (vars: T) => Promise<Question>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: (q) => {
      qc.setQueryData(libraryKeys.question(id), q);
      return qc.invalidateQueries({ queryKey: libraryKeys.questions(q.module_id) });
    },
  });
}

export function useUpdateQuestion(id: string) {
  return useQuestionMutation(id, (body: QuestionInput) =>
    unwrap(api.PATCH("/api/v1/questions/{id}", { params: { path: { id } }, body })),
  );
}

export function useReplaceTestCases(id: string) {
  return useQuestionMutation(id, (cases: TestCaseInput[]) =>
    unwrap(api.PUT("/api/v1/questions/{id}/test-cases", { params: { path: { id } }, body: { cases } })),
  );
}

export function useVerifyQuestion(id: string) {
  return useQuestionMutation(id, () =>
    unwrap(api.POST("/api/v1/questions/{id}/verify", { params: { path: { id } } })),
  );
}

export function useDeleteQuestion(id: string, moduleId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const { response, error } = await api.DELETE("/api/v1/questions/{id}", { params: { path: { id } } });
      if (!response.ok) throw new Error(error?.error.message ?? "Delete failed");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: libraryKeys.module(moduleId) }),
  });
}
