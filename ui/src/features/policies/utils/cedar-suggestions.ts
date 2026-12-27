import { expectationAt } from "@/features/policies/utils/cedar-expectation.ts";

import type { CedarExpectation } from "@/features/policies/utils/cedar-expectation.ts";
import type { CedarTree } from "@/features/policies/utils/cedar-tree.ts";

export type CedarSuggestion = {
  kind: "keyword" | "entityType" | "action" | "actionGroup" | "member" | "method";
  // What the list shows, and what the typing is matched with.
  label: string;
  // Dimmed beside the label.
  detail?: string;
  // What it writes, and where the caret goes in it.
  text: string;
  caret: number;
  // How many characters after the position it replaces, besides what's written before it.
  replacesAfter: number;
  // Whether what comes next has suggestions of its own.
  opensNext: boolean;
};

export type CedarSuggestions = {
  // Where the text starts that the typing is matched with.
  from: number;
  // The list stays right while this text matches.
  validFor: RegExp;
  // Whether the list opens while typing, not only on request.
  opensByItself: boolean;
  suggestions: ReadonlyArray<CedarSuggestion>;
};

const skeletonStart = " (\n  principal";
const skeletonEnd = ",\n  action,\n  resource\n);";

const word = /^\w*$/;
// The id of an action may be typed without its quotes: `action == repository:pull`.
const actionWord = /^[\w:]*$/;
const insideString = /^[^"\\\n]*$/;

// The suggestions at a position, in their order, or undefined if there are none. The tree has to reach
// the end of the statement.
export function cedarSuggestions(
  tree: CedarTree,
  source: string,
  position: number,
): CedarSuggestions | undefined {
  const expectation = expectationAt(tree, source, position);
  if (expectation === undefined) {
    return undefined;
  }
  const { from, to } = expectation;
  const suggestions = suggestionsFor(expectation, source.slice(to)).map((suggestion) => ({
    ...suggestion,
    replacesAfter: suggestion.replacesAfter + to - position,
  }));
  if (suggestions.length === 0) {
    return undefined;
  }
  const isIdOfAction = expectation.kind === "action" && expectation.part === "id";
  const isAction = expectation.kind === "action";
  return {
    from,
    validFor: isIdOfAction ? insideString : isAction ? actionWord : word,
    opensByItself: opensByItself(expectation, source, position),
    suggestions,
  };
}

function opensByItself({ kind, from }: CedarExpectation, source: string, position: number) {
  if (from < position) {
    return true;
  }
  // A statement may end here, and Enter goes on to the next line. And after ==, a space comes first.
  return kind !== "effect" && kind !== "condition" && source[position - 1] !== "=";
}

// The suggestions, with replacesAfter counted from the end of what's written. `rest` is the source from
// there on: what's there already isn't written again.
function suggestionsFor(
  expectation: CedarExpectation,
  rest: string,
): ReadonlyArray<CedarSuggestion> {
  switch (expectation.kind) {
    case "effect":
      return ["permit", "forbid"].map((effect) =>
        /^\s*\(/.test(rest)
          ? suggest("keyword", effect)
          : suggest("keyword", effect, {
              text: effect + skeletonStart + skeletonEnd,
              caret: (effect + skeletonStart).length,
            }),
      );
    case "condition":
      return ["when", "unless"].map((keyword) =>
        /^\s*\{/.test(rest)
          ? suggest("keyword", keyword)
          : suggest("keyword", keyword, {
              text: `${keyword} {  }`,
              caret: `${keyword} { `.length,
            }),
      );
    case "scopeOperator":
      return expectation.operators.map((operator) =>
        suggest("keyword", operator, {
          text: `${operator} `,
          replacesAfter: rest.startsWith(" ") ? 1 : 0,
          opensNext: true,
        }),
      );
    case "entity":
      return expectation.part === "entity"
        ? expectation.types.map((type) => entityOf(type, rest))
        : [];
    case "action":
      return actionSuggestions(expectation, rest);
    case "entityType":
      return expectation.types.map((type) => suggest("entityType", type));
    case "member":
      return [...expectation.members].map(([name, type]) =>
        suggest("member", name, { detail: type }),
      );
    case "setMethod":
      return ["contains", "containsAll", "containsAny", "isEmpty"].map((method) => {
        if (/^\s*\(/.test(rest)) {
          return suggest("method", method);
        }
        const text = `${method}()`;
        return suggest("method", method, {
          text,
          caret: method === "isEmpty" ? text.length : text.length - 1,
        });
      });
    default:
      return [];
  }
}

// By default, a suggestion writes its label and puts the caret after it.
function suggest(
  kind: CedarSuggestion["kind"],
  label: string,
  { text = label, ...others }: Partial<CedarSuggestion> = {},
): CedarSuggestion {
  return { kind, label, text, caret: text.length, replacesAfter: 0, opensNext: false, ...others };
}

// An entity of a type, with the caret where its id goes.
function entityOf(type: string, rest: string): CedarSuggestion {
  if (/^\s*::/.test(rest)) {
    return suggest("entityType", type);
  }
  const text = `${type}::""`;
  return suggest("entityType", type, { text, caret: text.length - 1, opensNext: true });
}

function actionSuggestions(
  { part, actions, groups }: Extract<CedarExpectation, { kind: "action" }>,
  rest: string,
): Array<CedarSuggestion> {
  // What's left of the action that's there already.
  const written = {
    entity: /^\s*::(?:\s*"[^"\n]*")?/,
    quotedId: /^\s*"[^"\n]*"/,
    id: /^"/,
  }[part].exec(rest);
  const replacesAfter = written?.[0].length ?? 0;
  const start = { entity: 'Action::"', quotedId: '"', id: "" }[part];
  const write = (kind: CedarSuggestion["kind"], id: string) =>
    suggest(kind, id, { text: `${start}${id}"`, replacesAfter });

  const isOnField = (id: string) => id.split(":").length > 2;
  const suggestions = [
    ...groups.map((id) => write("actionGroup", id)),
    ...actions.filter((id) => !isOnField(id)).map((id) => write("action", id)),
    ...actions.filter(isOnField).map((id) => write("action", id)),
  ];
  // For whoever types the type first.
  if (part === "entity" && suggestions.length > 0 && written === null) {
    suggestions.push(entityOf("Action", rest));
  }
  return suggestions;
}
