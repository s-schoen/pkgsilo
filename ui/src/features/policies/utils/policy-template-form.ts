import { z } from "zod/v4";

import { m } from "@/paraglide/messages.js";

import type { PolicyTemplateValues } from "@/features/policies/utils/policy-templates.ts";

// The templates that the dialog offers, by their id.
export type PolicyTemplateId = PolicyTemplateValues["template"];

// The option for all distributions, including future ones, among the names of single ones: no
// distribution can have this name.
export const allDistributions = "*";

// The values of the template dialog's form: the ids of what's picked, or null while nothing is, and
// the names of the distributions, or allDistributions alone.
export type PolicyTemplateFormValues = {
  template: PolicyTemplateId | null;
  repositoryId: string | null;
  // An identity's or a group's id; the public template has no such field and ignores it.
  principalId: string | null;
  distributions: Array<string>;
};

// Whether the template is for an identity or a group, which the user picks.
export function hasPrincipal(template: PolicyTemplateId | null): boolean {
  return template === "publish" || template === "pull";
}

// The rules of the template dialog's form: everything that the template's fields ask for must be
// picked. The messages are functions, so that they follow the locale at the time of the check.
export const policyTemplateFormSchema = z
  .object({
    template: z
      .enum(["public", "publish", "pull"])
      .nullable()
      .refine((value) => value !== null, { error: () => m.policyTemplateRequired() }),
    repositoryId: z
      .string()
      .nullable()
      .refine((value) => value !== null, { error: () => m.policyTemplateRepositoryRequired() }),
    principalId: z.string().nullable(),
    distributions: z.array(z.string()).refine((value) => value.length > 0, {
      error: () => m.policyTemplateDistributionsRequired(),
    }),
  })
  .refine(({ template, principalId }) => !hasPrincipal(template) || principalId !== null, {
    path: ["principalId"],
    error: () => m.policyTemplatePrincipalRequired(),
  });

// The checked distributions after a change, whose newly checked box is the last of checked: all
// distributions and the single ones exclude each other, so the last one wins. The single ones are in
// the order of names, the repository's distributions, whatever order the user checked them in.
export function exclusiveDistributions(
  checked: ReadonlyArray<string>,
  names: ReadonlyArray<string>,
): Array<string> {
  if (checked.at(-1) === allDistributions) {
    return [allDistributions];
  }
  return checked
    .filter((name) => name !== allDistributions)
    .toSorted((a, b) => names.indexOf(a) - names.indexOf(b));
}

// What to add to the end of the source, so that the policy starts after an empty line, or is the
// whole source if there's none yet.
export function textToAppend(source: string, policy: string): string {
  if (source === "" || /\n[ \t]*\n$/.test(source)) {
    return policy;
  }
  return `${source.endsWith("\n") ? "\n" : "\n\n"}${policy}`;
}
