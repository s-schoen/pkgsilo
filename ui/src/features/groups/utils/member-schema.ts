import { z } from "zod/v4";

import { m } from "@/paraglide/messages.js";

// The values of the add member dialog's form: the id of the picked identity, or null while there's
// none.
export type AddMemberFormValues = {
  identityId: string | null;
};

// The rules of the add member dialog's form: an identity must be picked. The message is a function,
// so that it follows the locale at the time of the check.
export const addMemberFormSchema = z.object({
  identityId: z
    .string()
    .nullable()
    .refine((value) => value !== null, { error: () => m.groupMemberIdentityRequired() }),
});
