import { completionStatus, pickedCompletion, startCompletion } from "@codemirror/autocomplete";
import { ensureSyntaxTree } from "@codemirror/language";
import { __iconNode as boltIcon } from "@tabler/icons-react/icons/IconBolt";
import { __iconNode as deviceIcon } from "@tabler/icons-react/icons/IconDeviceDesktop";
import { __iconNode as keyIcon } from "@tabler/icons-react/icons/IconKey";
import { __iconNode as lockIcon } from "@tabler/icons-react/icons/IconLock";
import { __iconNode as packageIcon } from "@tabler/icons-react/icons/IconPackage";
import { __iconNode as packagesIcon } from "@tabler/icons-react/icons/IconPackages";
import { __iconNode as shieldLockIcon } from "@tabler/icons-react/icons/IconShieldLock";
import { __iconNode as signatureIcon } from "@tabler/icons-react/icons/IconSignature";
import { __iconNode as stackIcon } from "@tabler/icons-react/icons/IconStack2";
import { __iconNode as userQuestionIcon } from "@tabler/icons-react/icons/IconUserQuestion";
import { __iconNode as usersIcon } from "@tabler/icons-react/icons/IconUsers";
import { __iconNode as usersGroupIcon } from "@tabler/icons-react/icons/IconUsersGroup";
import { ViewPlugin } from "@uiw/react-codemirror";

import { cedarActionInfo } from "@/features/policies/components/cedar-action-info.ts";
import { cedarObjectInfo } from "@/features/policies/components/cedar-object-info.ts";
import {
  cedarDistributionsData,
  cedarObjectsData,
} from "@/features/policies/components/cedar-objects-data.ts";
import { expectationAt } from "@/features/policies/utils/cedar-expectation.ts";
import { cedarSuggestions, opensByItself } from "@/features/policies/utils/cedar-suggestions.ts";

import type { CodeEditorCompletion } from "@/components/ui/code-editor";
import type { CedarExpectation } from "@/features/policies/utils/cedar-expectation.ts";
import type {
  CedarSuggestion,
  CedarSuggestionData,
} from "@/features/policies/utils/cedar-suggestions.ts";
import type { CompletionContext, CompletionResult } from "@codemirror/autocomplete";
import type { EditorState, ViewUpdate } from "@uiw/react-codemirror";

// The icons of the entity types: those of the navigation (app-navigation.tsx) for a type with a page.
// The unit test fails for a type of the schema without one.
export const entityTypeIcons = new Map([
  ["Action", boltIcon],
  ["Anonymous", userQuestionIcon],
  ["APIKey", keyIcon],
  ["Group", usersGroupIcon],
  ["Identity", usersIcon],
  ["Package", packageIcon],
  ["Password", lockIcon],
  ["Policy", shieldLockIcon],
  ["Repository", packagesIcon],
  ["Session", deviceIcon],
  ["SigningKey", signatureIcon],
]);

// The longest that a keystroke waits for the parser, in milliseconds.
const parseTimeout = 100;

// Suggests what fits at the caret, for the language data of Cedar.
export function cedarCompletions(
  context: CompletionContext,
): CompletionResult | null | Promise<CompletionResult | null> {
  const { state, pos, explicit, view } = context;
  const expectation = expectationIn(state, pos);
  if (
    expectation === undefined ||
    !(explicit || opensByItself(expectation, state.doc.toString(), pos))
  ) {
    return null;
  }
  if (expectation.kind === "distribution") {
    return distributionCompletions(context, expectation);
  }
  const objects = cedarObjectsData.read(state);
  if (expectation.kind === "entity" && expectation.types.some((type) => !objects.has(type))) {
    view?.plugin(cedarLateCompletions)?.wait();
  }
  return completionResult(context, expectation, { objects });
}

function expectationIn(state: EditorState, position: number): CedarExpectation | undefined {
  // The rest of a statement counts too, so the tree has to reach the end.
  const tree = ensureSyntaxTree(state, state.doc.length, parseTimeout);
  return tree === null ? undefined : expectationAt(tree, state.doc.toString(), position);
}

function completionResult(
  { state, pos }: CompletionContext,
  expectation: CedarExpectation,
  data: CedarSuggestionData,
): CompletionResult | null {
  const found = cedarSuggestions(expectation, state.doc.toString(), pos, data);
  if (found === undefined) {
    return null;
  }
  const { from, validFor, suggestions } = found;
  return {
    from,
    validFor,
    // For suggestions that the next key may change, which keeps the list open meanwhile.
    update: (_result, _from, _to, context) => {
      const updated = cedarCompletions(context);
      return updated instanceof Promise ? null : updated;
    },
    options: suggestions.map(completion),
  };
}

// The distributions of all repositories that the statement names, which load on the first request.
async function distributionCompletions(
  context: CompletionContext,
  expectation: Extract<CedarExpectation, { kind: "distribution" }>,
): Promise<CompletionResult | null> {
  const load = cedarDistributionsData.read(context.state);
  const lists = await Promise.all(expectation.repositories.map(load));
  const distributions = [...new Set(lists.flatMap((names) => names ?? []))];
  return completionResult(context, expectation, { distributions });
}

// Opens the list again once the objects have loaded that it lacked, if the caret is still there and the
// user hasn't closed the list. For the extensions of Cedar.
export const cedarLateCompletions = ViewPlugin.define((view) => {
  let isWaiting = false;

  // Whether the objects that have just loaded fit at the caret.
  function hasNewObjects({ startState, state }: ViewUpdate): boolean {
    const before = cedarObjectsData.read(startState);
    const now = cedarObjectsData.read(state);
    if (before === now) {
      return false;
    }
    const expectation = expectationIn(state, state.selection.main.head);
    return (
      expectation?.kind === "entity" &&
      expectation.types.some((type) => now.has(type) && !before.has(type))
    );
  }

  return {
    wait: () => {
      isWaiting = true;
    },
    update: (update: ViewUpdate) => {
      const status = completionStatus(update.state);
      const isClosed = completionStatus(update.startState) === "active" && status === null;
      if (update.docChanged || update.selectionSet || isClosed || !view.hasFocus) {
        isWaiting = false;
      }
      if ((isWaiting || status !== null) && hasNewObjects(update)) {
        // No update may start another one.
        queueMicrotask(() => {
          startCompletion(view);
        });
      }
    },
  };
});

function completion(suggestion: CedarSuggestion, index: number): CodeEditorCompletion {
  const { label, matchedText, detail, text, caret, replacesAfter, opensNext } = suggestion;
  return {
    // What CodeMirror matches the typing with, which it shows unless there's a displayLabel.
    label: matchedText ?? label,
    displayLabel: matchedText === undefined ? undefined : label,
    detail,
    // Keeps the order of the suggestions that match the typing equally well.
    sortText: String(index).padStart(6, "0"),
    icon: icon(suggestion),
    opensNext,
    info: info(suggestion),
    apply: (view, picked, from, to) => {
      view.dispatch({
        changes: { from, to: to + replacesAfter, insert: text },
        selection: { anchor: from + caret },
        scrollIntoView: true,
        userEvent: "input.complete",
        annotations: pickedCompletion.of(picked),
      });
    },
  };
}

function info({ kind, label, object }: CedarSuggestion): (() => HTMLElement | null) | undefined {
  if (object !== undefined) {
    return () => cedarObjectInfo(object.type, object);
  }
  return kind === "action" || kind === "actionGroup" ? () => cedarActionInfo(label) : undefined;
}

function icon({ kind, label, object }: CedarSuggestion) {
  switch (kind) {
    case "action":
      return boltIcon;
    case "actionGroup":
      return stackIcon;
    case "entityType":
      return entityTypeIcons.get(label);
    case "object":
      return object && entityTypeIcons.get(object.type);
    default:
      return undefined;
  }
}
