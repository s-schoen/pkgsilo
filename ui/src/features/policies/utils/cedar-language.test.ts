import { highlightTree, tagHighlighter, tags } from "@lezer/highlight";
import { describe, expect, it } from "vitest";

import { cedarLanguage } from "@/features/policies/utils/cedar-language.ts";
import everyConstruct from "@/features/policies/utils/cedar-syntax.cedar?raw";
import { fixedPolicies } from "@/mocks/policies-data.ts";

const highlighter = tagHighlighter([
  { tag: tags.keyword, class: "keyword" },
  { tag: tags.string, class: "string" },
  { tag: tags.typeName, class: "type" },
  { tag: tags.comment, class: "comment" },
  { tag: tags.variableName, class: "variable" },
]);

// The highlighted tokens of a source from a position on, such as "keyword permit".
function highlight(source: string, from = 0) {
  const tokens: Array<string> = [];
  highlightTree(
    cedarLanguage.parser.parse(source),
    highlighter,
    (start, end, kind) => {
      tokens.push(`${kind} ${source.slice(start, end)}`);
    },
    from,
  );
  return tokens;
}

// Highlights an expression alone, without the statement around it.
function highlightExpression(expression: string) {
  const start = "permit (principal, action, resource) when { ";
  return highlight(`${start}${expression} };`, start.length);
}

// The text at each mistake that the parser found.
function mistakes(source: string) {
  const found: Array<string> = [];
  cedarLanguage.parser.parse(source).iterate({
    enter: (node) => {
      if (node.type.isError) {
        found.push(`${node.from}: ${source.slice(node.from, node.to + 20)}`);
      }
    },
  });
  return found;
}

// The policies that the migrations seed, each a string in the SQL.
const migrations = import.meta.glob<string>("../../../../../migrations/*.sql", {
  query: "?raw",
  import: "default",
  eager: true,
});
const seededPolicies = Object.values(migrations).flatMap((sql) =>
  Array.from(sql.matchAll(/(?<=')(?:permit|forbid) [^']*;(?=')/g), (match) => match[0]),
);

const templates = [
  `// Anyone may pull internal: stable
permit (
  principal == Anonymous::"anonymous",
  action == Action::"repository:pull",
  resource == Repository::"0198c5a2-0000-7000-8000-000000000001"
) when { context.distribution == "stable" };`,
  `// build-bot may publish to internal: stable
permit (
  principal == Identity::"0198c5a2-0000-7000-8000-000000000002",
  action in [
    Action::"repository:read",
    Action::"repository:read:name",
    Action::"repository:readDistributions"
  ],
  resource == Repository::"0198c5a2-0000-7000-8000-000000000001"
);

permit (
  principal == Identity::"0198c5a2-0000-7000-8000-000000000002",
  action == Action::"package:create",
  resource in Repository::"0198c5a2-0000-7000-8000-000000000001"
);

permit (
  principal == Identity::"0198c5a2-0000-7000-8000-000000000002",
  action == Action::"package:publish",
  resource in Repository::"0198c5a2-0000-7000-8000-000000000001"
) when { ["stable", "testing"].contains(context.distribution) };`,
  `// members of servers may pull internal: all distributions
permit (
  principal in Group::"0198c5a2-0000-7000-8000-000000000003",
  action == Action::"repository:pull",
  resource == Repository::"0198c5a2-0000-7000-8000-000000000001"
);`,
];

describe("cedarLanguage", () => {
  it("finds the seeded policies in the migrations", () => {
    expect(seededPolicies).toHaveLength(4);
  });

  it.each([
    ...fixedPolicies.map(({ name, source }) => [`the policy ${name}`, source]),
    ...seededPolicies.map((source, index) => [`the seeded policy ${index + 1}`, source]),
    ...templates.map((source, index) => [`the template ${index + 1}`, source]),
    ["every construct", everyConstruct],
    ["an empty source", ""],
  ])("parses %s", (_name, source = "") => {
    expect(mistakes(source)).toEqual([]);
  });

  it("highlights a statement", () => {
    expect(
      highlight(`// Everyone
permit (principal, action == Action::"read", resource is App::Repository) unless { true };`),
    ).toEqual([
      "comment // Everyone",
      "keyword permit",
      "variable principal",
      "variable action",
      "type Action",
      'string "read"',
      "variable resource",
      "keyword is",
      "type App",
      "type Repository",
      "keyword unless",
      "keyword true",
    ]);
  });

  it.each([
    [
      "if context has a then false else true",
      [
        "keyword if",
        "variable context",
        "keyword has",
        "keyword then",
        "keyword false",
        "keyword else",
        "keyword true",
      ],
    ],
    [
      'principal in Group::"a" && context.path like "b*"',
      [
        "variable principal",
        "keyword in",
        "type Group",
        'string "a"',
        "variable context",
        "keyword like",
        'string "b*"',
      ],
    ],
    // Functions, numbers and attributes have no color.
    ['ip("::1").isLoopback() || 1 + 2 < 3', ['string "::1"']],
    ['{ "a": [1], b: 2 }.b == 2', ['string "a"']],
    // A comment in a string is none, and an escaped quote doesn't end it.
    ['"a // b" == "c"', ['string "a // b"', 'string "c"']],
    [String.raw`"a \" b" == "c\\"`, [String.raw`string "a \" b"`, String.raw`string "c\\"`]],
    ['1 /* "a" * / */ == 2', ['comment /* "a" * / */']],
  ])("highlights %s", (expression, expected) => {
    expect(highlightExpression(expression)).toEqual(expected);
  });

  it("takes a keyword as an annotation's name", () => {
    expect(highlight('@if("a") @when permit (principal, action, resource);')).toEqual([
      'string "a"',
      "keyword permit",
      "variable principal",
      "variable action",
      "variable resource",
    ]);
  });

  it.each([
    ["nothing after the operator", "permit (principal, action, resource) when { context.a == "],
    ["an open string", 'permit (principal == Group::"admins, action, resource);'],
    ["a missing comma", "permit (principal action, resource);"],
    ["a missing semicolon", "permit (principal, action, resource)"],
    ["an open scope", "permit (principal, action"],
    ["an open list", 'permit (principal, action in [Action::"read", '],
    ["an open condition", "permit (principal, action, resource) when { resource."],
    ["an open call", 'permit (principal, action, resource) when { ip("1"'],
    [
      "a character that's none of Cedar's",
      "permit (principal, action, resource) when { # = 'a' };",
    ],
    ["an unknown effect", "allow (principal, action, resource);"],
    ["a bracket too much", "permit (principal, action, resource)) when { true }};"],
  ])("highlights the statements after one with %s", (_mistake, broken) => {
    const next = `
forbid (principal in Group::"a", action, resource is Repository)
when { resource.owner == principal && true }; // End

permit (principal, action, resource == Repository::"b");`;

    expect(mistakes(broken + next)).not.toEqual([]);
    expect(highlight(broken + next, broken.length)).toEqual(highlight(next));
  });
});
