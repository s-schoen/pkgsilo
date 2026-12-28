import { describe, expect, it } from "vitest";

import {
  cedarStatements,
  distinct,
  possibleRepositories,
  possibleRequests,
  sharedAttributes,
  sharedContext,
  undecidedRequests,
} from "@/features/policies/utils/cedar-statement.ts";
import everyConstruct from "@/features/policies/utils/cedar-syntax.cedar?raw";
import { descendants } from "@/features/policies/utils/cedar-tree.ts";
import { parser } from "@/features/policies/utils/cedar.grammar";

// The positions after each word, space and other character of a source with every construct.
const tokenEnds = Array.from(
  everyConstruct.matchAll(/\w+|\s+|[^\w\s]/g),
  (match) => match.index + match[0].length,
);

const allTypes = [
  "APIKey",
  "Group",
  "Identity",
  "Package",
  "Password",
  "Policy",
  "Repository",
  "Session",
  "SigningKey",
];

function onlyStatement(source: string) {
  const statement = cedarStatements(parser.parse(source)).at(0);
  if (statement === undefined) {
    throw new Error(`no statement in ${source}`);
  }
  return statement;
}

function requestsOf(source: string) {
  return possibleRequests(onlyStatement(source), source);
}

// The scope with some of its parts written out.
function scope({ principal = "principal", action = "action", resource = "resource" }) {
  return `permit (${principal}, ${action}, ${resource});`;
}

function principalTypes(principal: string) {
  return distinct(requestsOf(scope({ principal })), "principalType").toSorted();
}

function resourceTypes(resource: string) {
  return distinct(requestsOf(scope({ resource })), "resourceType").toSorted();
}

function actions(action: string) {
  return distinct(requestsOf(scope({ action })), "action").toSorted();
}

const allActions = actions("action");

describe("possibleRequests", () => {
  it("combines the types and actions that the schema allows together", () => {
    expect(requestsOf(scope({ action: 'action == Action::"repository:pull"' }))).toEqual([
      { principalType: "Identity", action: "repository:pull", resourceType: "Repository" },
      { principalType: "Anonymous", action: "repository:pull", resourceType: "Repository" },
    ]);
  });

  it("narrows the actions by the types", () => {
    const source = scope({ principal: "principal is Anonymous" });

    expect(distinct(requestsOf(source), "action")).toEqual(["repository:pull"]);
  });

  it.each([
    ["principal", ["Anonymous", "Identity"]],
    ['principal == Identity::"a"', ["Identity"]],
    ['principal in Group::"a"', ["Identity"]],
    ["principal is Anonymous", ["Anonymous"]],
    ['principal is Identity in Group::"a"', ["Identity"]],
    // No request has a principal of these.
    ['principal is Anonymous in Group::"a"', []],
    ['principal == Repository::"a"', []],
    ['principal == Action::"read"', []],
  ])("allows the types of %s", (principal, expected) => {
    expect(principalTypes(principal)).toEqual(expected);
  });

  it.each([
    ["resource", allTypes],
    ['resource == Repository::"a"', ["Repository"]],
    ['resource in Repository::"a"', ["Package", "Repository"]],
    ['resource in Group::"a"', ["Group", "Identity"]],
    ["resource is Package", ["Package"]],
    ['resource is Package in Repository::"a"', ["Package"]],
    ['resource is Policy in Repository::"a"', []],
  ])("allows the types of %s", (resource, expected) => {
    expect(resourceTypes(resource)).toEqual(expected);
  });

  it.each([
    ['action == Action::"package:read"', ["package:read"]],
    ['action in Action::"package:read"', ["package:read"]],
    ['action in Action::"group:create"', ["group:create:name"]],
    [
      'action in [Action::"group:create", Action::"group:update", Action::"package:read",]',
      ["group:create:name", "group:update:name", "package:read"],
    ],
    [
      'action in /* a */ [ // b\n Action::"package:read" /* c */, Action::"group:create" // d\n ]',
      ["group:create:name", "package:read"],
    ],
    ['action == /* a */ Action::"package:read"', ["package:read"]],
    // The server finds no action for these.
    ['action == Action::"read"', []],
    ['action == Group::"a"', []],
  ])("allows the actions of %s", (action, expected) => {
    expect(actions(action)).toEqual(expected);
  });

  it("allows the actions of all types in a group", () => {
    expect(actions('action in Action::"read"')).toEqual(
      expect.arrayContaining(["group:read:name", "package:download", "repository:read"]),
    );
  });

  it.each([
    "principal =",
    "principal ==",
    "principal i",
    "principal == Group",
    "principal == Group::",
    'principal == Nope::"a"',
    'principal == App::Group::"a"',
    "principal is",
    "principal is Ident",
  ])("rules out no principal with %s", (principal) => {
    expect(principalTypes(principal)).toEqual(["Anonymous", "Identity"]);
  });

  it("keeps the finished part of an unfinished test", () => {
    expect(principalTypes("principal is Identity in Group::")).toEqual(["Identity"]);
    expect(resourceTypes('resource is Nope in Repository::"a"')).toEqual(["Package", "Repository"]);
  });

  it.each([
    "action ==",
    "action == re",
    'action == Action::"nope"',
    'action == Action::"\\u{72}ead"',
    'action == Nope::"read"',
    "action in []",
    "action in [",
    'action in [Action::"read", Act]',
    'action in [Action::"read", Action::"nope"]',
    'action in [Action::"read"',
  ])("rules out no action with %s", (action) => {
    expect(actions(action)).toEqual(allActions);
  });

  it("rules out nothing by a condition", () => {
    const source = `permit (principal, action, resource)
      when { action == Action::"repository:pull" && resource is Repository };`;

    expect(distinct(requestsOf(source), "action").toSorted()).toEqual(allActions);
  });

  it("leaves out a part of the scope", () => {
    const source = 'permit (principal, action == Action::"repository:pull", resource is Policy);';

    expect(possibleRequests(onlyStatement(source), source)).toEqual([]);
    expect(
      distinct(possibleRequests(onlyStatement(source), source, "resource"), "resourceType"),
    ).toEqual(["Repository"]);
  });

  it("takes each statement by itself", () => {
    const source = `permit (principal, action, resource == ) when { resource.
      forbid (principal, action, resource is Package);
      permit (principal, action, resource is Policy);`;

    expect(
      cedarStatements(parser.parse(source)).map(
        (statement) => distinct(possibleRequests(statement, source), "resourceType").length,
      ),
    ).toEqual([allTypes.length, 1, 1]);
  });
});

describe("sharedAttributes", () => {
  it.each([
    ["resource is Package", ["architecture", "name", "version"]],
    // The repository itself is possible too.
    ['resource in Repository::"a"', []],
    ["resource is Session", ["owner"]],
    ["resource", []],
    ["resource is Anonymous", []],
  ])("has what every possible type of %s has", (resource, expected) => {
    const members = sharedAttributes(requestsOf(scope({ resource })), "resource");

    expect([...members.keys()].toSorted()).toEqual(expected);
  });

  it("has an attribute that several types have", () => {
    const source = scope({
      action: 'action in [Action::"session:delete", Action::"apikey:delete"]',
    });

    expect(sharedAttributes(requestsOf(source), "resource")).toEqual(
      new Map([["owner", "Identity"]]),
    );
    expect(sharedAttributes(requestsOf(source), "principal")).toEqual(new Map());
  });
});

describe("sharedContext", () => {
  it.each([
    ['action == Action::"repository:pull"', ["distribution"]],
    ['action in [Action::"repository:pull", Action::"package:publish"]', ["distribution"]],
    ['action in [Action::"repository:pull", Action::"package:read"]', []],
    ["action", []],
  ])("has what every possible action of %s has", (action, expected) => {
    expect([...sharedContext(requestsOf(scope({ action }))).keys()]).toEqual(expected);
  });
});

describe("possibleRepositories", () => {
  // Those possible where a statement compares the distribution, at its last string with "x".
  function repositoriesOf(source: string) {
    const string = descendants(onlyStatement(source), "String").findLast(({ from }) =>
      source.startsWith('"x', from),
    );
    if (string === undefined) {
      throw new Error(`no "x" in ${source}`);
    }
    return possibleRepositories(string, source);
  }

  const isX = 'context.distribution == "x"';

  it.each([
    ['resource == Repository::"a"', ["a"]],
    ['resource in /* a */ Repository::"a"', ["a"]],
    ['resource is Package in Repository::"a"', ["a"]],
    ['resource in Group::"a"', []],
    ['resource in Repository::"a', []],
    ["resource", []],
  ])("finds that of the scope: %s", (resource, expected) => {
    expect(repositoriesOf(`permit (principal, action, ${resource}\n) when { ${isX} };`)).toEqual(
      expected,
    );
  });

  it.each([
    [`resource == Repository::"a" && ${isX}`, ["a"]],
    [`${isX} && Repository::"a" == resource`, ["a"]],
    [`(resource == Repository::"a" || Repository::"b" == resource) && ${isX}`, ["a", "b"]],
    [`resource in [Repository::"a", Repository::"b", Repository::"a"] && ${isX}`, ["a", "b"]],
    [`resource is Package in Repository::"a" && ${isX}`, ["a"]],
    [`[Repository::"a"].contains(resource) && ${isX}`, ["a"]],
    [`principal in Group::"b" && ((resource) == (Repository::"a")) && !(${isX})`, ["a"]],
    [`resource == /* a */ Repository::"a" && /* b */ ${isX}`, ["a"]],
    // Each part of an || has its own.
    [`resource == Repository::"b" || resource == Repository::"a" && ${isX}`, ["a"]],
    // While it's typed.
    ['resource in Repository::"a" && context.distribution == "x', ["a"]],
  ])("finds those that a condition leaves: %s", (condition, expected) => {
    expect(repositoriesOf(`permit (principal, action, resource) when { ${condition} };`)).toEqual(
      expected,
    );
  });

  it.each([
    `resource != Repository::"a" && ${isX}`,
    `!(resource == Repository::"a") && ${isX}`,
    `resource == Repository::"a" || ${isX}`,
    `(resource == Repository::"a" || principal in Group::"b") && ${isX}`,
    `(if resource == Repository::"a" then true else false) && ${isX}`,
    `principal == Repository::"a" && ${isX}`,
    // The package may be in any repository.
    `(resource == Repository::"a" || resource == Package::"b") && ${isX}`,
    `resource in [Repository::"a", Package::"b"] && ${isX}`,
  ])("finds none where any is possible: %s", (condition) => {
    expect(repositoriesOf(`permit (principal, action, resource) when { ${condition} };`)).toEqual(
      [],
    );
  });

  it.each([
    [`when { ${isX} } unless { resource == Repository::"a" }`, []],
    [`when { ${isX} } when { resource == Repository::"a" }`, ["a"]],
    [`unless { ${isX} } when { resource == Repository::"a" }`, ["a"]],
    // Inside the unless, it's the only one.
    [`unless { resource == Repository::"a" && ${isX} }`, ["a"]],
  ])("takes every condition for what it says: %s", (conditions, expected) => {
    expect(repositoriesOf(`permit (principal, action, resource) ${conditions};`)).toEqual(expected);
  });

  it("keeps only what the scope and the conditions both leave", () => {
    const inEither = 'resource in [Repository::"a", Repository::"b"]';

    expect(
      repositoriesOf(
        `permit (principal, action, resource == Repository::"a") when { ${inEither} && ${isX} };`,
      ),
    ).toEqual(["a"]);
  });

  it("finds none of another statement", () => {
    const source = `permit (principal, action, resource) when { ${isX} };
      ${scope({ resource: 'resource == Repository::"a"' })}`;

    expect(repositoriesOf(source)).toEqual([]);
  });
});

// It's true where cedar-go's validator can accept a member that no possible type has.
describe("undecidedRequests", () => {
  // The resource types for which the server looks at the whole condition.
  function undecidedTypes(condition: string, action = "action") {
    const source = `permit (principal, ${action}, resource) ${condition};`;
    const statement = onlyStatement(source);
    const node = statement.getChild("Condition");
    return node === null
      ? []
      : distinct(
          undecidedRequests(node, source, possibleRequests(statement, source)),
          "resourceType",
        ).toSorted();
  }

  it.each([
    "when { resource is Package && resource.name == context.x }",
    "when { !(resource has name) || resource.name }",
    "when { false && resource.name }",
    'when { "a" == "b" && resource.name }',
    'when { resource == Nope::"a" && resource.name }',
    "when { principal == principal || resource.name }",
    'when { action in Action::"read" && resource.name }',
    'when { Action::"package:read" in action && resource.name }',
    'when { Action::"package:read" in (action) && resource.name }',
    'when { Action::"package:read" in [action] && resource.name }',
    "when { resource == ip(resource.name) }",
  ])("has none for %s", (condition) => {
    expect(undecidedTypes(condition)).toEqual([]);
  });

  it.each([
    "when { resource.name }",
    'when { resource.name == "a" && resource.version != "b" }',
    'when { ["a", resource.nope] == context.nope }',
    'when { action == Action::"group:read" && resource.name }',
    'when { resource.name == /* a */ "a" && resource.version }',
    'when { context.distribution == "a" && 1 < 2 }',
  ])("has all for %s", (condition) => {
    expect(undecidedTypes(condition)).toEqual(allTypes);
  });

  it("has those whose type a comparison doesn't rule out", () => {
    expect(undecidedTypes('when { resource == Package::"a" && resource.name }')).toEqual([
      "Package",
    ]);
    expect(undecidedTypes('when { resource in [Repository::"a"] && resource.name }')).toEqual([
      "Package",
      "Repository",
    ]);
    expect(
      undecidedTypes('when { resource == Group::"a" }', 'action == Action::"repository:pull"'),
    ).toEqual([]);
  });
});

describe("a source cut off after any token", () => {
  it("is analyzed without an exception", () => {
    for (const end of tokenEnds) {
      const source = everyConstruct.slice(0, end);
      for (const statement of cedarStatements(parser.parse(source))) {
        const requests = possibleRequests(statement, source);
        const conditions = statement.getChildren("Condition");

        expect(sharedAttributes(requests, "resource").has("nope")).toBe(false);
        expect(sharedContext(requests).has("nope")).toBe(false);
        expect(
          descendants(statement, "String").map((node) => possibleRepositories(node, source).join()),
        ).not.toContain(undefined);
        expect(conditions.map((node) => undecidedRequests(node, source, requests))).not.toContain(
          undefined,
        );
      }
    }
  });
});
