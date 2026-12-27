import { describe, expect, it } from "vitest";

import { cedarSuggestions } from "@/features/policies/utils/cedar-suggestions.ts";
import everyConstruct from "@/features/policies/utils/cedar-syntax.cedar?raw";
import { parser } from "@/features/policies/utils/cedar.grammar";

// The suggestions at the | of a source.
function suggestionsAt(marked: string) {
  const position = marked.indexOf("|");
  const source = marked.slice(0, position) + marked.slice(position + 1);
  return { source, position, found: cedarSuggestions(parser.parse(source), source, position) };
}

function labels(marked: string) {
  return suggestionsAt(marked).found?.suggestions.map(({ label }) => label);
}

// The source once a suggestion is picked, with a | at the caret.
function pick(marked: string, label: string) {
  const { source, position, found } = suggestionsAt(marked);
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
    ["permit (principal in |, action, resource);", ["Identity", "Group", "Anonymous"]],
    ["permit (principal is |, action, resource);", ["Identity", "Anonymous"]],
    [inCondition("resource.|"), ["name", "version", "architecture"]],
    [inCondition("resource has |"), ["name", "version", "architecture"]],
    [inCondition('["a"].|'), ["contains", "containsAll", "containsAny", "isEmpty"]],
  ])("suggests in %s", (source, expected) => {
    expect(labels(source)?.toSorted()).toEqual(expected.toSorted());
  });

  // The objects and the distributions, too.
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
    ["permit (principal |, action, resource);", true],
    ["permit (principal ==|, action, resource);", false],
    ["permit (principal == |, action, resource);", true],
    [inCondition("resource.|"), true],
  ])("opens by itself in %s: %s", (source, expected) => {
    expect(suggestionsAt(source).found?.opensByItself).toBe(expected);
  });

  it("stays right while an action is typed without its quotes", () => {
    const { found } = suggestionsAt(inScope("action == rep|"));

    expect(found?.validFor.test("repository:pu")).toBe(true);
    expect(found?.validFor.test("repository ")).toBe(false);
  });

  it("takes a source cut off anywhere", () => {
    for (let end = 0; end <= everyConstruct.length; end++) {
      const source = everyConstruct.slice(0, end);
      const { from = 0, suggestions = [] } =
        cedarSuggestions(parser.parse(source), source, end) ?? {};

      expect(from).toBeLessThanOrEqual(end);
      expect(suggestions.every(({ replacesAfter }) => replacesAfter === 0)).toBe(true);
    }
  });
});
