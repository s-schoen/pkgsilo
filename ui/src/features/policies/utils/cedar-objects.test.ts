import { describe, expect, it } from "vitest";

import { cedarLanguage } from "@/features/policies/utils/cedar-language.ts";
import { cedarNameHints, namedEntityTypes } from "@/features/policies/utils/cedar-objects.ts";
import { m } from "@/paraglide/messages.js";

import type { CedarObject, CedarObjects } from "@/features/policies/utils/cedar-objects.ts";

const id = "00000000-0000-4000-8000-000000000001";

function list(...objects: Array<CedarObject>) {
  return new Map(objects.map((object) => [object.id, object]));
}

// The source with each hint in it, as the editor shows it.
function withHints(source: string, objects: CedarObjects) {
  const hints = cedarNameHints(cedarLanguage.parser.parse(source), source, objects);
  return hints
    .toReversed()
    .reduce(
      (text, hint) => `${text.slice(0, hint.position)}<${hint.text}>${text.slice(hint.position)}`,
      source,
    );
}

describe("cedarNameHints", () => {
  it("puts the name after each entity, in the scope, in a set and in a condition", () => {
    const objects = new Map([
      ["Group", list({ id, name: "Builders" })],
      ["Repository", list({ id, name: "internal" })],
    ]);

    expect(
      withHints(
        `permit (principal in Group::"${id}", action, resource) when { [Repository::"${id}"].contains(resource) };`,
        objects,
      ),
    ).toBe(
      `permit (principal in Group::"${id}"<Builders>, action, resource) when { [Repository::"${id}"<internal>].contains(resource) };`,
    );
  });

  it.each([
    [{ id, name: "Ada Lovelace", username: "ada" }, "<Ada Lovelace>"],
    [{ id, username: "ada" }, "<ada>"],
    // The name is hidden, but the identity does exist.
    [{ id }, ""],
  ])("shows %o as %s", (identity, hint) => {
    const source = `permit (principal == Identity::"${id}"`;

    expect(withHints(source, new Map([["Identity", list(identity)]]))).toBe(source + hint);
  });

  it("says that an id is unknown only if the list of its type is there", () => {
    const source = `permit (principal, action, resource == Repository::"${id}"`;

    expect(withHints(source, new Map([["Repository", list()]]))).toBe(
      `${source}<${m.cedarObjectUnknown()}>`,
    );
    expect(withHints(source, new Map([["Group", list()]]))).toBe(source);
  });

  it.each([
    'Policy::"00000000-0000-0000-0000-000000000000"',
    'Anonymous::"anonymous"',
    'Action::"read"',
    // Still to be written.
    'Policy::""',
    'Policy::"0000',
  ])("says nothing about %s", (entity) => {
    const source = `permit (principal, action, resource) when { resource == ${entity}`;

    expect(withHints(source, new Map([["Policy", list()]]))).toBe(source);
  });
});

describe("namedEntityTypes", () => {
  it("gives the types of the entities, but not one that is only tested", () => {
    const source = `permit (principal in Group::"${id}", action == Action::"read", resource is Repository) unless { resource == Policy::"${id}" };`;

    expect(namedEntityTypes(source)).toEqual(new Set(["Group", "Action", "Policy"]));
  });
});
