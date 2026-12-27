import { describe, expect, it } from "vitest";

import {
  allDistributions,
  exclusiveDistributions,
  policyTemplateFormSchema,
  textToAppend,
} from "@/features/policies/utils/policy-template-form.ts";
import { m } from "@/paraglide/messages.js";

import type { PolicyTemplateFormValues } from "@/features/policies/utils/policy-template-form.ts";

const nothing: PolicyTemplateFormValues = {
  template: null,
  repositoryId: null,
  principalId: null,
  distributions: [],
};

function errors(values: PolicyTemplateFormValues) {
  const { error } = policyTemplateFormSchema.safeParse(values);
  return Object.fromEntries((error?.issues ?? []).map(({ path, message }) => [path[0], message]));
}

describe("policyTemplateFormSchema", () => {
  it("asks for what the public template needs", () => {
    expect(errors({ ...nothing, template: "public" })).toEqual({
      repositoryId: m.policyTemplateRepositoryRequired(),
      distributions: m.policyTemplateDistributionsRequired(),
    });
  });

  it.each(["publish", "pull"] as const)("asks for a principal too for %s", (template) => {
    expect(errors({ ...nothing, template })).toEqual({
      repositoryId: m.policyTemplateRepositoryRequired(),
      principalId: m.policyTemplatePrincipalRequired(),
      distributions: m.policyTemplateDistributionsRequired(),
    });
  });

  it("asks for a template", () => {
    expect(errors(nothing)).toHaveProperty("template", m.policyTemplateRequired());
  });

  it("takes complete values", () => {
    const values = { ...nothing, repositoryId: "r", distributions: ["stable"] };
    expect(errors({ ...values, template: "public" })).toEqual({});
    expect(errors({ ...values, template: "pull", principalId: "p" })).toEqual({});
  });
});

describe("exclusiveDistributions", () => {
  const names = ["stable", "testing"];

  it.each([
    ["all after a single one", ["stable", allDistributions], [allDistributions]],
    ["a single one after all", [allDistributions, "testing"], ["testing"]],
    ["single ones in the repository's order", ["testing", "stable"], ["stable", "testing"]],
    ["none", [], []],
  ])("keeps %s", (_, checked, expected) => {
    expect(exclusiveDistributions(checked, names)).toEqual(expected);
  });
});

describe("textToAppend", () => {
  it.each([
    ["an empty source", "", "new"],
    ["a source without a line break at the end", "old;", "\n\nnew"],
    ["a source with one", "old;\n", "\nnew"],
    ["a source with an empty line at the end", "old;\n\n", "new"],
    ["a source with a blank line at the end", "old;\n  \n", "new"],
  ])("follows %s", (_, source, expected) => {
    expect(textToAppend(source, "new")).toBe(expected);
  });
});
