import { describe, expect, it } from "vitest";

import {
  cedarDistributionProblems,
  cedarProblems,
} from "@/features/policies/utils/cedar-checks.ts";
import { cedarLanguage } from "@/features/policies/utils/cedar-language.ts";
import everyConstruct from "@/features/policies/utils/cedar-syntax.cedar?raw";
import { fixedGroups } from "@/mocks/groups-data.ts";
import { fixedIdentities } from "@/mocks/identities-data.ts";
import { fixedPolicies } from "@/mocks/policies-data.ts";
import { fixedRepositories } from "@/mocks/repositories-data.ts";
import { fixedSigningKeys } from "@/mocks/signing-keys-data.ts";
import { m } from "@/paraglide/messages.js";

import type { CedarObjects } from "@/features/policies/utils/cedar-objects.ts";

// The ids in the shared files and in the pinned templates.
const repositoryId = "0198c5a2-0000-7000-8000-000000000001";
const identityId = "0198c5a2-0000-7000-8000-000000000002";
const groupId = "0198c5a2-0000-7000-8000-000000000003";
const missingId = "0198c5a2-0000-7000-8000-000000000009";

function objectsOf(ids: Record<string, ReadonlyArray<{ id: string }>>): CedarObjects {
  return new Map(
    Object.entries(ids).map(([type, objects]) => [
      type,
      new Map(objects.map(({ id }) => [id, { id }])),
    ]),
  );
}

const objects = objectsOf({
  Repository: [{ id: repositoryId }],
  Identity: [{ id: identityId }],
  Group: [{ id: groupId }],
  SigningKey: [],
  Policy: [],
});
const mockObjects = objectsOf({
  Repository: fixedRepositories,
  Identity: fixedIdentities,
  Group: fixedGroups,
  SigningKey: fixedSigningKeys,
  Policy: fixedPolicies,
});
const nothingLoaded: CedarObjects = new Map();

// Each problem with its severity, the text that it underlines and its message.
function problemsOf(source: string, known = objects) {
  return cedarProblems(cedarLanguage.parser.parse(source), source, known).map(
    ({ severity, from, to, message }) => [severity, source.slice(from, to), message],
  );
}

function distributionProblemsOf(
  source: string,
  load: (id: string) => ReadonlyArray<string> | undefined,
) {
  return cedarDistributionProblems(cedarLanguage.parser.parse(source), source, async (id) =>
    load(id),
  ).then((problems) =>
    problems.map(({ severity, from, to, message }) => [severity, source.slice(from, to), message]),
  );
}

// A statement with a condition.
function when(condition: string, scope = "principal, action, resource") {
  return `permit (${scope}) when { ${condition} };`;
}

const packages = 'principal, action == Action::"package:read", resource';

const rejected = byName(
  import.meta.glob<string>("../../../../../feature/policy/testdata/editor/rejected/*.cedar", {
    query: "?raw",
    import: "default",
    eager: true,
  }),
);
const saved = byName(
  import.meta.glob<string>("../../../../../feature/policy/testdata/editor/saved/*.cedar", {
    query: "?raw",
    import: "default",
    eager: true,
  }),
);
const templates = byName(
  import.meta.glob<string>("../../../../../feature/policy/testdata/templates/*.cedar", {
    query: "?raw",
    import: "default",
    eager: true,
  }),
);
const migrations = import.meta.glob<string>("../../../../../migrations/*.sql", {
  query: "?raw",
  import: "default",
  eager: true,
});
const seededPolicies = Object.values(migrations).flatMap((sql) =>
  Array.from(sql.matchAll(/(?<=')(?:permit|forbid) [^']*;(?=')/g), (match) => match[0]),
);

function byName(files: Record<string, string>): Array<[string, string]> {
  return Object.entries(files).map(([path, source]) => [
    path.slice(path.lastIndexOf("/") + 1, -".cedar".length),
    source,
  ]);
}

// The rejected files whose mistake the editor leaves to the server.
const onlyOnSave = [
  "on-save-attribute-after-has",
  "on-save-attribute-of-string",
  "on-save-chained-comparison",
  "on-save-duplicate-annotation",
  "on-save-empty-set",
  "on-save-no-statement",
  "on-save-unknown-function",
  "on-save-unknown-method",
  "on-save-wrong-types",
];

// The Go test TestChecker_EditorFiles runs the server's check on the same files.
describe("the shared files", () => {
  it.each(rejected)("finds an error in the rejected %s, unless it's listed", (name, source) => {
    const hasError = problemsOf(source).some(([severity]) => severity === "error");
    expect(hasError).toBe(!onlyOnSave.includes(name));
  });

  it("lists only files that exist", () => {
    expect(rejected.map(([name]) => name)).toEqual(expect.arrayContaining(onlyOnSave));
  });

  it.each(saved)(
    "finds no error in the saved %s, but a warning if its name says so",
    (name, source) => {
      const severities = problemsOf(source).map(([severity]) => severity);
      expect(severities).toEqual(name.startsWith("warning-") ? ["warning"] : []);
    },
  );
});

describe("the policies that pkgsilo brings", () => {
  it.each(templates)("finds nothing in the template %s", async (_name, source) => {
    expect(problemsOf(source)).toEqual([]);
    expect(await distributionProblemsOf(source, () => ["stable", "testing"])).toEqual([]);
  });

  it("finds nothing in the seeded policies", () => {
    expect(seededPolicies).toHaveLength(4);
    expect(seededPolicies.flatMap((source) => problemsOf(source))).toEqual([]);
  });

  it.each(fixedPolicies.map(({ name, source }) => [name, source ?? ""]))(
    "finds nothing in the mocks' policy %s",
    (_name, source) => {
      expect(problemsOf(source, mockObjects)).toEqual([]);
    },
  );
});

describe("cedarProblems", () => {
  it.each([
    ["a missing semicolon", "permit (principal, action, resource)\n\n// End", ")", "missing"],
    ["a missing operand", when("resource.name =="), "==", "missing"],
    ["a word without what follows it", when("principal == Identity"), "Identity", "missing"],
    [
      "a word in the wrong place",
      "permit (principal, resource, action);",
      "resource",
      "unexpected",
    ],
    [
      "a statement without its effect",
      "// Oops\n(principal, action, resource);",
      "(",
      "unexpected",
    ],
  ])("underlines %s once", (_case, source, text, kind) => {
    const message =
      kind === "missing" ? m.cedarCheckMissing({ text }) : m.cedarCheckUnexpected({ text });
    expect(problemsOf(source)).toEqual([["error", text, message]]);
  });

  it("underlines a string and a comment that aren't closed", () => {
    expect(problemsOf('permit (principal == Group::"a, action, resource);')).toEqual([
      ["error", '"a, action, resource);', m.cedarCheckOpenString()],
    ]);
    expect(problemsOf("permit (principal, action, resource); /* a")).toEqual([
      ["error", "/*", m.cedarCheckOpenComment()],
    ]);
  });

  it("still checks the other statements after a mistake in the syntax", () => {
    const source = `permit (principal, action);\n${when('resource == Repo::"a"')}`;
    expect(problemsOf(source).map(([, text]) => text)).toEqual([")", "Repo"]);
  });

  it.each([
    [
      "an unknown type",
      when('resource == Repo::"a"'),
      "Repo",
      m.cedarCheckUnknownType({ type: "Repo" }),
    ],
    [
      "an unknown type in the scope",
      "permit (principal, action, resource is A::B);",
      "A::B",
      m.cedarCheckUnknownType({ type: "A::B" }),
    ],
    [
      "an unknown action",
      when('action in Action::"nope"'),
      '"nope"',
      m.cedarCheckUnknownAction({ id: "nope" }),
    ],
    [
      "== with a group",
      'permit (principal, action == Action::"read", resource);',
      'action == Action::"read"',
      m.cedarCheckGroupInScope({ id: "read" }),
    ],
    [
      "a scope without any action",
      'permit (principal, action == Action::"group:delete", resource is Package);',
      "resource is Package",
      m.cedarCheckScope(),
    ],
    [
      "an attribute that no type has",
      when("resource.nope == 1", packages),
      "nope",
      m.cedarCheckNoAttribute({ name: "nope" }),
    ],
    [
      "an attribute that a type lacks",
      when(
        "resource.name == 1",
        'principal, action in [Action::"package:read", Action::"group:read"], resource',
      ),
      "name",
      m.cedarCheckAttribute({ name: "name", types: "Group" }),
    ],
    [
      "a context member that no action has",
      when("context.distribution == 1", packages),
      "distribution",
      m.cedarCheckNoContext({ name: "distribution" }),
    ],
    [
      "a context member that an action lacks",
      when(
        "context.distribution == 1",
        'principal, action in [Action::"repository:pull", Action::"repository:delete"], resource',
      ),
      "distribution",
      m.cedarCheckContext({ name: "distribution", actions: "repository:delete" }),
    ],
    [
      "has with an undeclared name",
      when('context has "distribution"'),
      '"distribution"',
      m.cedarCheckHas({ name: "distribution" }),
    ],
    [
      "a group's ID that's no UUID",
      when('principal in Group::"admins"'),
      '"admins"',
      m.cedarCheckId(),
    ],
    [
      "an identity's ID in uppercase",
      when(`principal == Identity::"${identityId.toUpperCase()}"`),
      `"${identityId.toUpperCase()}"`,
      m.cedarCheckId(),
    ],
  ])("calls %s an error", (_case, source, text, message) => {
    expect(problemsOf(source)).toEqual([["error", text, message]]);
  });

  it("names only a few of many types", () => {
    const [[, , message] = []] = problemsOf(when("resource.name == 1"));
    expect(message).toBe(
      m.cedarCheckAttribute({
        name: "name",
        types: m.cedarCheckList({ names: "APIKey, Group, Identity", count: 5 }),
      }),
    );
  });

  it.each([
    [
      "an unknown object",
      when(`resource == Repository::"${missingId}"`),
      `"${missingId}"`,
      m.cedarObjectUnknownInfo(),
    ],
    [
      "a repository's ID that's no UUID",
      when('resource == Repository::"a"'),
      '"a"',
      m.cedarCheckId(),
    ],
    [
      "is with an unknown type",
      when("resource is Repo"),
      "Repo",
      m.cedarCheckUnknownTypeNeverMatches({ type: "Repo" }),
    ],
    ["another Anonymous", when('principal == Anonymous::"a"'), '"a"', m.cedarCheckAnonymous()],
    [
      "== with a group of actions",
      when('Action::"read" == action'),
      'Action::"read"',
      m.cedarCheckGroupInCondition({ id: "read" }),
    ],
  ])("warns about %s", (_case, source, text, message) => {
    expect(problemsOf(source)).toEqual([["warning", text, message]]);
  });

  it("says nothing about the objects of a type whose list isn't there", () => {
    const source = `permit (principal in Group::"${missingId}", action, resource == Repository::"a");`;
    expect(problemsOf(source, nothingLoaded)).toEqual([]);
  });

  it("says nothing about the policies as a whole", () => {
    expect(
      problemsOf(
        'permit (principal, action, resource == Policy::"00000000-0000-0000-0000-000000000000");',
      ),
    ).toEqual([]);
  });

  it("takes a source cut off anywhere", () => {
    for (let end = 0; end <= everyConstruct.length; end += 1) {
      const source = everyConstruct.slice(0, end);
      for (const { from, to } of cedarProblems(
        cedarLanguage.parser.parse(source),
        source,
        objects,
      )) {
        expect(from).toBeLessThan(to);
        expect(to).toBeLessThanOrEqual(end);
      }
    }
  });

  it("finds only names in a source with every construct", () => {
    const messages = problemsOf(everyConstruct).map(([, , message]) => message);
    expect(messages).not.toHaveLength(0);
    expect(messages.filter((message) => message.startsWith("Syntax"))).toEqual([]);
  });
});

describe("cedarDistributionProblems", () => {
  const pull = `principal, action == Action::"repository:pull", resource == Repository::"${repositoryId}"`;
  const load = (id: string) => (id === repositoryId ? ["stable"] : undefined);

  it.each([
    ['context.distribution == "nope"'],
    ['"nope" == context.distribution'],
    ['["stable", "nope"].contains(context["distribution"])'],
    ['context.distribution == "nope" || principal in Group::"a"'],
  ])("warns about %s", async (condition) => {
    expect(await distributionProblemsOf(when(condition, pull), load)).toEqual([
      ["warning", '"nope"', m.cedarCheckDistribution({ name: "nope" })],
    ]);
  });

  it.each([
    ["a distribution of the repository", when('context.distribution == "stable"', pull)],
    ["another string", when('resource.name == "nope"', pull)],
    ["a statement without a repository", when('context.distribution == "nope"')],
    [
      "a repository whose distributions aren't known",
      when(
        `context.distribution == "nope" && resource in [Repository::"${repositoryId}", Repository::"${missingId}"]`,
      ),
    ],
    [
      "a statement that leaves its only repository out",
      `${when('context.distribution == "nope"').slice(0, -1)} unless { resource == Repository::"${repositoryId}" };`,
    ],
  ])("says nothing about %s", async (_case, source) => {
    expect(await distributionProblemsOf(source, load)).toEqual([]);
  });
});
