import { EditorSelection, EditorState } from "@uiw/react-codemirror";
import { expect, it } from "vitest";

import { markdownLanguage } from "@/components/markdown/markdown-extensions.ts";
import { toggleMarkdownFormat } from "@/components/markdown/markdown-format.ts";

// Runs the command on a text whose selection is between « and », or whose caret is at ¦, and gives the text
// with the selection it has then.
function toggle(format: "StrongEmphasis" | "Emphasis", marked: string): string {
  const from = marked.search(/[«¦]/);
  const to = marked.includes("«") ? marked.indexOf("»") - 1 : from;
  let state = EditorState.create({
    doc: marked.replaceAll(/[«»¦]/g, ""),
    selection: EditorSelection.single(from, to),
    extensions: markdownLanguage,
  });
  toggleMarkdownFormat(format)({
    state,
    dispatch: (transaction) => {
      ({ state } = transaction);
    },
  });
  const { main } = state.selection;
  const text = (start: number, end?: number) => state.sliceDoc(start, end);
  return main.empty
    ? `${text(0, main.head)}¦${text(main.head)}`
    : `${text(0, main.from)}«${text(main.from, main.to)}»${text(main.to)}`;
}

it.each([
  ["a word", "a «word» here", "a **«word»** here"],
  ["the whole text", "«word»", "**«word»**"],
  ["a part of a word", "f«o»o", "f**«o»**o"],
  ["an italic text", "*«word»*", "***«word»***"],
  ["an italic text with its markers", "«*word*»", "«***word***»"],
  ["an item without its marker", "«- item»", "«- **item»**"],
  ["a task", "«- [ ] task»", "«- [ ] **task»**"],
  ["a heading", "«# Title»", "«# **Title»**"],
  ["the cells of a table", "«| a | b |»\n| - | - |", "«| **a** | **b** |»\n| - | - |"],
  ["a part of a link's text", "[a «link»](/x)", "[a **«link»**](/x)"],
])("makes %s bold and takes it back", (_, before, after) => {
  expect(toggle("StrongEmphasis", before)).toBe(after);
  expect(toggle("StrongEmphasis", after)).toBe(before);
});

it.each([
  ["leaves the whitespace around it out", "a« word »b", "a« **word** »b"],
  ["marks each line and paragraph", "«one\ntwo\n\nthree»", "**«one**\n**two**\n\n**three»**"],
  ["marks each item", "«- a\n- b»", "«- **a**\n- **b»**"],
  ["marks each line of a quote", "«> a\n> b»", "«> **a**\n> **b»**"],
  ["covers a part that is bold already", "«**a** b»", "**«a b»**"],
  ["joins the bold text next to it", "**a**«b»", "**a«b»**"],
  ["covers a link that it crosses", "a «b [c» d](/x)", "a **«b [c» d](/x)**"],
  ["covers the whole of inline code", "a `b «c» d` e", "a **`b «c» d`** e"],
  ["covers the link of a URL", "[a](/«x»)", "**[a](/«x»)**"],
  ["leaves a block of code alone", "```\n«code»\n```", "```\n«code»\n```"],
  ["leaves whitespace alone", "a« »b", "a« »b"],
])("%s", (_, before, after) => {
  expect(toggle("StrongEmphasis", before)).toBe(after);
});

it.each([
  ["with its markers selected", "«**word**»", "«word»"],
  ["for a part of it", "**a «word» here**", "a «word» here"],
  ["written with underscores", "__«word»__", "«word»"],
  ["over several lines", "**«one\ntwo»**", "«one\ntwo»"],
  ["and keeps the italic", "***«word»***", "*«word»*"],
])("takes bold back %s", (_, before, after) => {
  expect(toggle("StrongEmphasis", before)).toBe(after);
});

it("makes a text italic and takes it back", () => {
  expect(toggle("Emphasis", "a «word»")).toBe("a *«word»*");
  expect(toggle("Emphasis", "a *«word»*")).toBe("a «word»");
  expect(toggle("Emphasis", "**«word»**")).toBe("***«word»***");
  expect(toggle("Emphasis", "***«word»***")).toBe("**«word»**");
  expect(toggle("Emphasis", "_«word»_")).toBe("«word»");
});

it("puts the markers around the caret and takes them back", () => {
  expect(toggle("StrongEmphasis", "¦")).toBe("**¦**");
  expect(toggle("StrongEmphasis", "**¦**")).toBe("¦");
  expect(toggle("Emphasis", "a ¦ b")).toBe("a *¦* b");
  expect(toggle("Emphasis", "a *¦* b")).toBe("a ¦ b");
  expect(toggle("Emphasis", "**¦**")).toBe("***¦***");
  expect(toggle("StrongEmphasis", "***¦***")).toBe("*¦*");
  expect(toggle("StrongEmphasis", "`a¦b`")).toBe("`a¦b`");
});

it("takes the format around the caret back, but goes past the closing marker", () => {
  expect(toggle("StrongEmphasis", "**wo¦rd**")).toBe("wo¦rd");
  expect(toggle("StrongEmphasis", "**word¦**")).toBe("**word**¦");
});
