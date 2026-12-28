import { describe, expect, it } from "vitest";

import { expectationAt } from "@/features/policies/utils/cedar-expectation.ts";
import { cedarSuggestions, opensByItself } from "@/features/policies/utils/cedar-suggestions.ts";
import everyConstruct from "@/features/policies/utils/cedar-syntax.cedar?raw";
import { parser } from "@/features/policies/utils/cedar.grammar";

import type { CedarObject } from "@/features/policies/utils/cedar-objects.ts";
import type { CedarSuggestionData } from "@/features/policies/utils/cedar-suggestions.ts";

const ada = { id: "3f2a0000-0000-4000-8000-000000000001", name: "Ada Lovelace", username: "ada" };
const web = { id: "00000000-0000-4000-8000-000000000002", username: "web-01" };
const builders = { id: "00000000-0000-4000-8000-000000000101", name: "builders" };
const internal = { id: "4c000000-0000-4000-8000-000000000401", name: "internal" };
const beta = { id: "00000000-0000-4000-8000-000000000402", name: "Beta" };
// The signed-in identity may not read its name.
const hidden = { id: "00000000-0000-4000-8000-000000000400" };

const byId = (...objects: Array<CedarObject>) => new Map(objects.map((one) => [one.id, one]));
const data = {
  objects: new Map([
    ["Identity", byId(web, ada)],
    ["Group", byId(builders)],
    ["Repository", byId(hidden, internal, beta)],
  ]),
  distributions: ["stable", "testing"],
};

// The suggestions at the | of a source.
function suggestionsAt(marked: string, known: CedarSuggestionData = {}) {
  const position = marked.indexOf("|");
  const source = marked.slice(0, position) + marked.slice(position + 1);
  const expectation = expectationAt(parser.parse(source), source, position);
  const found = expectation && cedarSuggestions(expectation, source, position, known);
  return { source, position, expectation, found };
}

function labels(marked: string, known?: CedarSuggestionData) {
  return suggestionsAt(marked, known).found?.suggestions.map(({ label }) => label);
}

// The source once a suggestion is picked, with a | at the caret.
function pick(marked: string, label: string, known?: CedarSuggestionData) {
  const { source, position, found } = suggestionsAt(marked, known);
  const picked = found?.suggestions.find((suggestion) => suggestion.label === label);
  if (found === undefined || picked === undefined) {
    return undefined;
  }
  const { text, caret, replacesAfter } = picked;
  const before = source.slice(0, found.from) + text.slice(0, caret);
  return `${before}|${text.slice(caret)}${source.slice(position + replacesAfter)}`;
}

// The same in the scope and in the condition of a statement for packages.
const inScope = (scope: string) => `permit (principal, ${scope}, resource);`;
const inCondition = (condition: string) =>
  `permit (principal, action == Action::"package:read", resource) when { ${condition} };`;

const actionId = "repository:pull";

describe("cedarSuggestions", () => {
  it.each([
    ["per|", ["permit", "forbid"]],
    ["permit (principal, action, resource) w|;", ["when", "unless"]],
    ["permit (principal |, action, resource);", ["==", "in", "is"]],
    ["permit (principal, action |, resource);", ["==", "in"]],
    ["permit (principal in |, action, resource);", ["Identity", "Group", "Anonymous", "anonymous"]],
    ["permit (principal is |, action, resource);", ["Identity", "Anonymous"]],
    [inCondition("resource.|"), ["name", "version", "architecture"]],
    [inCondition("resource /* a */ .|"), ["name", "version", "architecture"]],
    [inCondition("resource /* a */ has |"), ["name", "version", "architecture"]],
    [inCondition("principal == /* a */ |"), ["Identity"]],
    [inCondition("resource has |"), ["name", "version", "architecture"]],
    [inCondition('["a"].|'), ["contains", "containsAll", "containsAny", "isEmpty"]],
  ])("suggests in %s", (source, expected) => {
    expect(labels(source)?.toSorted()).toEqual(expected.toSorted());
  });

  // Without their lists, objects and distributions too.
  it.each([
    "// per|",
    "@id(|",
    inCondition('resource.name == "|"'),
    inCondition("context has |"),
    'permit (principal, action, resource == Repository::"|");',
    'permit (principal, action, resource == Repository::"a") when { context.distribution == "|" };',
  ])("suggests nothing in %s", (source) => {
    expect(labels(source)).toBeUndefined();
  });

  describe("of actions", () => {
    it("puts groups first, then whole actions, then those on a field", () => {
      const ofSessions = labels("permit (principal, action in |, resource is Session);");

      expect(ofSessions).toEqual([
        "read",
        "session:readFields",
        "session:delete",
        "session:read",
        ...(ofSessions?.filter((label) => label.startsWith("session:read:")) ?? []),
        "Action",
      ]);
      expect(ofSessions).toContain("session:read:clientIp");
    });

    it("leaves the groups out after ==", () => {
      const { found } = suggestionsAt(inScope("action == |"));

      expect(found?.suggestions.map(({ kind }) => kind)).toContain("action");
      expect(found?.suggestions.map(({ kind }) => kind)).not.toContain("actionGroup");
    });

    it("suggests only those that the scope allows", () => {
      expect(labels("permit (principal is Anonymous, action == |, resource);")).toEqual([
        actionId,
        "Action",
      ]);
    });
  });

  it.each([
    ["|", "permit", "permit (\n  principal|,\n  action,\n  resource\n);"],
    ["fo|", "forbid", "forbid (\n  principal|,\n  action,\n  resource\n);"],
    // What's there already isn't written again.
    ["pe|rm (principal, action, resource);", "forbid", "forbid| (principal, action, resource);"],
    [
      "permit (principal, action, resource) wh|;",
      "when",
      "permit (principal, action, resource) when { | };",
    ],
    [
      "permit (principal, action, resource) wh| { true };",
      "unless",
      "permit (principal, action, resource) unless| { true };",
    ],
    [inScope("action |"), "in", inScope("action in |")],
    [inScope("action i|"), "in", inScope("action in |")],
    [inScope("action =| "), "==", inScope("action == |")],
    [
      "permit (principal in Gr|, action, resource);",
      "Group",
      'permit (principal in Group::"|", action, resource);',
    ],
    [
      'permit (principal in Ident|ity::"a", action, resource);',
      "Group",
      'permit (principal in Group|::"a", action, resource);',
    ],
    [
      "permit (principal is |, action, resource);",
      "Identity",
      "permit (principal is Identity|, action, resource);",
    ],
    [inScope("action == pull|"), actionId, inScope('action == Action::"repository:pull"|')],
    // Its colons are no part of a word.
    [
      inScope("action == repository:pu|"),
      actionId,
      inScope('action == Action::"repository:pull"|'),
    ],
    [
      inScope("action in [repository:|]"),
      actionId,
      inScope('action in [Action::"repository:pull"|]'),
    ],
    [
      inScope("action == repository:pu|sh"),
      actionId,
      inScope('action == Action::"repository:pull"|'),
    ],
    [
      "permit (principal, action, resource) when { action == repository:pu| };",
      actionId,
      'permit (principal, action, resource) when { action == Action::"repository:pull"| };',
    ],
    [inScope("action == Act|"), "Action", inScope('action == Action::"|"')],
    [inScope("action == Action::|"), actionId, inScope('action == Action::"repository:pull"|')],
    [
      inScope('action == Action::"pu|ll"'),
      actionId,
      inScope('action == Action::"repository:pull"|'),
    ],
    [
      inScope('action == Act|ion::"read"'),
      actionId,
      inScope('action == Action::"repository:pull"|'),
    ],
    // One that isn't closed gets its quote.
    [
      'permit (principal, action == Action::"pu|',
      actionId,
      'permit (principal, action == Action::"repository:pull"|',
    ],
    [inCondition("resource.na|"), "name", inCondition("resource.name|")],
    [inCondition('["a"].|'), "contains", inCondition('["a"].contains(|)')],
    [inCondition('["a"].|'), "isEmpty", inCondition('["a"].isEmpty()|')],
    [
      inCondition('["a"].con|(resource.name)'),
      "contains",
      inCondition('["a"].contains|(resource.name)'),
    ],
  ])("writes in %s with %s", (source, label, expected) => {
    expect(pick(source, label)).toBe(expected);
  });

  it.each([
    ["|", false],
    ["per|", true],
    ["permit (principal, action, resource) |;", false],
    // Enter goes on to the next line.
    ["permit (principal |, action, resource);", false],
    ["permit (principal i|, action, resource);", true],
    ["permit (principal =|, action, resource);", true],
    ["permit (principal is Identity |, action, resource);", false],
    [inScope("action in [|]"), false],
    [inScope("action in [ |]"), false],
    [inScope('action in [Action::"read",|]'), false],
    [inScope('action in [Action::"read", |]'), false],
    [inScope("action in [\n  |\n]"), false],
    [inScope("action in [ // Publishing\n  |\n]"), false],
    [inScope("action in [p|]"), true],
    [inCondition("principal in [|]"), false],
    [inCondition("principal in [G|]"), true],
    ["permit (principal ==|, action, resource);", false],
    ["permit (principal == |, action, resource);", true],
    ["permit (principal in |, action, resource);", true],
    ["permit (principal is |, action, resource);", true],
    ["permit (principal in Group::|, action, resource);", true],
    ['permit (principal in Group::"|", action, resource);', true],
    [inCondition("resource != |"), true],
    [inCondition("resource.|"), true],
    [inCondition("resource has |"), true],
  ])("opens by itself in %s: %s", (source, expected) => {
    const { source: unmarked, position, expectation } = suggestionsAt(source);

    expect(expectation && opensByItself(expectation, unmarked, position)).toBe(expected);
  });

  it("stays right while an action is typed without its quotes", () => {
    const { found } = suggestionsAt(inScope("action == rep|"));

    expect(found?.validFor?.test("repository:pu")).toBe(true);
    expect(found?.validFor?.test("repository ")).toBe(false);
  });

  it.each([inScope("action in [p|]"), "permit (principal i|, action, resource);"])(
    "doesn't stay right once the typing is deleted in %s",
    (source) => {
      expect(suggestionsAt(source).found?.validFor?.test("")).toBe(false);
    },
  );

  describe("of objects", () => {
    const inResource = (test: string) => `permit (principal, action, resource ${test});`;
    const inPrincipal = (test: string) => `permit (principal ${test}, action, resource);`;

    it("lists those of the type by name between the quotes, with a hidden name last", () => {
      const { found } = suggestionsAt(inResource('== Repository::"|"'), data);

      expect(found?.suggestions.map(({ label, detail }) => [label, detail])).toEqual([
        ["Beta", "Repository"],
        ["internal", "Repository"],
        [hidden.id, "Repository"],
      ]);
    });

    it("puts the types that fit before their objects, with a username beside a name", () => {
      const { found } = suggestionsAt(inPrincipal("in |"), data);

      expect(found?.suggestions.map(({ kind, label, detail }) => [kind, label, detail])).toEqual([
        ["entityType", "Identity", undefined],
        ["entityType", "Group", undefined],
        ["entityType", "Anonymous", undefined],
        ["object", "Ada Lovelace", "ada"],
        ["object", "web-01", "Identity"],
        ["object", "builders", "Group"],
        ["object", "anonymous", "Anonymous"],
      ]);
    });

    it("leaves out those of the types that the statement doesn't allow", () => {
      expect(labels(inPrincipal("== |"), data)).not.toContain("builders");
      expect(
        labels('permit (principal, action == Action::"group:read", resource in |);', data),
      ).toEqual(["Group", "builders"]);
    });

    it.each([
      ["ada", undefined],
      ["Ada L", undefined],
      ["3f", ada.id],
      ["3F2A0000-0", ada.id],
      ["love", undefined],
      // Inside an id, it's no match.
      ["8000", undefined],
    ])("matches %s in the quotes with the name, the username or the id", (typed, matched) => {
      const { found } = suggestionsAt(inPrincipal(`== Identity::"${typed}|"`), data);

      const suggestion = found?.suggestions.find(({ label }) => label === ada.name);
      expect(suggestion?.matchedText).toBe(matched);
    });

    it("matches a username that the name doesn't have", () => {
      const bot = { id: builders.id, name: "Build Bot", username: "ci-01" };
      const { found } = suggestionsAt(inPrincipal('== Identity::"ci|"'), {
        objects: new Map([["Identity", byId(bot)]]),
      });

      expect(found?.suggestions[0]).toMatchObject({ label: bot.name, matchedText: bot.username });
    });

    it.each([
      [
        inResource('== Repository::"|"'),
        "internal",
        inResource(`== Repository::"${internal.id}"|`),
      ],
      [
        inResource('== Repository::"in|ter"'),
        "internal",
        inResource(`== Repository::"${internal.id}"|`),
      ],
      // One that isn't closed gets its quote.
      [
        'permit (principal, action, resource == Repository::"inter|\n);',
        "internal",
        `permit (principal, action, resource == Repository::"${internal.id}"|\n);`,
      ],
      [inResource("== Repository::|"), "internal", inResource(`== Repository::"${internal.id}"|`)],
      [inResource("== inter|"), "internal", inResource(`== Repository::"${internal.id}"|`)],
      [inResource("== 4c|"), "internal", inResource(`== Repository::"${internal.id}"|`)],
      [inResource("== 4c000000-00|"), "internal", inResource(`== Repository::"${internal.id}"|`)],
      [
        inResource('== Repo|sitory::"a"'),
        "internal",
        inResource(`== Repository::"${internal.id}"|`),
      ],
      [inPrincipal("== web-0|"), "web-01", inPrincipal(`== Identity::"${web.id}"|`)],
      [inPrincipal("== |"), "anonymous", inPrincipal('== Anonymous::"anonymous"|')],
      [
        'permit (principal, action, resource) when { principal in [Group::"a", buil|] };',
        "builders",
        `permit (principal, action, resource) when { principal in [Group::"a", Group::"${builders.id}"|] };`,
      ],
    ])("writes in %s with %s", (source, label, expected) => {
      expect(pick(source, label, data)).toBe(expected);
    });
  });

  it.each([
    ['context.distribution == "|"', 'context.distribution == "stable"|'],
    ['context.distribution == "st|"', 'context.distribution == "stable"|'],
    ['["|"].contains(context.distribution)', '["stable"|].contains(context.distribution)'],
  ])("writes a distribution in %s", (condition, expected) => {
    const statement = (inside: string) =>
      `permit (principal, action, resource in Repository::"a") when { ${inside} };`;

    expect(labels(statement(condition), data)).toEqual(data.distributions);
    expect(pick(statement(condition), "stable", data)).toBe(statement(expected));
  });

  it("takes a source cut off anywhere", () => {
    for (let end = 0; end <= everyConstruct.length; end++) {
      const source = everyConstruct.slice(0, end);
      const { from = 0, suggestions = [] } = suggestionsAt(`${source}|`, data).found ?? {};

      expect(from).toBeLessThanOrEqual(end);
      expect(suggestions.every(({ replacesAfter }) => replacesAfter === 0)).toBe(true);
    }
  });
});
