import { describe, expect, it } from "vitest";

import { policyNameSchema } from "@/features/policies/utils/policy-schema.ts";
import { fillPolicyTemplate } from "@/features/policies/utils/policy-templates.ts";

import type {
  PolicyTemplateValues,
  TemplateDistributions,
  TemplatePrincipal,
} from "@/features/policies/utils/policy-templates.ts";

// The ids that feature/policy/templates_test.go replaces with those of real objects.
const repository = { id: "0198c5a2-0000-7000-8000-000000000001", name: "internal" };
const identityId = "0198c5a2-0000-7000-8000-000000000002";
const groupId = "0198c5a2-0000-7000-8000-000000000003";

const distributionVariants: Array<[string, TemplateDistributions]> = [
  ["one", ["stable"]],
  ["several", ["stable", "testing"]],
  ["all", "all"],
];

const principals: Array<["publish" | "pull", string, TemplatePrincipal]> = [
  ["publish", "identity", { type: "Identity", id: identityId, name: "build-bot" }],
  ["publish", "group", { type: "Group", id: groupId, name: "builders" }],
  ["pull", "identity", { type: "Identity", id: identityId, name: "web-01" }],
  ["pull", "group", { type: "Group", id: groupId, name: "Web servers" }],
];

// Every template with every variant, by the name of its pinned file.
const variants = distributionVariants.flatMap(
  ([amount, distributions]): Array<[string, PolicyTemplateValues]> => [
    [`public-${amount}`, { template: "public", repository, distributions }],
    ...principals.map(([template, kind, principal]): [string, PolicyTemplateValues] => [
      `${template}-${kind}-${amount}`,
      { template, principal, repository, distributions },
    ]),
  ],
);

describe("fillPolicyTemplate", () => {
  // The end-to-end test of the policy feature uses the same files as policies. After a deliberate
  // change, `task ui:test:unit -- policy-templates -u` rewrites them.
  it.each(variants)("writes the pinned Cedar of %s", async (file, values) => {
    await expect(`${fillPolicyTemplate(values).source}\n`).toMatchFileSnapshot(
      `../../../../../feature/policy/testdata/templates/${file}.cedar`,
    );
  });

  it.each([
    ["public", ["stable"], "public-internal-stable"],
    ["publish", ["stable", "testing"], "publish-internal-stable-testing"],
    ["pull", "all", "pull-internal"],
  ] as const)("suggests a name for %s with %s", (template, distributions, name) => {
    const values = {
      repository,
      principal: principals[0][2],
      distributions: distributions === "all" ? distributions : [...distributions],
    };
    expect(fillPolicyTemplate({ template, ...values }).name).toBe(name);
  });

  it("cuts a long name to the length that a policy's name may have", () => {
    const distributions = Array.from({ length: 20 }, (_, index) => `distribution-${index}`);
    const { name } = fillPolicyTemplate({ template: "public", repository, distributions });

    expect(name).toHaveLength(128);
    expect(name).toMatch(/^public-internal-distribution-0-distribution-1-/);
    expect(policyNameSchema.safeParse(name).success).toBe(true);
  });
});
