import { describe, expect, it } from "vitest";

import { expectationAt } from "@/features/policies/utils/cedar-expectation.ts";
import everyConstruct from "@/features/policies/utils/cedar-syntax.cedar?raw";
import { parser } from "@/features/policies/utils/cedar.grammar";

// The positions after each word, space and other character of a source with every construct.
const tokenEnds = Array.from(
  everyConstruct.matchAll(/\w+|\s+|[^\w\s]/g),
  (match) => match.index + match[0].length,
);

// The expectation at the | of a source, with the text that's written there so far.
function expected(marked: string) {
  const position = marked.indexOf("|");
  const source = marked.slice(0, position) + marked.slice(position + 1);
  const expectation = expectationAt(parser.parse(source), source, position);
  if (expectation === undefined) {
    return undefined;
  }
  const { from, to, ...rest } = expectation;
  return { ...rest, written: source.slice(from, to) };
}

// The same in the condition of a statement that allows one action.
function expectedInCondition(condition: string, action = "repository:pull") {
  return expected(
    `permit (principal, action == Action::"${action}", resource) when { ${condition} };`,
  );
}

const next = "\nforbid (principal, action, resource is Policy);";

describe("expectationAt", () => {
  it.each([
    ["|", ""],
    ["per|", "per"],
    ["pe|rm", "perm"],
    ["// Everyone\n|", ""],
    [`permit (principal, action, resource);\n|${next}`, ""],
    ["permit (principal, action, resource); f|", "f"],
    ['@id("a") p|', "p"],
    ["@audited p|", "p"],
    ["@if |", ""],
  ])("expects an effect in %s", (source, written) => {
    expect(expected(source)).toEqual({ kind: "effect", written });
  });

  it.each([
    ["permit (principal, action, resource) |", ""],
    ["permit (principal, action, resource)\nwh|;", "wh"],
    [`permit (principal, action, resource) when { true } u|${next}`, "u"],
  ])("expects a condition in %s", (source, written) => {
    expect(expected(source)).toEqual({ kind: "condition", written });
  });

  it.each([
    ["permit (principal |, action, resource);", ["==", "in", "is"], ""],
    ["permit (principal i|, action, resource);", ["==", "in", "is"], "i"],
    ["permit (principal =|, action, resource);", ["==", "in", "is"], "="],
    ["permit (principal, action |", ["==", "in"], ""],
    [`permit (principal, action, resource i|${next}`, ["==", "in", "is"], "i"],
    ["permit (principal, action, resource is Package |);", ["in"], ""],
  ])("expects an operator in %s", (source, operators, written) => {
    expect(expected(source)).toEqual({ kind: "scopeOperator", operators, written });
  });

  it.each([
    ["permit (principal == |, action, resource);", ["Identity", "Anonymous"], ""],
    ["permit (principal == Gro|, action, resource);", ["Identity", "Anonymous"], "Gro"],
    ["permit (principal in |", ["Identity", "Group", "Anonymous"], ""],
    // The name or the id of an object is more than a word.
    ["permit (principal == web-0|1, action, resource);", ["Identity", "Anonymous"], "web-01"],
    ["permit (principal == jane.d|, action, resource);", ["Identity", "Anonymous"], "jane.d"],
    ["permit (principal == 3f2a-|, action, resource);", ["Identity", "Anonymous"], "3f2a-"],
    ['permit (principal, action == Action::"package:read", resource == |);', ["Package"], ""],
    [
      'permit (principal, action == Action::"package:read", resource in R|);',
      ["Package", "Repository"],
      "R",
    ],
    // What's there already doesn't limit what can replace it.
    [
      'permit (principal, action == Action::"package:read", resource == Pol|icy::"a");',
      ["Package"],
      "Policy",
    ],
  ])("expects an entity in %s", (source, types, written) => {
    expect(expected(source)).toEqual({ kind: "entity", part: "entity", types, written });
  });

  it.each([
    ["resource == |", ["Repository"]],
    ["resource != |", ["Repository"]],
    ["| == resource", undefined],
    ["principal in |", ["Identity", "Group", "Anonymous"]],
    ["principal in [|]", ["Identity", "Group", "Anonymous"]],
    ['principal in [Group::"a", |]', ["Identity", "Group", "Anonymous"]],
    ["[|].contains(resource)", ["Repository"]],
    ["([|]).contains(resource)", ["Repository"]],
    ['[Group::"a", |]', ["Group"]],
    ["resource is Repository in |", ["Repository"]],
  ])("expects an entity in the condition %s", (condition, types) => {
    expect(expectedInCondition(condition)).toEqual(
      types && { kind: "entity", part: "entity", types, written: "" },
    );
  });

  it("expects an entity of the type of an attribute", () => {
    expect(expectedInCondition("resource.owner == |", "session:delete")).toEqual({
      kind: "entity",
      part: "entity",
      types: ["Identity"],
      written: "",
    });
    expect(expectedInCondition("resource.name == |", "package:read")).toBeUndefined();
  });

  it.each([
    ["permit (principal, action, resource == Repository::|);", "quotedId", ""],
    ['permit (principal, action, resource == Repository::"|");', "id", ""],
    ['permit (principal, action, resource == Repository::"in|ter");', "id", "inter"],
    // One that isn't closed holds the rest of the line, which isn't meant.
    ['permit (principal, action, resource == Repository::"in|);', "id", "in"],
    ['permit (principal, action, resource) when { resource in [Repository::"|"] };', "id", ""],
  ])("expects the id of an entity in %s", (source, part, written) => {
    expect(expected(source)).toEqual({ kind: "entity", part, types: ["Repository"], written });
  });

  describe("of an action", () => {
    const scope = (action: string) => `permit (principal is Anonymous, ${action}, resource);`;

    it.each([
      ["action == |", "entity", ""],
      ["action == pull|", "entity", "pull"],
      ["action == Action::|", "quotedId", ""],
      ['action == Action::"repo|"', "id", "repo"],
      ["action in [|", "entity", ""],
      ['action in [Action::"read", |]', "entity", ""],
      ['action in [Action::"read", Action::"|"]', "id", ""],
    ])("expects what the rest of the scope allows in %s", (action, part, written) => {
      expect(expected(scope(action))).toEqual({
        kind: "action",
        part,
        actions: ["repository:pull"],
        groups: [],
        written,
      });
    });

    it.each(["action in |", "action in [|]", 'action in Action::"|"'])(
      "expects groups in %s",
      (action) => {
        expect(expected(`permit (principal, ${action}, resource is Session);`)).toMatchObject({
          kind: "action",
          actions: expect.arrayContaining(["session:read", "session:read:clientIp"]),
          groups: ["read", "session:readFields"],
        });
      },
    );

    it.each([
      ["action == |", []],
      ['[Action::"|"].contains(action)', []],
      ["action in |", ["group:create"]],
      ['action in [Action::"|"]', ["group:create"]],
    ])("expects what the scope allows in the condition %s", (condition, groups) => {
      expect(expectedInCondition(condition, "group:create:name")).toMatchObject({
        kind: "action",
        actions: ["group:create:name"],
        groups,
      });
    });
  });

  it.each([
    [
      'permit (principal, action in [Action::"group:read", Action::"policy:read"], resource is P|);',
      ["Group", "Policy"],
    ],
    ["permit (principal is |", ["Identity", "Anonymous"]],
    [
      'permit (principal, action == Action::"repository:pull", resource) when { resource is | };',
      ["Repository"],
    ],
  ])("expects a type in %s", (source, types) => {
    expect(expected(source)).toMatchObject({ kind: "entityType", types });
  });

  it.each([
    ["resource.|", "package:read", ["architecture", "name", "version"], ""],
    ["resource.na| && true", "package:read", ["architecture", "name", "version"], "na"],
    ["resource has |", "package:read", ["architecture", "name", "version"], ""],
    ["(resource).|", "session:read", ["owner"], ""],
    ["context.|", "repository:pull", ["distribution"], ""],
  ])("expects a member in %s", (condition, action, members, written) => {
    const expectation = expectedInCondition(condition, action);

    expect(expectation).toMatchObject({ kind: "member", written });
    expect(expectation?.kind === "member" && [...expectation.members.keys()].toSorted()).toEqual(
      members,
    );
  });

  it.each(['["a"].|', '[Group::"a", Group::"b"].con|'])("expects a method in %s", (condition) => {
    expect(expectedInCondition(condition)).toMatchObject({ kind: "setMethod" });
  });

  it.each([
    'context.distribution == "|"',
    'context.distribution != "|"',
    '"|" == context.distribution',
    'context["distribution"] == "|"',
    'context.distribution == "|',
    '["a", "|"].contains(context.distribution)',
  ])("expects a distribution in %s", (condition) => {
    expect(expectedInCondition(`resource == Repository::"a" && ${condition}`)).toEqual({
      kind: "distribution",
      repositories: ["a"],
      written: "",
    });
  });

  it.each([
    "// per|",
    "// permit |\npermit",
    "/* | */",
    "/* |",
    "permit (principal, /* | */ action, resource);",
  ])("knows a comment in %s", (source) => {
    expect(expected(source)).toMatchObject({ kind: "comment" });
  });

  it.each([
    '@id("|") permit (principal, action, resource);',
    'permit (principal, action, resource) when { resource.name == "|" };',
    'permit (principal, action, resource) when { context.distribution like "|" };',
    'permit (principal, action, resource) when { ["|"] };',
    'permit (principal, action, resource) when { context["|"] };',
  ])("knows another string in %s", (source) => {
    expect(expected(source)).toMatchObject({ kind: "string" });
  });

  it.each([
    "permit |",
    "permit (|",
    "permit (principal, |",
    "@|",
    "foo per|",
    '@id("a"|) permit',
    "permit (principal is App::|",
    "permit (principal, action, resource) when { | };",
    "permit (principal, action, resource) when { context has | };",
    "permit (principal, action, resource) when { action.| };",
    "permit (principal, action, resource) when { resource.name.| };",
    "permit (principal, action, resource) when { context.a == 1| };",
    "permit (principal, action, resource) when { 1 < | };",
    'permit (principal, action, resource) when { ["a", |] };',
    'permit (principal, action, resource) when { ["a"].contains(|) };',
    'permit (principal, action, resource) when { {"a": 1}| };',
  ])("expects nothing it can name in %s", (source) => {
    expect(expected(source)).toBeUndefined();
  });

  // A statement can end anywhere while it's typed, with or without another one after it.
  it.each([
    ["alone", ""],
    ["before another statement", next],
  ])("takes a source cut off after any token, %s", (_name, rest) => {
    for (const end of tokenEnds) {
      const source = everyConstruct.slice(0, end) + rest;
      const { from, to } = expectationAt(parser.parse(source), source, end) ?? {
        from: end,
        to: end,
      };

      expect(from).toBeLessThanOrEqual(end);
      expect(to).toBeGreaterThanOrEqual(end);
    }
  });
});
