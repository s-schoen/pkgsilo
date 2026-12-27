import { acceptCompletion, autocompletion, completionKeymap } from "@codemirror/autocomplete";
import { Prec, keymap } from "@uiw/react-codemirror";

import type { Completion } from "@codemirror/autocomplete";
import type { IconNode } from "@tabler/icons-react";
import type { EditorView } from "@uiw/react-codemirror";

import styles from "@/components/ui/code-editor/code-editor.module.css";

// A suggestion of a language.
export type CodeEditorCompletion = Completion & {
  // Shows its kind: the __iconNode of an icon's module. One without an icon keeps the indent.
  icon?: IconNode;
  // Opens the list again once it's picked, for what comes next.
  opensNext?: boolean;
};

// Suggestions while typing and on Ctrl+Space, from the `autocomplete` in the data of the language. Enter
// and Tab pick one, Escape closes the list. code-editor-theme.ts styles the list.
export const codeEditorCompletion = [
  autocompletion({
    // Replaced by the keys below.
    defaultKeymap: false,
    icons: false,
    addToOptions: [{ render: renderIcon, position: 20 }],
    activateOnCompletion: (completion: CodeEditorCompletion) => completion.opensNext === true,
  }),
  Prec.highest(
    keymap.of(
      [...completionKeymap, { key: "Tab", run: acceptWithTab }].map((binding) => ({
        ...binding,
        // A key that the list takes isn't the page's too: Escape would close a dialog around the editor.
        stopPropagation: true,
      })),
    ),
  ),
];

// Without a list, Tab moves the focus on, as in every field. CodeMirror takes no key in the first moment
// after the list opened, nor while it updates: Tab does nothing then, instead of leaving the editor.
function acceptWithTab(view: EditorView): boolean {
  return acceptCompletion(view) || view.dom.querySelector(".cm-tooltip-autocomplete") !== null;
}

// CodeMirror takes DOM nodes, not React elements.
function renderIcon({ icon }: CodeEditorCompletion): Node {
  const slot = document.createElement("div");
  slot.className = styles.completionIcon;
  slot.setAttribute("aria-hidden", "true");
  if (icon !== undefined) {
    slot.append(svg("svg", { viewBox: "0 0 24 24" }, icon));
  }
  return slot;
}

function svg(name: string, attributes: Record<string, string>, children: IconNode = []) {
  const element = document.createElementNS("http://www.w3.org/2000/svg", name);
  for (const [attribute, value] of Object.entries(attributes)) {
    // Only React's list needs it.
    if (attribute !== "key") {
      element.setAttribute(attribute, value);
    }
  }
  element.append(...children.map(([child, childAttributes]) => svg(child, childAttributes)));
  return element;
}
