import { z } from "zod";
import { isValidSlug } from "@/lib/slug";

export const providerCreateSchema = z.object({
  name: z
    .string()
    .min(1, "Required")
    .refine(isValidSlug, "Only lowercase letters, numbers, and hyphens"),
  displayName: z.string().optional(),
  providerType: z.string().min(1, "Required"),
  apiBase: z.string().optional(),
  apiKey: z.string().optional(),
  wireApi: z.enum(["chat_completions", "responses"]).optional(),
  enabled: z.boolean(),
});

export type ProviderCreateFormData = z.infer<typeof providerCreateSchema>;
