import { EditorState } from "@uiw/react-codemirror";
import { describe, expect, it } from "vitest";

import { cedarHover } from "@/features/policies/components/cedar-hover.ts";
import { cedarObjectsData } from "@/features/policies/components/cedar-objects-data.ts";
import { cedarLanguage } from "@/features/policies/utils/cedar-language.ts";
import { m } from "@/paraglide/messages.js";

import type { CedarObject } from "@/features/policies/utils/cedar-objects.ts";

const id = "00000000-0000-4000-8000-000000000001";
const otherId = "00000000-0000-4000-8000-000000000002";
const objects = new Map<string, ReadonlyMap<string, CedarObject>>([
  ["Identity", new Map([[id, { id, name: "Ada Lovelace", username: "ada" }]])],
  ["Repository", new Map([[id, { id }]])],
  ["Policy", new Map()],
]);

// What's told at the | of a source, and about which part of it.
function hovered(marked: string, side: -1 | 1 = 1, isReadOnly = false) {
  const position = marked.indexOf("|");
  const source = marked.slice(0, position) + marked.slice(position + 1);
  const state = EditorState.create({
    doc: source,
    extensions: [cedarLanguage, cedarObjectsData.extension, EditorState.readOnly.of(isReadOnly)],
  }).update({ effects: cedarObjectsData.of(objects) }).state;
  const info = cedarHover(state, position, side);
  return info && { about: source.slice(info.from, info.to), text: info.content.textContent };
}

describe("cedarHover", () => {
  it.each([`|Identity::"${id}"`, `Identity:|:"${id}"`, `Identity::"${id}|"`])(
    "tells about the whole entity at %s",
    (entity) => {
      expect(hovered(`permit (principal == ${entity}, action, resource);`)).toEqual({
        about: `Identity::"${id}"`,
        text: `${m.cedarObjectType()}Identity${m.cedarObjectName()}Ada Lovelace${m.username()}ada${m.cedarObjectId()}${id}`,
      });
    },
  );

  it("counts the name after an entity to it, but nothing else", () => {
    const at = (entity: string) =>
      hovered(`permit (principal, action, resource == ${entity}|);`)?.about;

    expect(at(`Repository::"${otherId}"`)).toBe(`Repository::"${otherId}"`);
    // No name shows, as the identity may not read it.
    expect(at(`Repository::"${id}"`)).toBeUndefined();
  });

  it("tells about an action in a set and in a condition", () => {
    expect(
      hovered(
        'permit (principal, action in [Action::"read", Action::"repository:|pull"], resource);',
      )?.about,
    ).toBe('Action::"repository:pull"');
    expect(
      hovered('permit (principal, action, resource) when { action == Action::"re|ad" };')?.text,
    ).toContain(m.cedarActionReadAll());
  });

  it("says that an unknown object may be missing or hidden, unless the warning on its ID does", () => {
    const source = `permit (principal == Identity::"|${otherId}", action, resource);`;

    expect(hovered(source, 1, true)?.text).toContain(m.cedarObjectUnknownInfo());
    expect(hovered(source)).toBeUndefined();
    expect(
      hovered(`permit (principal == Ident|ity::"${otherId}", action, resource);`)?.text,
    ).toContain(m.cedarObjectUnknownInfo());
  });

  it.each([
    ["an unknown action", 'permit (principal, action == Action::"no|pe", resource);'],
    ["a type whose list hasn't loaded", `permit (principal in Group::"|${id}", action, resource);`],
    [
      "the policies as a whole",
      'permit (principal, action, resource == Policy::"|00000000-0000-0000-0000-000000000000");',
    ],
    ["an entity that isn't finished", 'permit (principal == Identity::"|'],
    ["a comment", `// Identity::"|${id}"`],
    ["a keyword", "per|mit (principal, action, resource);"],
  ])("tells nothing about %s", (_, source) => {
    expect(hovered(source)).toBeUndefined();
  });
});
