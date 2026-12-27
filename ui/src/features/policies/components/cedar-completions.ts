import { pickedCompletion } from "@codemirror/autocomplete";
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

import { cedarActionInfo } from "@/features/policies/components/cedar-action-info.ts";
import { cedarSuggestions } from "@/features/policies/utils/cedar-suggestions.ts";

import type { CodeEditorCompletion } from "@/components/ui/code-editor";
import type { CedarSuggestion } from "@/features/policies/utils/cedar-suggestions.ts";
import type { CompletionContext, CompletionResult } from "@codemirror/autocomplete";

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
export function cedarCompletions({
  state,
  pos,
  explicit,
}: CompletionContext): CompletionResult | null {
  // The rest of a statement counts too, so the tree has to reach the end.
  const tree = ensureSyntaxTree(state, state.doc.length, parseTimeout);
  const found = tree && cedarSuggestions(tree, state.doc.toString(), pos);
  if (!found || !(explicit || found.opensByItself)) {
    return null;
  }
  const { from, validFor, suggestions } = found;
  return { from, validFor, options: suggestions.map(completion) };
}

function completion(suggestion: CedarSuggestion, index: number): CodeEditorCompletion {
  const { kind, label, detail, text, caret, replacesAfter, opensNext } = suggestion;
  const isAction = kind === "action" || kind === "actionGroup";
  return {
    label,
    detail,
    // Keeps the order of the suggestions that match the typing equally well.
    sortText: String(index).padStart(4, "0"),
    icon: icon(suggestion),
    opensNext,
    info: isAction ? () => cedarActionInfo(label) : undefined,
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

function icon({ kind, label }: CedarSuggestion) {
  switch (kind) {
    case "action":
      return boltIcon;
    case "actionGroup":
      return stackIcon;
    case "entityType":
      return entityTypeIcons.get(label);
    default:
      return undefined;
  }
}
