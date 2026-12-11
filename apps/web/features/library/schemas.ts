import { ApiError } from "@assessment/api-client";
import { z } from "zod";

/** Module settings form (create and edit). Mirrors the API's limits. */
export const moduleFormSchema = z.object({
  name: z.string().trim().min(1, "Enter a name").max(200, "At most 200 characters"),
  type: z.enum(["mcq", "programming"]),
  complexity: z.enum(["easy", "medium", "complex"]),
  totalMinutes: z.number().int().min(1, "At least 1 minute").max(1440, "At most 24 hours"),
  tags: z.string().max(1100),
  intro: z.string().max(20000),
  shuffleQuestions: z.boolean(),
  shuffleOptions: z.boolean(),
  pointsCorrect: z.number().min(-1000).max(1000),
  pointsWrong: z.number().min(-1000).max(1000),
  pointsBlank: z.number().min(-1000).max(1000),
});
export type ModuleForm = z.infer<typeof moduleFormSchema>;

/** Splits "go, SQL , go" into ["go", "sql"]. */
export function parseTags(s: string): string[] {
  return [...new Set(s.split(",").map((t) => t.trim().toLowerCase()).filter(Boolean))];
}

/** Multiple-choice question form. */
export const mcqFormSchema = z
  .object({
    body: z.string().trim().min(1, "Enter the question").max(50000),
    imageUrl: z.union([z.literal(""), z.url("Enter an http or https URL")]),
    maxScore: z.number().min(0).max(1000),
    explanation: z.string().max(20000),
    options: z
      .array(z.object({ body: z.string().trim().min(1, "Option text is empty").max(5000), isCorrect: z.boolean() }))
      .min(2, "Add at least two options")
      .max(5, "At most five options (A to E)"),
  })
  .refine((v) => v.options.filter((o) => o.isCorrect).length === 1, {
    message: "Mark exactly one option correct",
    path: ["options"],
  });
export type McqForm = z.infer<typeof mcqFormSchema>;

/** Programming question form (test cases are saved separately). */
export const programmingFormSchema = z.object({
  body: z.string().trim().min(1, "Enter the problem statement").max(50000),
  imageUrl: z.union([z.literal(""), z.url("Enter an http or https URL")]),
  referenceLanguageId: z.number().int().positive("Choose the reference language"),
  referenceSource: z.string().max(65536, "At most 64 KB"),
  starterCode: z.record(z.string(), z.string().max(65536)),
  compareMode: z.enum(["trimmed", "exact"]),
  cpuTimeMs: z.number().int().refine((v) => v === 0 || (v >= 100 && v <= 15000), "0 for the default, or 100 to 15,000 ms"),
  memoryMb: z.number().int().refine((v) => v === 0 || (v >= 2 && v <= 512), "0 for the default, or 2 to 512 MB"),
});
export type ProgrammingForm = z.infer<typeof programmingFormSchema>;

export const testCasesSchema = z
  .array(
    z.object({
      stdin: z.string().max(262144),
      expected_output: z.string().max(262144),
      weight: z.number().gt(0, "Weight must be above 0").max(1000),
      is_sample: z.boolean(),
    }),
  )
  .min(1, "Add at least one test case")
  .max(20, "At most 20 test cases");

/** First message per field from a Zod error, keyed by the dotted path. */
export function zodFields(error: z.ZodError): Record<string, string> {
  const out: Record<string, string> = {};
  for (const issue of error.issues) {
    const key = issue.path.join(".");
    out[key] ??= issue.message;
  }
  return out;
}

/** A readable message for an API or network error. */
export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.fields && Object.keys(err.fields).length > 0) {
      return Object.entries(err.fields)
        .map(([k, v]) => `${k}: ${v}`)
        .join("; ");
    }
    return err.message;
  }
  return err instanceof Error ? err.message : "Something went wrong";
}
