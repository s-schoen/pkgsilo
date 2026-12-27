import { describe, expect, it } from "vitest";

import { describeCedarAction } from "@/features/policies/utils/cedar-action-description.ts";
import { cedarActionDetails } from "@/features/policies/utils/cedar-action-details.ts";
import { cedarActionGroups } from "@/features/policies/utils/cedar-schema.ts";
import { m } from "@/paraglide/messages.js";

describe("cedarActionDetails", () => {
  it("tells what an action applies to", () => {
    expect(cedarActionDetails("repository:pull")).toEqual({
      description: describeCedarAction("repository:pull"),
      facts: [
        { label: m.cedarActionPrincipal(), values: ["Identity", "Anonymous"], more: 0 },
        { label: m.cedarActionResource(), values: ["Repository"], more: 0 },
        { label: m.cedarActionContext(), values: ["distribution"], more: 0 },
      ],
    });
  });

  it("tells the groups of an action", () => {
    expect(cedarActionDetails("session:read:clientIp")?.facts).toContainEqual({
      label: m.cedarActionGroups(),
      values: ["read", "session:readFields"],
      more: 0,
    });
  });

  it("tells the actions of a group, and how many it leaves out", () => {
    const { facts = [] } = cedarActionDetails("read") ?? {};
    const actions = cedarActionGroups.get("read")?.actions ?? [];

    expect(facts).toEqual([
      { label: m.cedarActionActions(), values: actions.slice(0, 10), more: actions.length - 10 },
    ]);
    expect(actions.length).toBeGreaterThan(10);
  });

  it("knows no other action", () => {
    expect(cedarActionDetails("nope")).toBeUndefined();
  });
});
