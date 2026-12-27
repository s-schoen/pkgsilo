import { describe, expect, it } from "vitest";

import {
  cedarActionGroups,
  cedarActions,
  cedarEntityTypes,
} from "@/features/policies/utils/cedar-schema.ts";
import { allActions } from "@/mocks/actions.ts";

// The tests run on the server's real schema, which app/schema_test.go pins.
describe("cedarEntityTypes", () => {
  it("has the parents and attributes of a type", () => {
    expect(cedarEntityTypes.get("Package")).toEqual({
      name: "Package",
      parents: ["Repository"],
      attributes: new Map([
        ["architecture", "String"],
        ["name", "String"],
        ["version", "String"],
      ]),
    });
  });

  it("has the entity type of an attribute", () => {
    expect(cedarEntityTypes.get("APIKey")?.attributes).toEqual(new Map([["owner", "Identity"]]));
  });

  it("has a type without parents and attributes", () => {
    expect(cedarEntityTypes.get("Anonymous")).toEqual({
      name: "Anonymous",
      parents: [],
      attributes: new Map(),
    });
  });
});

describe("cedarActions", () => {
  it("has the types and the context of an action", () => {
    expect(cedarActions.get("repository:pull")).toEqual({
      id: "repository:pull",
      principalTypes: ["Identity", "Anonymous"],
      resourceTypes: ["Repository"],
      context: new Map([["distribution", "String"]]),
      groups: [],
    });
  });

  it("has the groups of an action", () => {
    const action = cedarActions.get("package:read:name");

    expect(action?.context).toEqual(new Map());
    expect(action?.groups.toSorted()).toEqual(["package:readFields", "read"]);
  });

  it("has every action, but no group", () => {
    expect([...cedarActions.keys()].toSorted()).toEqual(allActions.toSorted());
  });

  it("names only declared types and groups", () => {
    const all = [...cedarActions.values()];
    const types = all.flatMap((action) => [...action.principalTypes, ...action.resourceTypes]);
    const groups = all.flatMap((action) => action.groups);

    expect(types.filter((type) => !cedarEntityTypes.has(type))).toEqual([]);
    expect(groups.filter((group) => !cedarActionGroups.has(group))).toEqual([]);
  });
});

describe("cedarActionGroups", () => {
  it("has the actions of all types that are in a group", () => {
    const actions = cedarActionGroups.get("read")?.actions;

    expect(actions).toContain("package:download");
    expect(actions).toContain("identity:read:username");
    expect(actions).not.toContain("package:publish");
  });

  it("has all actions of a group", () => {
    expect(cedarActionGroups.get("group:update")).toEqual({
      id: "group:update",
      actions: ["group:update:name"],
    });
  });

  it("has no action that is no group", () => {
    expect(cedarActionGroups.has("repository:pull")).toBe(false);
  });
});
