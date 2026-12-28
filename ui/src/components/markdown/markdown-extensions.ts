import {
  commonmarkLanguage,
  deleteMarkupBackward,
  insertNewlineContinueMarkupCommand,
  pasteURLAsLink,
} from "@codemirror/lang-markdown";
import { Language, syntaxHighlighting } from "@codemirror/language";
import { tagHighlighter, tags } from "@lezer/highlight";
import { GFM } from "@lezer/markdown";
import { EditorState, EditorView, Prec, keymap } from "@uiw/react-codemirror";

import { toggleMarkdownFormat } from "@/components/markdown/markdown-format.ts";

import type { MarkdownParser } from "@lezer/markdown";

import styles from "@/components/markdown/markdown-extensions.module.css";

// GitHub Flavored Markdown as its spec defines it. The package's own markdown() would bundle HTML, CSS and
// JavaScript, and its markdownLanguage adds subscript, superscript and emoji codes. The data has to be
// that of the package's language, by which its commands recognize Markdown.
export const markdownLanguage = new Language(
  commonmarkLanguage.data,
  (commonmarkLanguage.parser as MarkdownParser).configure([GFM]),
  [],
  "markdown",
);

// Markdown for a CodeEditor that only shows the text: the language and its look.
export const markdownReadOnlyExtensions = [
  markdownLanguage,
  syntaxHighlighting(
    tagHighlighter([
      { tag: tags.heading, class: styles.heading },
      { tag: tags.strong, class: styles.strong },
      { tag: tags.emphasis, class: styles.emphasis },
      { tag: tags.strikethrough, class: styles.strikethrough },
      { tag: [tags.link, tags.url], class: styles.link },
      { tag: tags.monospace, class: styles.code },
      // The last two are a task's checkbox and a line across the page.
      {
        tag: [tags.processingInstruction, tags.atom, tags.contentSeparator],
        class: styles.marker,
      },
    ]),
  ),
];

// The package makes a link of every text that starts as a URL, even of a sentence that starts with one. This
// pastes a text with whitespace, which is no URL, in place of the selection, as usual.
const pasteTextAsUsual = Prec.high(
  EditorView.domEventHandlers({
    paste: (event, view) => {
      const text = event.clipboardData?.getData("text/plain") ?? "";
      if (view.state.selection.main.empty || !/^\S+\s/.test(text)) {
        return false;
      }
      view.dispatch(view.state.replaceSelection(view.state.toText(text)), {
        userEvent: "input.paste",
        scrollIntoView: true,
      });
      return true;
    },
  }),
);

// Markdown for a CodeEditor, as its extensions: the above, and the keys. The package's commands don't check
// whether the editor is read-only.
export const markdownExtensions = [
  ...markdownReadOnlyExtensions,
  pasteTextAsUsual,
  pasteURLAsLink,
  // Before the keys of every editor, which have Enter, Backspace and Ctrl+I too.
  Prec.high(
    keymap.of([
      // Without nonTightLists, Enter on an empty second item ends the list, as on any other.
      { key: "Enter", run: insertNewlineContinueMarkupCommand({ nonTightLists: false }) },
      { key: "Backspace", run: deleteMarkupBackward },
      { key: "Mod-b", run: toggleMarkdownFormat("StrongEmphasis"), preventDefault: true },
      { key: "Mod-i", run: toggleMarkdownFormat("Emphasis"), preventDefault: true },
    ]),
  ),
  // No keys for comments: the page would show <!-- --> as text.
  Prec.high(EditorState.languageData.of(() => [{ commentTokens: {} }])),
];
