import { expect, it } from "vitest";

import { entityTypeIcons } from "@/features/policies/components/cedar-completions.ts";
import { cedarEntityTypes } from "@/features/policies/utils/cedar-schema.ts";

it("has an icon for every entity type of the schema", () => {
  expect([...cedarEntityTypes.keys()].filter((type) => !entityTypeIcons.has(type))).toEqual([]);
});
