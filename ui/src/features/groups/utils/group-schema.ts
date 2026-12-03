import { CreateGroupBody, PatchGroupBody } from "@/api/gen/zod/groups/groups.zod.ts";
import { m } from "@/paraglide/messages.js";
import { nameSchema } from "@/utils/name-schema.ts";

// The rules of a group's fields, as the API's service checks them (feature/group/service, NameRules):
// the generated schemas check only the types, since the API states the rules in descriptions. The
// messages are functions, so that they follow the locale at the time of the check.

// A group's name: 1 to 128 characters, not all whitespace, without control characters such as line
// breaks (nameSchema).
export const groupNameSchema = nameSchema(PatchGroupBody.shape.name.unwrap(), {
  required: () => m.groupNameRequired(),
  invalid: () => m.groupNameInvalid(),
});

// A new group: the generated schema of the create request, with the rules of its fields.
export const createGroupSchema = CreateGroupBody.extend({
  name: groupNameSchema,
});
