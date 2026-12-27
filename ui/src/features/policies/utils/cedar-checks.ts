import { findCedarObject } from "@/features/policies/utils/cedar-objects.ts";
import {
  cedarActionGroups,
  cedarActions,
  cedarEntityTypes,
} from "@/features/policies/utils/cedar-schema.ts";
import {
  cedarStatements,
  distinct,
  expressionTypes,
  isContextDistribution,
  memberName,
  namedRepositories,
  possibleRequests,
  undecidedRequests,
} from "@/features/policies/utils/cedar-statement.ts";
import {
  childNodes,
  comparisonOf,
  containsCall,
  descendants,
  finishedEntity,
  isClosedString,
  nodeText,
  stringValue,
  typeName,
  unwrapped,
} from "@/features/policies/utils/cedar-tree.ts";
import { m } from "@/paraglide/messages.js";

import type { CodeEditorProblem } from "@/components/ui/code-editor";
import type { CedarObjects } from "@/features/policies/utils/cedar-objects.ts";
import type { CedarRequest } from "@/features/policies/utils/cedar-statement.ts";
import type { CedarNode, CedarTree } from "@/features/policies/utils/cedar-tree.ts";

// The check of a source in the browser. An error is what the server certainly rejects, a warning what it
// saves or what the editor can't confirm; where neither is certain, it says nothing. The files in
// feature/policy/testdata/editor/ keep it in step with the server's check
// (feature/policy/service/checks.go).

// The problems that need no distributions. A mistake in the syntax can hide what a statement means, so
// only statements without one are checked further.
export function cedarProblems(
  tree: CedarTree,
  source: string,
  objects: CedarObjects,
): Array<CodeEditorProblem> {
  const syntax = syntaxProblem(tree, source);
  return [
    ...(syntax === undefined ? [] : [syntax]),
    ...soundStatements(tree, source).flatMap((statement) => {
      const requests = possibleRequests(statement, source);
      return [
        ...scopeProblems(statement, source, requests),
        ...entityProblems(statement, source, objects),
        ...conditionProblems(statement, source, requests),
      ];
    }),
  ];
}

// The strings compared with context.distribution that name a distribution which none of the
// statement's repositories has. Nothing is said about a statement whose repositories aren't all
// known.
export async function cedarDistributionProblems(
  tree: CedarTree,
  source: string,
  loadDistributions: (repositoryId: string) => Promise<ReadonlyArray<string> | undefined>,
): Promise<Array<CodeEditorProblem>> {
  const problems = soundStatements(tree, source).map(async (statement) => {
    const strings = distributionStrings(statement, source);
    const repositories = strings.length === 0 ? [] : namedRepositories(statement, source);
    if (repositories.length === 0) {
      return [];
    }
    const lists = await Promise.all(repositories.map(loadDistributions));
    if (lists.includes(undefined)) {
      return [];
    }
    const known = new Set(lists.flatMap((list) => list ?? []));
    return strings.flatMap((string) => {
      const name = stringValue(string, source);
      return name === undefined || known.has(name)
        ? []
        : [problem("warning", string, m.cedarCheckDistribution({ name }))];
    });
  });
  return (await Promise.all(problems)).flat();
}

function problem(
  severity: CodeEditorProblem["severity"],
  { from, to }: { from: number; to: number },
  message: string,
): CodeEditorProblem {
  return { severity, from, to, message };
}

// The first mistake in the syntax: the parser may take what follows it for further ones, which aren't.
function syntaxProblem(tree: CedarTree, source: string): CodeEditorProblem | undefined {
  const first = syntaxMistakes(tree.topNode, source).at(0);
  if (first === undefined) {
    return undefined;
  }
  if (first.name === "String") {
    return problem("error", first, m.cedarCheckOpenString());
  }
  if (first.name === "BlockComment") {
    return problem("error", { from: first.from, to: first.from + 2 }, m.cedarCheckOpenComment());
  }
  const covered = firstLine(first, source);
  if (covered.from < covered.to) {
    const text = source.slice(covered.from, covered.to);
    return problem("error", covered, m.cedarCheckUnexpected({ text }));
  }
  // An empty node is where the parser missed something, which may be lines after the mistake.
  const all = tokens(tree);
  const before = all.findLast(({ to }) => to <= first.from);
  if (before !== undefined) {
    return problem(
      "error",
      firstLine(before, source),
      m.cedarCheckMissing({ text: nodeText(before, source) }),
    );
  }
  // At the start, as before the scope of a statement without its permit.
  const next = all.at(0);
  return next && problem("error", next, m.cedarCheckUnexpected({ text: nodeText(next, source) }));
}

// The error nodes of the parser, and what the grammar accepts for the sake of what follows: a string
// and a comment that aren't closed.
function syntaxMistakes(node: CedarNode, source: string): Array<CedarNode> {
  const mistakes: Array<CedarNode> = [];
  node.cursor().iterate((current) => {
    const isOpen =
      (current.name === "String" && !isClosedString(current.node, source)) ||
      (current.name === "BlockComment" &&
        !/^\/\*[^]*\*\/$/.test(source.slice(current.from, current.to)));
    if (current.type.isError || isOpen) {
      mistakes.push(current.node);
    }
  });
  return mistakes;
}

function soundStatements(tree: CedarTree, source: string): Array<CedarNode> {
  return cedarStatements(tree).filter(
    (statement) => syntaxMistakes(statement, source).length === 0,
  );
}

// The text of a node without the space around it, up to the end of its first line.
function firstLine(node: CedarNode, source: string): { from: number; to: number } {
  const text = source.slice(node.from, node.to);
  const from = node.from + (text.length - text.trimStart().length);
  const line = text.trim().split("\n", 1)[0]?.trimEnd() ?? "";
  return { from, to: from + line.length };
}

// The tokens that the parser knows, without the comments.
function tokens(tree: CedarTree): Array<CedarNode> {
  const found: Array<CedarNode> = [];
  tree.cursor().iterate(({ node, name, type }) => {
    if (
      node.firstChild === null &&
      node.from < node.to &&
      !type.isError &&
      !name.endsWith("Comment")
    ) {
      found.push(node);
    }
  });
  return found;
}

const scopeParts = [
  { name: "ResourceScope", variable: "resource" },
  { name: "ActionScope", variable: "action" },
  { name: "PrincipalScope", variable: "principal" },
] as const;

function scopeProblems(
  statement: CedarNode,
  source: string,
  requests: ReadonlyArray<CedarRequest>,
): Array<CodeEditorProblem> {
  const scope = statement.getChild("Scope");
  if (scope === null) {
    return [];
  }
  const types = scopeParts.flatMap(({ name }) => {
    const part = scope.getChild(name);
    return part === null ? [] : unknownTypeProblem(part, source, "error");
  });
  if (requests.length > 0) {
    return types;
  }
  const action = scope.getChild("ActionScope");
  const entity = action?.getChild("CompareOp")?.nextSibling ?? null;
  const id = finishedEntity(entity, source)?.id;
  if (action !== null && id !== undefined && cedarActionGroups.has(id)) {
    return [...types, problem("error", action, m.cedarCheckGroupInScope({ id }))];
  }
  // The last part that the others leave a request to is what the user wrote last.
  const culprit = scopeParts.find(
    ({ variable }) => possibleRequests(statement, source, variable).length > 0,
  );
  const part = (culprit && scope.getChild(culprit.name)) ?? scope;
  return [...types, problem("error", part, m.cedarCheckScope())];
}

// The type after an is, if the schema lacks it.
function unknownTypeProblem(
  node: CedarNode,
  source: string,
  severity: CodeEditorProblem["severity"],
): Array<CodeEditorProblem> {
  const type = typeName(node, source);
  if (type === undefined || type === "Action" || cedarEntityTypes.has(type)) {
    return [];
  }
  const names = node.getChildren("TypeName");
  const range = { from: names[0]?.from ?? node.from, to: names.at(-1)?.to ?? node.to };
  const message =
    severity === "error"
      ? m.cedarCheckUnknownType({ type })
      : m.cedarCheckUnknownTypeNeverMatches({ type });
  return [problem(severity, range, message)];
}

const uuid = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;

// The server looks at every entity, whatever stands around it.
function entityProblems(
  statement: CedarNode,
  source: string,
  objects: CedarObjects,
): Array<CodeEditorProblem> {
  return descendants(statement, "Entity").flatMap((node) => {
    const unknownType = unknownTypeProblem(node, source, "error");
    const entity = finishedEntity(node, source);
    const string = node.getChild("String");
    if (unknownType.length > 0 || entity === undefined || string === null) {
      return unknownType;
    }
    const { type, id } = entity;
    if (type === "Action") {
      return cedarActions.has(id) || cedarActionGroups.has(id)
        ? []
        : [problem("error", string, m.cedarCheckUnknownAction({ id }))];
    }
    if (type === "Anonymous") {
      return id === "anonymous" ? [] : [problem("warning", string, m.cedarCheckAnonymous())];
    }
    if (!uuid.test(id)) {
      if (type === "Group" || type === "Identity") {
        return [problem("error", string, m.cedarCheckId())];
      }
      return objects.has(type) ? [problem("warning", string, m.cedarCheckId())] : [];
    }
    return findCedarObject(objects, entity) === "unknown"
      ? [problem("warning", string, m.cedarObjectUnknownInfo())]
      : [];
  });
}

function conditionProblems(
  statement: CedarNode,
  source: string,
  requests: ReadonlyArray<CedarRequest>,
): Array<CodeEditorProblem> {
  return statement.getChildren("Condition").flatMap((condition) => {
    const undecided = undecidedRequests(condition, source, requests);
    return [
      ...descendants(condition, "MemberExpression").flatMap((node) =>
        memberProblem(node, source, requests, undecided),
      ),
      ...descendants(condition, "HasExpression").flatMap((node) => hasProblems(node, source)),
      ...descendants(condition, "IsExpression").flatMap((node) =>
        unknownTypeProblem(node, source, "warning"),
      ),
      ...descendants(condition, "BinaryExpression").flatMap((node) =>
        actionGroupProblem(node, source),
      ),
    ];
  });
}

// An attribute or a context member that a possible request lacks, one for which the server doesn't skip any
// part of the condition.
function memberProblem(
  node: CedarNode,
  source: string,
  requests: ReadonlyArray<CedarRequest>,
  undecided: ReadonlyArray<CedarRequest>,
): Array<CodeEditorProblem> {
  const name = memberName(node, source);
  const written = node.getChild("AttributeName") ?? node.getChild("String");
  if (name === undefined || written === null) {
    return [];
  }
  const isContext = unwrapped(node.firstChild)?.name === "context";
  const ownersIn = (among: ReadonlyArray<CedarRequest>) =>
    isContext
      ? distinct(among, "action")
      : [
          ...new Set(
            // One by one: the type of a member before this one may be known for some requests only.
            among.flatMap((request) => expressionTypes(node.firstChild, source, [request]) ?? []),
          ),
        ];
  const isLacking = (owner: string) => {
    const members = isContext
      ? cedarActions.get(owner)?.context
      : cedarEntityTypes.get(owner)?.attributes;
    return members?.has(name) !== true;
  };
  if (!ownersIn(undecided).some(isLacking)) {
    return [];
  }
  const owners = ownersIn(requests);
  const lacking = owners.filter(isLacking);
  if (lacking.length === owners.length) {
    const message = isContext ? m.cedarCheckNoContext({ name }) : m.cedarCheckNoAttribute({ name });
    return [problem("error", written, message)];
  }
  const names = shortList(lacking);
  const message = isContext
    ? m.cedarCheckContext({ name, actions: names })
    : m.cedarCheckAttribute({ name, types: names });
  return [problem("error", written, message)];
}

const maxListed = 3;

function shortList(names: ReadonlyArray<string>): string {
  const listed = names.slice(0, maxListed).join(", ");
  return names.length <= maxListed
    ? listed
    : m.cedarCheckList({ names: listed, count: names.length - maxListed });
}

const attributeNames = new Set(
  [...cedarEntityTypes.values()].flatMap(({ attributes }) => [...attributes.keys()]),
);

// The names after has that no entity type declares. The server rejects them wherever they stand, those of
// the context included.
function hasProblems(node: CedarNode, source: string): Array<CodeEditorProblem> {
  const has = node.getChild("has");
  return childNodes(node).flatMap((child) => {
    if (has === null || child.from < has.to || !["AttributeName", "String"].includes(child.name)) {
      return [];
    }
    const name = child.name === "String" ? stringValue(child, source) : nodeText(child, source);
    return name === undefined || attributeNames.has(name)
      ? []
      : [problem("error", child, m.cedarCheckHas({ name }))];
  });
}

// `action == Action::"read"`, which is never true: a request has an action, not a group.
function actionGroupProblem(node: CedarNode, source: string): Array<CodeEditorProblem> {
  const comparison = comparisonOf(node, source);
  if (comparison?.operator !== "==") {
    return [];
  }
  const sides = [unwrapped(comparison.left), unwrapped(comparison.right)];
  if (!sides.some((side) => side?.name === "action")) {
    return [];
  }
  return sides.flatMap((side) => {
    const entity = finishedEntity(side, source);
    return side && entity?.type === "Action" && cedarActionGroups.has(entity.id)
      ? [problem("warning", side, m.cedarCheckGroupInCondition({ id: entity.id }))]
      : [];
  });
}

// The strings that a statement compares context.distribution with, also as elements of a set.
function distributionStrings(statement: CedarNode, source: string): Array<CedarNode> {
  return descendants(statement, "BinaryExpression", "MethodCall").flatMap((node) => {
    const call = containsCall(node, source);
    if (call !== undefined) {
      return isContextDistribution(call.argument, source) ? call.set.getChildren("String") : [];
    }
    const comparison = comparisonOf(node, source);
    if (comparison === undefined || !["==", "!="].includes(comparison.operator)) {
      return [];
    }
    const { left, right } = comparison;
    return [
      [left, right],
      [right, left],
    ].flatMap(([member, other]) => {
      const string = unwrapped(other ?? null);
      return string?.name === "String" && isContextDistribution(member ?? null, source)
        ? [string]
        : [];
    });
  });
}
