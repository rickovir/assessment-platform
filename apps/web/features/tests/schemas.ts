import { z } from "zod";

/** One module row of the test form. */
export const testModuleRowSchema = z.object({
  moduleId: z.string().uuid(),
  name: z.string(),
  type: z.enum(["mcq", "programming"]),
  timeLimitMinutes: z.number().int().min(1, "At least 1 minute").max(1440, "At most 24 hours"),
  passingGrade: z.number().min(0, "0 to 100").max(100, "0 to 100"),
  languageIds: z.array(z.number().int()),
});
export type TestModuleRow = z.infer<typeof testModuleRowSchema>;

/** The one-form test builder (FR-06). Mirrors the API's limits. */
export const testFormSchema = z
  .object({
    name: z.string().trim().min(1, "Enter a name").max(200, "At most 200 characters"),
    intro: z.string().max(20000, "At most 20,000 characters"),
    deadline: z.string().min(1, "Choose a deadline"),
    sequential: z.boolean(),
    modules: z.array(testModuleRowSchema).max(20, "At most 20 modules"),
  })
  .superRefine((v, ctx) => {
    const at = new Date(v.deadline);
    if (Number.isNaN(at.getTime()) || at.getTime() <= Date.now()) {
      ctx.addIssue({ code: "custom", path: ["deadline"], message: "The deadline must be in the future" });
    }
    v.modules.forEach((m, i) => {
      if (m.type === "programming" && m.languageIds.length === 0) {
        ctx.addIssue({ code: "custom", path: ["modules", i, "languageIds"], message: "Choose at least one language" });
      }
    });
  });
export type TestForm = z.infer<typeof testFormSchema>;

/** A Date as the value of an <input type="datetime-local"> in local time. */
export function toLocalInput(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** "Fri 18 Dec 2026, 17:00" in the viewer's time zone. */
export function formatDateTime(iso: string): string {
  return new Date(iso).toLocaleString(undefined, {
    weekday: "short",
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

/**
 * Turns publish errors keyed "modules.2.questions.1" into readable lines,
 * using the module names of the form.
 */
export function publishProblems(fields: Record<string, string>, moduleNames: string[]): string[] {
  return Object.entries(fields)
    .sort(([a], [b]) => a.localeCompare(b, undefined, { numeric: true }))
    .map(([key, msg]) => {
      const m = /^modules\.(\d+)(?:\.questions\.(\d+)|\.(.+))?$/.exec(key);
      if (!m) return key === "deadline_at" ? `Deadline: ${msg}` : key === "modules" ? `Modules: ${msg}` : `${key}: ${msg}`;
      const name = moduleNames[Number(m[1]) - 1] ?? `Module ${m[1]}`;
      if (m[2]) return `${name}, question ${m[2]}: ${msg}`;
      if (m[3] === "allowed_language_ids") return `${name}: ${msg}`;
      return `${name}: ${msg}`;
    });
}
