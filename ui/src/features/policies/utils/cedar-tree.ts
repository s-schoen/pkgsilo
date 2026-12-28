import { cedarEntityTypes } from "@/features/policies/utils/cedar-schema.ts";

import type { LRParser } from "@lezer/lr";

// Reading the syntax tree of cedar.grammar. The parser recovers from mistakes, so any child of a node
// may be missing, or an error node.

// The types of @lezer/common, which is only a dependency of the parser.
export type CedarTree = ReturnType<LRParser["parse"]>;
export type CedarNode = CedarTree["topNode"];

export type CedarVariable = "principal" | "action" | "resource";

export function nodeText(node: CedarNode, source: string): string {
  // The parser may count the space before a mistake to a name.
  return source.slice(node.from, node.to).trim();
}

// Whether a node is a comment. The tree has one between any two other nodes, wherever it's written.
export function isComment({ name }: { name: string }): boolean {
  return name === "LineComment" || name === "BlockComment";
}

// The sibling after a node, without the comments between them.
export function nodeAfter(node: CedarNode): CedarNode | null {
  let next = node.nextSibling;
  while (next !== null && isComment(next)) {
    next = next.nextSibling;
  }
  return next;
}

// The children of a node, without the comments.
export function childNodes(node: CedarNode): Array<CedarNode> {
  const children: Array<CedarNode> = [];
  for (let child = node.firstChild; child !== null; child = child.nextSibling) {
    if (!isComment(child)) {
      children.push(child);
    }
  }
  return children;
}

// The nodes of a kind in a node, at any depth, itself included.
export function descendants(node: CedarNode, ...names: Array<string>): Array<CedarNode> {
  const found: Array<CedarNode> = [];
  node.cursor().iterate((current) => {
    if (names.includes(current.name)) {
      found.push(current.node);
    }
  });
  return found;
}

// Whether a string has its closing quote.
export function isClosedString(node: CedarNode, source: string): boolean {
  return /^"(?:[^\\"]|\\.)*"$/.test(source.slice(node.from, node.to));
}

// The value of a string. It's undefined for one that isn't closed, and for one with an escape, which
// nothing in the schema needs.
export function stringValue(node: CedarNode, source: string): string | undefined {
  const text = source.slice(node.from, node.to);
  return isClosedString(node, source) && !text.includes("\\") ? text.slice(1, -1) : undefined;
}

// The entity type that a node names directly, with its namespace: that of an entity, or the one after is.
export function typeName(node: CedarNode, source: string): string | undefined {
  const names = node.getChildren("TypeName").map((name) => nodeText(name, source));
  return names.length === 0 ? undefined : names.join("::");
}

export type CedarEntity = { type: string; id: string };

// The entity that an Entity node writes, or undefined while it's unfinished.
export function finishedEntity(node: CedarNode | null, source: string): CedarEntity | undefined {
  if (node?.name !== "Entity") {
    return undefined;
  }
  const type = typeName(node, source);
  const string = node.getChild("String");
  const id = string === null ? undefined : stringValue(string, source);
  return type === undefined || id === undefined ? undefined : { type, id };
}

// The finished entity that a position is in, with its range. At its edges, the side says whether the
// position belongs to what's after it (1) or before it (-1).
export function entityAt(
  tree: CedarTree,
  source: string,
  position: number,
  side: -1 | 1,
): { entity: CedarEntity; from: number; to: number } | undefined {
  let node: CedarNode | null = tree.resolveInner(position, side);
  while (node !== null && node.name !== "Entity") {
    node = node.parent;
  }
  const entity = finishedEntity(node, source);
  return node === null || entity === undefined
    ? undefined
    : { entity, from: node.from, to: node.to };
}

// Takes the parentheses off an expression.
export function unwrapped(node: CedarNode | null): CedarNode | null {
  let inner = node;
  while (inner?.name === "Parenthesized") {
    inner = inner.getChild("Expression");
  }
  return inner;
}

export type CedarComparison = {
  operator: string;
  operatorNode: CedarNode;
  left: CedarNode | null;
  right: CedarNode | null;
};

// The operands of a comparison or an in, those of `is … in` included.
export function comparisonOf(node: CedarNode, source: string): CedarComparison | undefined {
  if (node.name !== "BinaryExpression" && node.name !== "IsExpression") {
    return undefined;
  }
  const operatorNode = node.getChild("CompareOp") ?? node.getChild("in");
  if (operatorNode === null) {
    return undefined;
  }
  return {
    operator: nodeText(operatorNode, source),
    operatorNode,
    left: node.firstChild,
    right: nodeAfter(operatorNode),
  };
}

// The set and the argument of `[…].contains(…)`.
export function containsCall(
  node: CedarNode | null,
  source: string,
): { set: CedarNode; argument: CedarNode | null } | undefined {
  const name = node?.name === "MethodCall" ? node.getChild("MethodName") : null;
  const set = unwrapped(node?.firstChild ?? null);
  if (name === null || nodeText(name, source) !== "contains" || set?.name !== "Set") {
    return undefined;
  }
  return { set, argument: node?.getChild("Arguments")?.getChild("Expression") ?? null };
}

// The types that an entity of a type can be in: the type itself and its parents, at any depth.
export function typeWithParents(type: string): Array<string> {
  const parents = cedarEntityTypes.get(type)?.parents ?? [];
  // No type of the schema is its own parent.
  return [type, ...parents.filter((parent) => parent !== type).flatMap(typeWithParents)];
}
