import { z } from "zod";

export const mcpFormSchema = z.object({
  name: z.string().min(1),
  displayName: z.string(),
  transport: z.enum(["stdio", "sse", "streamable-http", "webdav"]),
  command: z.string(),
  args: z.string(),
  url: z.string(),
  headers: z.record(z.string(), z.string()),
  env: z.record(z.string(), z.string()),
  webdavIp: z.string(),
  webdavPort: z.coerce.number().min(1).max(65535),
  webdavDavSuffix: z.string(),
  webdavUsername: z.string(),
  webdavPassword: z.string(),
  toolPrefix: z.string(),
  timeout: z.number().min(1),
  enabled: z.boolean(),
  requireUserCreds: z.boolean(),
});

export type MCPFormData = z.infer<typeof mcpFormSchema>;
