import { cedarObjectName } from "@/features/policies/utils/cedar-objects.ts";

import type {
  CedarEntityPart,
  CedarExpectation,
} from "@/features/policies/utils/cedar-expectation.ts";
import type { CedarObject, CedarObjects } from "@/features/policies/utils/cedar-objects.ts";

export type CedarSuggestion = {
  kind:
    | "keyword"
    | "entityType"
    | "object"
    | "action"
    | "actionGroup"
    | "member"
    | "method"
    | "distribution";
  // What the list shows, and what the typing is matched with, unless there's a matchedText.
  label: string;
  // Another text that the typing fits better: the username or the id of an object.
  matchedText?: string;
  // The object that it writes, with its entity type.
  object?: CedarObject & { type: string };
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
  // The list stays right while this text matches. Without it, each key may change the suggestions.
  validFor?: RegExp;
  suggestions: ReadonlyArray<CedarSuggestion>;
};

// What the suggestions need from outside the source.
export type CedarSuggestionData = {
  objects?: CedarObjects;
  // The names of the distributions, where one is expected.
  distributions?: ReadonlyArray<string>;
};

const skeletonStart = " (\n  principal";
const skeletonEnd = ",\n  action,\n  resource\n);";

// Neither matches an empty text: once all of the typing is deleted, opensByItself decides again.
const word = /^\w+$/;
// The id of an action may be typed without its quotes: `action == repository:pull`.
const actionWord = /^[\w:]+$/;
const insideString = /^[^"\\\n]*$/;

// The suggestions for what's expected at a position, in their order, or undefined if there are none.
export function cedarSuggestions(
  expectation: CedarExpectation,
  source: string,
  position: number,
  data: CedarSuggestionData = {},
): CedarSuggestions | undefined {
  const { from, to } = expectation;
  const typed = source.slice(from, position);
  const suggestions = suggestionsFor(expectation, source.slice(to), typed, data).map(
    (suggestion) => ({
      ...suggestion,
      replacesAfter: suggestion.replacesAfter + to - position,
    }),
  );
  if (suggestions.length === 0) {
    return undefined;
  }
  return {
    from,
    validFor: validFor(expectation),
    suggestions,
  };
}

function validFor(expectation: CedarExpectation): RegExp | undefined {
  switch (expectation.kind) {
    case "entity":
      // The typing decides which text of an object it's matched with.
      return undefined;
    case "action":
      return expectation.part === "id" ? insideString : actionWord;
    case "distribution":
      return insideString;
    default:
      return word;
  }
}

// Where something has to follow on the same line: in a string, after a dot or ::, and a space after an
// operator.
const beforeOperand = /(?:"|\.|::|(?:[=!]=|\b(?:in|is|has)) +)$/;

// Whether the list opens while typing, not only on request. Before anything is typed, it only does where
// nobody goes on to the next line: Enter would pick the first suggestion instead, such as an action
// after the [ of a list.
export function opensByItself(
  { from }: CedarExpectation,
  source: string,
  position: number,
): boolean {
  return from < position || beforeOperand.test(source.slice(0, position));
}

// The suggestions, with replacesAfter counted from the end of what's written. `rest` is the source from
// there on: what's there already isn't written again.
function suggestionsFor(
  expectation: CedarExpectation,
  rest: string,
  typed: string,
  { objects = new Map(), distributions = [] }: CedarSuggestionData,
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
      return [
        ...(expectation.part === "entity"
          ? expectation.types.map((type) => entityOf(type, rest))
          : []),
        ...expectation.types.flatMap((type) =>
          objectsOf(type, objects).map((object) =>
            objectSuggestion(type, object, expectation.part, rest, typed),
          ),
        ),
      ];
    case "distribution":
      return distributions.map((name) =>
        suggest("distribution", name, writeId("", "id", name, rest)),
      );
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

const byName = new Intl.Collator(undefined, { numeric: true });

// The objects of a type by the name that they show by, with those that show their id last.
function objectsOf(type: string, objects: CedarObjects): ReadonlyArray<CedarObject> {
  // It's the only one of its type, and no list has it.
  if (type === "Anonymous") {
    return [{ id: "anonymous" }];
  }
  return [...(objects.get(type)?.values() ?? [])].toSorted((a, b) => {
    const [nameOfA, nameOfB] = [cedarObjectName(a), cedarObjectName(b)];
    return (
      Number(nameOfA === undefined) - Number(nameOfB === undefined) ||
      byName.compare(nameOfA ?? a.id, nameOfB ?? b.id)
    );
  });
}

function objectSuggestion(
  type: string,
  object: CedarObject,
  part: CedarEntityPart,
  rest: string,
  typed: string,
): CedarSuggestion {
  const { id, username } = object;
  const label = cedarObjectName(object) ?? id;
  const matchedText = textMatching(typed, label, username, id);
  return suggest("object", label, {
    ...writeId(type, part, id, rest),
    detail: username === undefined || username === label ? type : username,
    matchedText: matchedText === label ? undefined : matchedText,
    object: { ...object, type },
  });
}

// Which text of an object the typing is matched with: one that starts with it, else one that has it. An id
// counts only from its start, since any few digits are somewhere in one.
function textMatching(typed: string, label: string, username: string | undefined, id: string) {
  const folded = typed.toLowerCase();
  const names = username === undefined ? [label] : [label, username];
  return (
    [...names, id].find((text) => text.toLowerCase().startsWith(folded)) ??
    names.find((text) => text.toLowerCase().includes(folded)) ??
    label
  );
}

// Writes the id of an entity, with what's missing around it, over what's left of the one that's there.
function writeId(
  type: string,
  part: CedarEntityPart,
  id: string,
  rest: string,
): Pick<CedarSuggestion, "text" | "caret" | "replacesAfter"> {
  const written = {
    entity: /^\s*::(?:\s*"[^"\n]*")?/,
    quotedId: /^\s*"[^"\n]*"/,
    id: /^"/,
  }[part].exec(rest);
  const start = { entity: `${type}::"`, quotedId: '"', id: "" }[part];
  const text = `${start}${id}"`;
  return { text, caret: text.length, replacesAfter: written?.[0].length ?? 0 };
}

function actionSuggestions(
  { part, actions, groups }: Extract<CedarExpectation, { kind: "action" }>,
  rest: string,
): Array<CedarSuggestion> {
  const write = (kind: CedarSuggestion["kind"], id: string) =>
    suggest(kind, id, writeId("Action", part, id, rest));

  const isOnField = (id: string) => id.split(":").length > 2;
  const suggestions = [
    ...groups.map((id) => write("actionGroup", id)),
    ...actions.filter((id) => !isOnField(id)).map((id) => write("action", id)),
    ...actions.filter(isOnField).map((id) => write("action", id)),
  ];
  // For whoever types the type first.
  if (part === "entity" && suggestions.length > 0 && !/^\s*::/.test(rest)) {
    suggestions.push(entityOf("Action", rest));
  }
  return suggestions;
}
