import { z } from "zod/v4";

import { m } from "@/paraglide/messages.js";

import type { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";

// The upload dialog's form: the chosen file, null until one is chosen, and the names of the
// distributions to publish it into, which may be none.
export const uploadPackageFormSchema = z.object({
  file: z
    .instanceof(File)
    .nullable()
    .refine((file) => file !== null, { error: () => m.packageUploadFileRequired() }),
  distributions: z.array(z.string()),
});

export type UploadPackageFormValues = z.input<typeof uploadPackageFormSchema>;

// The extensions of a format's packages, which the file picker offers; both where the actor can't
// read the repository's format.
export function packageFileTypes(format: RepositoryResponseFormat | undefined): Array<string> {
  return format === undefined ? [".deb", ".rpm"] : [`.${format}`];
}
