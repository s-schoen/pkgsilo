import {
  cedarActionGroups,
  cedarActions,
  cedarEntityTypes,
} from "@/features/policies/utils/cedar-schema.ts";
import {
  distinct,
  expressionTypes,
  isContextDistribution,
  membersOf,
  possibleRepositories,
  possibleRequests,
  statementOf,
} from "@/features/policies/utils/cedar-statement.ts";
import {
  comparisonOf,
  containsCall,
  isClosedString,
  isComment,
  nodeText,
  typeName,
  typeWithParents,
  unwrapped,
} from "@/features/policies/utils/cedar-tree.ts";

import type { CedarMembers } from "@/features/policies/utils/cedar-schema.ts";
import type { CedarRequest } from "@/features/policies/utils/cedar-statement.ts";
import type { CedarNode, CedarTree, CedarVariable } from "@/features/policies/utils/cedar-tree.ts";

// How much of an entity such as Repository::"…" is still to be written: all of it, the id with its
// quotes after the type, or the id between them.
export type CedarEntityPart = "entity" | "quotedId" | "id";

// What fits at a position, with only what the rest of the statement still allows.
export type CedarExpected =
  // permit or forbid.
  | { kind: "effect" }
  // when or unless.
  | { kind: "condition" }
  | { kind: "scopeOperator"; operators: ReadonlyArray<string> }
  // An entity of one of the types. For a part of it, that's the type before the position, which may
  // be one that isn't in the schema.
  | { kind: "entity"; part: CedarEntityPart; types: ReadonlyArray<string> }
  | {
      kind: "action";
      part: CedarEntityPart;
      actions: ReadonlyArray<string>;
      // The groups that hold one of the actions; none where a group never matches.
      groups: ReadonlyArray<string>;
    }
  | { kind: "entityType"; types: ReadonlyArray<string> }
  | { kind: "member"; members: CedarMembers }
  | { kind: "setMethod" }
  // The inside of a string that's compared with context.distribution.
  | { kind: "distribution"; repositories: ReadonlyArray<string> }
  | { kind: "comment" }
  // The inside of any other string.
  | { kind: "string" };

// `from` and `to` are the range of what's written there so far, which may be empty: a word, or the inside
// of a string.
export type CedarExpectation = CedarExpected & { from: number; to: number };

// Works out what's expected at a position, or undefined if that's nothing the editor can name. The tree
// has to reach at least as far as the position.
export function expectationAt(
  tree: CedarTree,
  source: string,
  position: number,
): CedarExpectation | undefined {
  const around = leafBefore(tree, position);
  if (around !== undefined && isInComment(around, source, position)) {
    return { kind: "comment", from: around.from, to: around.to };
  }
  if (around?.name === "String" && isInString(around, source, position)) {
    const from = around.from + 1;
    // The rest of the line after an open quote isn't what the user means by the string.
    const to = isClosedString(around, source) ? around.to - 1 : position;
    return { ...expectedInString(around, source), from, to };
  }

  const word = expectedFor(tree, source, writtenAt(source, position));
  if (word !== undefined && !isWholeEntity(word)) {
    return word;
  }
  const name = expectedFor(tree, source, nameAt(source, position));
  if (isWholeEntity(name)) {
    return name;
  }
  if (word !== undefined) {
    return word;
  }
  const id = expectedFor(tree, source, actionIdAt(source, position));
  return id?.kind === "action" ? id : undefined;
}

function expectedFor(
  tree: CedarTree,
  source: string,
  { from, to }: { from: number; to: number },
): CedarExpectation | undefined {
  const expected = expectedAfter(leafBefore(tree, from, true), source, from);
  return expected && { ...expected, from, to };
}

function isWholeEntity(expectation: CedarExpectation | undefined): boolean {
  return expectation?.kind === "entity" && expectation.part === "entity";
}

function isInComment(leaf: CedarNode, source: string, position: number): boolean {
  if (leaf.name === "LineComment") {
    return position <= leaf.to;
  }
  if (leaf.name !== "BlockComment") {
    return false;
  }
  const text = nodeText(leaf, source);
  const isClosed = text.length >= 4 && text.endsWith("*/");
  return position < leaf.to || (position === leaf.to && !isClosed);
}

function isInString(leaf: CedarNode, source: string, position: number): boolean {
  return position < leaf.to || (position === leaf.to && !isClosedString(leaf, source));
}

// The last token that starts before a position.
function leafBefore(
  tree: CedarTree,
  position: number,
  skipComments = false,
): CedarNode | undefined {
  let last: CedarNode | undefined;
  tree.iterate({
    from: 0,
    to: position,
    enter: ({ node }) => {
      if (
        node.firstChild === null &&
        node.from < Math.min(position, node.to) &&
        !(skipComments && isComment(node))
      ) {
        last = node;
      }
    },
  });
  return last;
}

// The word around a position, or the first half of a ==.
function writtenAt(source: string, position: number): { from: number; to: number } {
  const [before = ""] = /\w*$/.exec(source.slice(0, position)) ?? [];
  const [after = ""] = /^\w*/.exec(source.slice(position)) ?? [];
  if (
    before === "" &&
    /(?<![=!<>])=$/.test(source.slice(0, position)) &&
    source[position] !== "="
  ) {
    return { from: position - 1, to: position };
  }
  return { from: position - before.length, to: position + (before === "" ? 0 : after.length) };
}

// The name or the id of an object around a position, which goes where an entity does. Unlike a word, it
// may hold a hyphen or a dot, as `web-01` does, which the grammar takes for an expression.
function nameAt(source: string, position: number): { from: number; to: number } {
  const [before = ""] = /[\p{L}\p{N}_.-]*$/u.exec(source.slice(0, position)) ?? [];
  const [after = ""] = /^[\p{L}\p{N}_-]*/u.exec(source.slice(position)) ?? [];
  return { from: position - before.length, to: position + (before === "" ? 0 : after.length) };
}

// The id of an action around a position, typed without its quotes, as in `action == repository:pull`. The
// grammar has no word with a colon.
function actionIdAt(source: string, position: number): { from: number; to: number } {
  const [before = ""] = /[\w:]*$/.exec(source.slice(0, position)) ?? [];
  const [after = ""] = /^[\w:]*/.exec(source.slice(position)) ?? [];
  return { from: position - before.length, to: position + (before === "" ? 0 : after.length) };
}

// What's expected after a token.
function expectedAfter(
  before: CedarNode | undefined,
  source: string,
  position: number,
): CedarExpected | undefined {
  if (before === undefined) {
    return { kind: "effect" };
  }
  const token = nodeText(before, source);
  const { parent } = before;
  if (parent === null) {
    return undefined;
  }
  const requests = () => possibleRequests(statementOf(before), source);

  // Of what's suggested, only the name or the id of an object starts with a digit.
  if (startsWithDigit(source, position)) {
    const expected =
      expectedInScope(before, parent, source, position) ??
      (isBeforeOperand(before, parent, token)
        ? expectedOperand(parent, source, position)
        : undefined);
    return expected?.kind === "entity" ? expected : undefined;
  }
  if (token === ";" || (parent.name === "Annotation" && token === ")")) {
    return { kind: "effect" };
  }
  if (before.name === "AnnotationName" || parent.name === "AnnotationName") {
    return { kind: "effect" };
  }
  if (
    (parent.name === "Scope" && token === ")") ||
    (parent.name === "Condition" && token === "}")
  ) {
    return { kind: "condition" };
  }

  const inScope = expectedInScope(before, parent, source, position);
  if (inScope !== undefined) {
    return inScope;
  }
  if (token === "::" && parent.name === "Entity") {
    return expectedId(parent, source, "quotedId");
  }
  if (token === "is" && parent.name === "IsExpression") {
    const types = expressionTypes(parent.firstChild, source, requests());
    return entityTypes(types ?? [...cedarEntityTypes.keys()]);
  }
  if (token === "." && ["MemberExpression", "MethodCall"].includes(parent.name)) {
    const object = unwrapped(parent.firstChild);
    return object?.name === "Set"
      ? { kind: "setMethod" }
      : member(membersOf(object, source, requests()));
  }
  if (token === "has" && parent.name === "HasExpression") {
    const object = unwrapped(parent.firstChild);
    // The server rejects `context has …` for every name.
    return object?.name === "context" ? undefined : member(membersOf(object, source, requests()));
  }
  return isBeforeOperand(before, parent, token)
    ? expectedOperand(parent, source, position)
    : undefined;
}

function startsWithDigit(source: string, position: number): boolean {
  return /\d/.test(source.charAt(position));
}

function isBeforeOperand(before: CedarNode, parent: CedarNode, token: string): boolean {
  return (
    before.name === "CompareOp" ||
    before.name === "in" ||
    (parent.name === "Set" && (token === "[" || token === ","))
  );
}

function expectedInScope(
  before: CedarNode,
  parent: CedarNode,
  source: string,
  position: number,
): CedarExpected | undefined {
  const part = parent.name === "EntityList" ? parent.parent : parent;
  const variable = part === null ? undefined : scopeVariable(part);
  if (part === null || variable === undefined) {
    return undefined;
  }
  if (before.name === variable) {
    const operators = variable === "action" ? ["==", "in"] : ["==", "in", "is"];
    return { kind: "scopeOperator", operators };
  }
  if (before.name === "is") {
    return entityTypes(variableTypes(part, variable, source));
  }
  // After the type of an is.
  if (before.name === "TypeName" && parent === part) {
    return { kind: "scopeOperator", operators: ["in"] };
  }
  const isElement = parent !== part && (before.name === "[" || before.name === ",");
  return isElement || (parent === part && (before.name === "CompareOp" || before.name === "in"))
    ? expectedOperand(parent, source, position)
    : undefined;
}

function scopeVariable(node: CedarNode): CedarVariable | undefined {
  switch (node.name) {
    case "PrincipalScope":
      return "principal";
    case "ActionScope":
      return "action";
    case "ResourceScope":
      return "resource";
    default:
      return undefined;
  }
}

function requestsOfScope(
  part: CedarNode,
  variable: CedarVariable,
  source: string,
): ReadonlyArray<CedarRequest> {
  return possibleRequests(statementOf(part), source, variable);
}

function variableTypes(part: CedarNode, variable: CedarVariable, source: string): Array<string> {
  const requests = requestsOfScope(part, variable, source);
  return distinct(requests, variable === "principal" ? "principalType" : "resourceType");
}

// What an expression is compared with: the other operand, or the one that the set around it is.
type Counterpart = {
  operator: "==" | "in";
  other: CedarNode | null;
  // The requests that count for it: in the scope, those that the other parts allow.
  requests: ReadonlyArray<CedarRequest>;
};

function counterpart(
  container: CedarNode | null,
  source: string,
  position: number,
): Counterpart | undefined {
  if (container === null) {
    return undefined;
  }
  if (container.name === "EntityList") {
    return counterpart(container.parent, source, position);
  }
  const variable = scopeVariable(container);
  if (variable !== undefined) {
    return {
      operator: container.getChild("in") === null ? "==" : "in",
      other: container.getChild(variable),
      requests: requestsOfScope(container, variable, source),
    };
  }

  const requests = possibleRequests(statementOf(container), source);
  if (container.name === "Set") {
    let set = container;
    while (set.parent?.name === "Parenthesized") {
      set = set.parent;
    }
    const call = containsCall(set.parent, source);
    if (call !== undefined) {
      return { operator: "==", other: call.argument, requests };
    }
    const outer = set.parent === null ? undefined : comparisonOf(set.parent, source);
    if (outer?.operator === "in" && set.from >= outer.operatorNode.to) {
      return { operator: "in", other: outer.left, requests };
    }
    // Without anything around it, the first element says what the set holds.
    return { operator: "==", other: container.getChild("Expression"), requests };
  }
  const comparison = comparisonOf(container, source);
  if (comparison === undefined) {
    return undefined;
  }
  const { operator, operatorNode, left, right } = comparison;
  if (operator === "in") {
    return position >= operatorNode.to ? { operator, other: left, requests } : undefined;
  }
  return operator === "==" || operator === "!="
    ? { operator: "==", other: position >= operatorNode.to ? left : right, requests }
    : undefined;
}

// What fits as the operand of a comparison, or as an element of a set.
function expectedOperand(
  container: CedarNode,
  source: string,
  position: number,
): CedarExpected | undefined {
  const compared = counterpart(container, source, position);
  if (compared === undefined) {
    return undefined;
  }
  const { operator, other, requests } = compared;
  const known = expressionTypes(other, source, requests);
  if (known === undefined && startsWithDigit(source, position)) {
    // It may as well be a number.
    return undefined;
  }
  const types = known ?? [...cedarEntityTypes.keys()];
  if (types.includes("Action")) {
    return action("entity", operator, requests);
  }
  const fitting = operator === "in" ? types.flatMap(typeWithParents) : types;
  return fitting.length === 0
    ? undefined
    : { kind: "entity", part: "entity", types: [...new Set(fitting)] };
}

function expectedInString(string: CedarNode, source: string): CedarExpected {
  const { parent } = string;
  if (parent?.name === "Entity") {
    return expectedId(parent, source, "id") ?? { kind: "string" };
  }
  const other = unwrapped(counterpart(parent, source, string.from)?.other ?? null);
  return isContextDistribution(other, source)
    ? { kind: "distribution", repositories: possibleRepositories(string, source) }
    : { kind: "string" };
}

function expectedId(
  entity: CedarNode,
  source: string,
  part: CedarEntityPart,
): CedarExpected | undefined {
  const type = typeName(entity, source);
  if (type === undefined) {
    return undefined;
  }
  if (type !== "Action") {
    return { kind: "entity", part, types: [type] };
  }
  const compared = counterpart(entity.parent, source, entity.from);
  // Compared with something else than the action, nothing is known of it.
  return compared === undefined
    ? action(part, "in", possibleRequests(statementOf(entity), source))
    : action(part, compared.operator, compared.requests);
}

function action(
  part: CedarEntityPart,
  operator: "==" | "in",
  requests: ReadonlyArray<CedarRequest>,
): CedarExpected {
  const actions = distinct(requests, "action");
  const groups = new Set(actions.flatMap((id) => cedarActions.get(id)?.groups ?? []));
  return {
    kind: "action",
    part,
    actions,
    groups:
      operator === "==" ? [] : [...cedarActionGroups.keys()].filter((group) => groups.has(group)),
  };
}

function entityTypes(types: ReadonlyArray<string>): CedarExpected | undefined {
  return types.length === 0 ? undefined : { kind: "entityType", types };
}

function member(members: CedarMembers): CedarExpected | undefined {
  return members.size === 0 ? undefined : { kind: "member", members };
}
