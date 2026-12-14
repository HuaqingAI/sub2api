import type { GroupOpenAIFastPolicy } from "@/types";

export function supportsGroupOpenAIFast(platform: string): boolean {
  return platform === "openai" || platform === "composite";
}

export function normalizeGroupOpenAIFast(
  platform: string,
  enabled: boolean,
): boolean {
  return supportsGroupOpenAIFast(platform) && enabled;
}

export function normalizeGroupOpenAIFastPolicy(
  platform: string,
  policy: string | null | undefined,
): GroupOpenAIFastPolicy {
  if (
    supportsGroupOpenAIFast(platform) &&
    (policy === "downgrade" || policy === "deny")
  ) {
    return policy;
  }
  return "allow";
}
