import { z } from "zod/v4";

import { m } from "@/paraglide/messages.js";

// The publish dialog's form: the name of the distribution to publish the packages into, null until
// one is chosen.
export const publishPackagesFormSchema = z.object({
  distribution: z
    .string()
    .nullable()
    .refine((name) => name !== null, { error: () => m.packagesPublishDistributionRequired() }),
});

export type PublishPackagesFormValues = z.input<typeof publishPackagesFormSchema>;
