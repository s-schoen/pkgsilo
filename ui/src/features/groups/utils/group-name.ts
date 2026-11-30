import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";

// The name a group shows by: its name, else its id, since the actor may be denied the name.
export function groupName(group: GroupResponse): string {
  return group.name ?? group.id;
}
