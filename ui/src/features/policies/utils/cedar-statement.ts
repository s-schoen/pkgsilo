import {
  cedarActionGroups,
  cedarActions,
  cedarEntityTypes,
} from "@/features/policies/utils/cedar-schema.ts";
import {
  childNodes,
  comparisonOf,
  containsCall,
  descendants,
  finishedEntity,
  nodeText,
  stringValue,
  typeName,
  typeWithParents,
  unwrapped,
} from "@/features/policies/utils/cedar-tree.ts";

import type { CedarMembers } from "@/features/policies/utils/cedar-schema.ts";
import type { CedarNode, CedarTree, CedarVariable } from "@/features/policies/utils/cedar-tree.ts";

// What a statement can still mean, worked out from its scope. A part of it that's unfinished, or that
// names something unknown, rules out nothing.

// A request that the schema allows: an action with one type of principal and one of resource.
export type CedarRequest = { principalType: string; action: string; resourceType: string };

const allRequests: ReadonlyArray<CedarRequest> = [...cedarActions.values()].flatMap((action) =>
  action.principalTypes.flatMap((principalType) =>
    action.resourceTypes.map((resourceType) => ({
      principalType,
      action: action.id,
      resourceType,
    })),
  ),
);

const scopeNodes = {
  principal: "PrincipalScope",
  action: "ActionScope",
  resource: "ResourceScope",
};

// The statements of a source, as its Policy nodes.
export function cedarStatements(tree: CedarTree): Array<CedarNode> {
  return tree.topNode.getChildren("Policy");
}

// The statement that a node is in.
export function statementOf(node: CedarNode): CedarNode | undefined {
  let current: CedarNode | null = node;
  while (current !== null && current.name !== "Policy") {
    current = current.parent;
  }
  return current ?? undefined;
}

// The requests that the scope of a statement doesn't rule out. There are none if the server would find no
// applicable action. `except` leaves out what one variable's part of the scope says, for the
// suggestions in that part.
export function possibleRequests(
  statement: CedarNode | undefined,
  source: string,
  except?: CedarVariable,
): ReadonlyArray<CedarRequest> {
  const scope = statement?.getChild("Scope");
  const part = (variable: CedarVariable) =>
    variable === except ? null : (scope?.getChild(scopeNodes[variable]) ?? null);
  const principals = scopeTypes(part("principal"), source);
  const actions = scopeActions(part("action"), source);
  const resources = scopeTypes(part("resource"), source);
  return allRequests.filter(
    ({ principalType, action, resourceType }) =>
      principals?.has(principalType) !== false &&
      actions?.has(action) !== false &&
      resources?.has(resourceType) !== false,
  );
}

// The entity types that the part of the scope for the principal or the resource allows, or undefined if
// it rules out nothing.
function scopeTypes(part: CedarNode | null, source: string): Set<string> | undefined {
  if (part === null) {
    return undefined;
  }
  let allowed: Set<string> | undefined;
  const type = typeName(part, source);
  if (type !== undefined && cedarEntityTypes.has(type)) {
    allowed = new Set([type]);
  }
  const entity = finishedEntity(part.getChild("Entity"), source);
  // An action is an entity too, but never a principal or a resource.
  if (entity === undefined || (!cedarEntityTypes.has(entity.type) && entity.type !== "Action")) {
    return allowed;
  }
  const fitting =
    part.getChild("in") === null
      ? [entity.type]
      : [...cedarEntityTypes.keys()].filter((name) => typeWithParents(name).includes(entity.type));
  return new Set(fitting.filter((name) => allowed?.has(name) !== false));
}

// The actions that the scope allows, or undefined if it rules out nothing.
function scopeActions(part: CedarNode | null, source: string): Set<string> | undefined {
  const operator = part?.getChild("CompareOp") ?? part?.getChild("in");
  const operand = operator?.nextSibling;
  if (!operator || !operand) {
    return undefined;
  }
  const elements =
    operand.name === "EntityList"
      ? childNodes(operand).filter((node) => !["[", ",", "]"].includes(node.name))
      : [operand];
  const actions = new Set<string>();
  for (const element of elements) {
    const entity = finishedEntity(element, source);
    if (entity === undefined) {
      return undefined;
    }
    if (entity.type !== "Action") {
      if (cedarEntityTypes.has(entity.type)) {
        // No action is an entity of another type.
        continue;
      }
      return undefined;
    }
    const group = cedarActionGroups.get(entity.id);
    if (group === undefined && !cedarActions.has(entity.id)) {
      return undefined;
    }
    // == a group matches nothing: no request has it as its action.
    if (group === undefined) {
      actions.add(entity.id);
    } else if (operator.name === "in") {
      group.actions.forEach((id) => actions.add(id));
    }
  }
  return elements.length === 0 ? undefined : actions;
}

// The values of one member of the requests, each once.
export function distinct(
  requests: ReadonlyArray<CedarRequest>,
  member: keyof CedarRequest,
): Array<string> {
  return [...new Set(requests.map((request) => request[member]))];
}

// The attributes that every possible type of the principal or the resource has.
export function sharedAttributes(
  requests: ReadonlyArray<CedarRequest>,
  variable: "principal" | "resource",
): CedarMembers {
  const types = distinct(requests, variable === "principal" ? "principalType" : "resourceType");
  return attributesOfAll(types);
}

// The members that the context of every possible action has.
export function sharedContext(requests: ReadonlyArray<CedarRequest>): CedarMembers {
  return sharedMembers(
    distinct(requests, "action").map((action) => cedarActions.get(action)?.context ?? new Map()),
  );
}

function attributesOfAll(types: ReadonlyArray<string>): CedarMembers {
  return sharedMembers(types.map((type) => cedarEntityTypes.get(type)?.attributes ?? new Map()));
}

function sharedMembers(all: ReadonlyArray<CedarMembers>): CedarMembers {
  const [first, ...others] = all;
  if (all.length === 0) {
    return new Map();
  }
  return new Map(
    [...first].filter(([name, type]) => others.every((members) => members.get(name) === type)),
  );
}

// The attributes or context members that an expression certainly has, in any possible request.
export function membersOf(
  expression: CedarNode | null,
  source: string,
  requests: ReadonlyArray<CedarRequest>,
): CedarMembers {
  const node = unwrapped(expression);
  if (node?.name === "context") {
    return sharedContext(requests);
  }
  return attributesOfAll(expressionTypes(node, source, requests) ?? []);
}

// The entity types that the value of an expression can have: none if it's no entity, and undefined if
// that's unknown.
export function expressionTypes(
  expression: CedarNode | null,
  source: string,
  requests: ReadonlyArray<CedarRequest>,
): Array<string> | undefined {
  const node = unwrapped(expression);
  switch (node?.name) {
    case "principal":
      return distinct(requests, "principalType");
    case "resource":
      return distinct(requests, "resourceType");
    case "action":
      return ["Action"];
    case "Entity": {
      const type = typeName(node, source);
      const isKnown = type === "Action" || (type !== undefined && cedarEntityTypes.has(type));
      return isKnown ? [type] : undefined;
    }
    case "MemberExpression": {
      const name = memberName(node, source);
      const type =
        name === undefined ? undefined : membersOf(node.firstChild, source, requests).get(name);
      if (type === undefined) {
        return undefined;
      }
      return cedarEntityTypes.has(type) ? [type] : [];
    }
    case "context":
    case "String":
    case "Number":
    case "Boolean":
    case "Set":
    case "Record":
    case "UnaryExpression":
    case "BinaryExpression":
    case "HasExpression":
    case "LikeExpression":
    case "IsExpression":
      return [];
    default:
      return undefined;
  }
}

// The name of the member that a MemberExpression reads, in either form.
export function memberName(node: CedarNode, source: string): string | undefined {
  const name = node.getChild("AttributeName");
  if (name !== null) {
    return nodeText(name, source);
  }
  const string = node.getChild("String");
  return string === null ? undefined : stringValue(string, source);
}

// Whether an expression is context.distribution.
export function isContextDistribution(expression: CedarNode | null, source: string): boolean {
  const node = unwrapped(expression);
  return (
    node?.name === "MemberExpression" &&
    unwrapped(node.firstChild)?.name === "context" &&
    memberName(node, source) === "distribution"
  );
}

// The ids of the repositories that a statement names: those of its resource scope, and those that a
// condition compares resource with.
export function namedRepositories(statement: CedarNode | undefined, source: string): Array<string> {
  if (statement === undefined) {
    return [];
  }
  const operands: Array<CedarNode | null> = [
    statement.getChild("Scope")?.getChild("ResourceScope") ?? null,
  ];
  const isResource = (node: CedarNode | null) => unwrapped(node)?.name === "resource";
  for (const node of descendants(statement, "BinaryExpression", "IsExpression", "MethodCall")) {
    const comparison = comparisonOf(node, source);
    const call = containsCall(node, source);
    if (comparison !== undefined && ["==", "in"].includes(comparison.operator)) {
      if (isResource(comparison.left)) {
        operands.push(comparison.right);
      } else if (comparison.operator === "==" && isResource(comparison.right)) {
        operands.push(comparison.left);
      }
    } else if (call !== undefined && isResource(call.argument)) {
      operands.push(call.set);
    }
  }
  const ids = operands.flatMap((operand) => {
    const entities = operand === null ? [] : descendants(operand, "Entity");
    return entities.flatMap((entity) => {
      const { type, id } = finishedEntity(entity, source) ?? {};
      return type === "Repository" && id !== undefined ? [id] : [];
    });
  });
  return [...new Set(ids)];
}

// The requests, one for each combination of types and context, for which the server certainly looks at every
// part of a condition. It checks a condition for each possible request on its own, and skips a
// part once a test before it has a result for that request: is, has, true or false, and a comparison
// that the types alone decide, such as `resource == Group::"…"` where the resource is a repository. Which
// part that is isn't worked out, so a request with any such test in the condition is left out. Another
// condition of the statement never matters.
export function undecidedRequests(
  condition: CedarNode,
  source: string,
  requests: ReadonlyArray<CedarRequest>,
): ReadonlyArray<CedarRequest> {
  if (descendants(condition, "IsExpression", "HasExpression", "Boolean").length > 0) {
    return [];
  }
  const kinds = new Map(
    requests.map((request) => {
      const context = cedarActions.get(request.action)?.context ?? new Map<string, string>();
      return [[request.principalType, request.resourceType, ...context].join(), request];
    }),
  );
  const comparisons = descendants(condition, "BinaryExpression");
  return [...kinds.values()].filter(
    (request) => !comparisons.some((comparison) => mayBeDecided(comparison, source, [request])),
  );
}

const literals = new Set(["String", "Number", "Entity", "Set", "Record"]);
const variables = new Set(["principal", "action", "resource", "context"]);

// Whether the types of its operands could decide a comparison, or it's not certain that they don't.
function mayBeDecided(
  node: CedarNode,
  source: string,
  requests: ReadonlyArray<CedarRequest>,
): boolean {
  const comparison = comparisonOf(node, source);
  if (comparison === undefined || !["==", "!=", "in"].includes(comparison.operator)) {
    return false;
  }
  const left = unwrapped(comparison.left);
  const right = unwrapped(comparison.right);
  if (left === null || right === null || (literals.has(left.name) && literals.has(right.name))) {
    return true;
  }
  const isSame = variables.has(left.name) && left.name === right.name;
  // The server knows the action of a request and its groups, but looks at them only for in.
  if (isSame || (left.name === "action" && comparison.operator === "in")) {
    return true;
  }
  const leftTypes = operandTypes(left, source, requests);
  const rightTypes = operandTypes(right, source, requests);
  if (leftTypes === undefined || rightTypes === undefined) {
    return ![left, right].some((operand) => hasMissingMember(operand, source, requests));
  }
  if (leftTypes.length === 0 && rightTypes.length === 0) {
    return false;
  }
  const reachable = comparison.operator === "in" ? leftTypes.flatMap(typeWithParents) : leftTypes;
  return !rightTypes.some((type) => reachable.includes(type));
}

// Whether an operand reads a member that some possible request lacks. The server looks at the operands before
// the comparison, so it rejects the member instead of deciding the comparison.
function hasMissingMember(
  operand: CedarNode | null,
  source: string,
  requests: ReadonlyArray<CedarRequest>,
): boolean {
  const node = unwrapped(operand);
  if (node?.name === "Set") {
    return node
      .getChildren("Expression")
      .some((element) => hasMissingMember(element, source, requests));
  }
  const name = node?.name === "MemberExpression" ? memberName(node, source) : undefined;
  if (!node || name === undefined || membersOf(node.firstChild, source, requests).has(name)) {
    return false;
  }
  return (
    expressionTypes(node.firstChild, source, requests) !== undefined ||
    hasMissingMember(node.firstChild, source, requests)
  );
}

// The types of an expression, or of the elements of a set.
function operandTypes(
  node: CedarNode,
  source: string,
  requests: ReadonlyArray<CedarRequest>,
): Array<string> | undefined {
  if (node.name !== "Set") {
    return expressionTypes(node, source, requests);
  }
  const types = node
    .getChildren("Expression")
    .map((element) => expressionTypes(element, source, requests));
  return types.includes(undefined) ? undefined : types.flatMap((all) => all ?? []);
}
