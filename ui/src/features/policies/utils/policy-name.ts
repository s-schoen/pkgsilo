import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";

// The name a policy shows by: its name, else its id, since the actor may be denied the name.
export function policyName(policy: PolicyResponse): string {
  return policy.name ?? policy.id;
}
