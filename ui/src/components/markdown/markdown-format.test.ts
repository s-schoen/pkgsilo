import { EditorSelection, EditorState } from "@uiw/react-codemirror";
import { expect, it } from "vitest";

import { markdownLanguage } from "@/components/markdown/markdown-extensions.ts";
import { linkSelection, toggleMarkdownFormat } from "@/components/markdown/markdown-format.ts";

import type { StateCommand } from "@uiw/react-codemirror";

// Runs the command on a text whose selection is between « and », or whose caret is at ¦, and gives the text
// with the selection it has then.
function run(command: StateCommand, marked: string): string {
  const from = marked.search(/[«¦]/);
  const to = marked.includes("«") ? marked.indexOf("»") - 1 : from;
  let state = EditorState.create({
    doc: marked.replaceAll(/[«»¦]/g, ""),
    selection: EditorSelection.single(from, to),
    extensions: markdownLanguage,
  });
  command({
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

function toggle(format: "StrongEmphasis" | "Emphasis", marked: string): string {
  return run(toggleMarkdownFormat(format), marked);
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
  ["a link from its start on", "see «[hand»book](/x) now", "see **«[hand»book](/x)** now"],
  ["a struck text from its start on", "«~~old» text~~", "**«~~old» text~~**"],
  ["a struck text up to its end", "~~old «text~~»", "**~~old «text~~»**"],
  ["punctuation between spaces", "a «(b)» c", "a **«(b)»** c"],
  ["punctuation in a word", "foo«.»bar", "**foo«.»bar**"],
  ["code in a word", "x«`code`»y", "**x«`code`»y**"],
  ["an escaped character from its middle on", "a \\«* b»", "a **\\«* b»**"],
  ["punctuation next to an italic text", "*foo*«.»bar", "***foo*«.»bar**"],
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
  ["leaves out punctuation after a letter", "config«.json» x", "config.**«json»** x"],
  ["leaves out punctuation before a letter", 'a «"hello"»s', 'a **«"hello»**"s'],
  ["leaves out punctuation at both ends", "foo«(bar)»s", "foo(**«bar»**)s"],
  ["leaves out punctuation with a space", "foo«. bar»", "foo. **«bar»**"],
])("%s", (_, before, after) => {
  expect(toggle("StrongEmphasis", before)).toBe(after);
});

it.each([
  ["with its markers selected", "«**word**»", "«word»"],
  ["for a part of it", "**a «word» here**", "a «word» here"],
  ["written with underscores", "__«word»__", "«word»"],
  ["over several lines", "**«one\ntwo»**", "«one\ntwo»"],
  ["and keeps the italic", "***«word»***", "*«word»*"],
  ["where its markers are text", "config**«.json»** x", "config«.json» x"],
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

it("ends the format after a space, which goes behind the closing marker", () => {
  expect(toggle("StrongEmphasis", "a **bold ¦**")).toBe("a **bold** ¦");
  expect(toggle("Emphasis", "a *it ¦*")).toBe("a *it* ¦");
  expect(toggle("StrongEmphasis", "**a *b* c  ¦** d")).toBe("**a *b* c**  ¦ d");
  expect(toggle("Emphasis", "**a *b ¦***")).toBe("**a *b* ¦**");
  expect(toggle("StrongEmphasis", "***both ¦***")).toBe("***both** ¦*");
  expect(toggle("Emphasis", "***both** ¦*")).toBe("***both*** ¦");
  expect(toggle("Emphasis", "***both ¦***")).toBe("***both* ¦**");
  expect(toggle("StrongEmphasis", "***both* ¦**")).toBe("***both*** ¦");
  expect(toggle("StrongEmphasis", "a ** ¦**")).toBe("a  ¦");
  expect(toggle("StrongEmphasis", "config**.json¦**")).toBe("config.**json**¦");
});

it("starts a format next to markers of another text", () => {
  expect(toggle("StrongEmphasis", "**a** ¦**b**")).toBe("**a** **¦****b**");
  expect(toggle("StrongEmphasis", "**a b ¦**c**")).toBe("**a b **¦****c**");
  expect(toggle("Emphasis", "**bold ¦**")).toBe("**bold *¦***");
  expect(toggle("StrongEmphasis", "`a ** b` ¦**")).toBe("`a ** b` **¦****");
});

// Every selection in texts with all kinds of elements next to each other.
it.each(["StrongEmphasis", "Emphasis"] as const)("writes only markers that make %s", (format) => {
  const texts = [
    'a (b) "c"d e.f, g!',
    "x[a b](/u)y `c`d ~~e f~~g",
    "ab*c d*e.f **g h**, i",
    "x.`a.b`.y ![i](/j).k",
  ];
  for (const text of texts) {
    for (let from = 0; from < text.length; from++) {
      for (let to = from + 1; to <= text.length; to++) {
        const marked = `${text.slice(0, from)}«${text.slice(from, to)}»${text.slice(to)}`;
        const toggled = toggle(format, marked);
        const once = toggled.replaceAll(/[«»]/g, "");
        const literalMarkers: Array<string> = [];
        markdownLanguage.parser.parse(once).iterate({
          enter: ({ name, from: start, to: end, node }) => {
            if (name === "Paragraph") {
              let rest = once.slice(start, end);
              node.cursor().iterate((mark) => {
                if (mark.name === "EmphasisMark") {
                  rest = `${rest.slice(0, mark.from)}${" ".repeat(mark.to - mark.from)}${rest.slice(mark.to)}`;
                }
              });
              literalMarkers.push(...(rest.match(/\*+/g) ?? []));
            }
          },
        });
        expect([marked, toggled, literalMarkers]).toEqual([marked, toggled, []]);
      }
    }
  }
});

const url = "https://new.example/b";

it.each([
  ["a word", "a «word»", `a [«word»](${url})`],
  ["a word without the whitespace around it", "a« word\n»", `a [«word»](${url})\n`],
  ["the lines of a paragraph", "«one\ntwo»", `[«one\ntwo»](${url})`],
  ["a formatted text", "«**a** `b`»", `[«**a** \`b\`»](${url})`],
  ["a part of a formatted text", "**a «b»**", `**a [«b»](${url})**`],
  ["a part of a heading", "# «Title»", `# [«Title»](${url})`],
  ["a part of an item", "- [ ] «task»", `- [ ] [«task»](${url})`],
  ["a cell", "| «a» |\n| - |", `| [«a»](${url}) |\n| - |`],
])("makes %s a link", (_, before, after) => {
  expect(run(linkSelection(url), before)).toBe(after);
});

it.each([
  ["without a selection", "a ¦b"],
  ["for whitespace", "a« »b"],
  ["in a block of code", "```\ncurl «https://old.example/a» -O\n```"],
  ["in an indented block of code", "    a «b» c"],
  ["in inline code", "`curl «a» -O`"],
  ["for a part of inline code", "«a `b» c`"],
  ["for several paragraphs", "«one\n\ntwo»"],
  ["for several items", "«- a\n- b»"],
  ["for a part of two items", "- «a\n- b»"],
  ["for a heading and its text", "# «a\nb»"],
  ["for a heading with its marker", "«# a»"],
  ["for several cells", "| «a | b» |\n| - | - |"],
  ["for a part of a formatted text and what's before it", "«a **b» c**"],
  ["for the lines of a quote", "> a«\n> b»"],
  ["in a link", "[a «b» c](/x)"],
  ["for a text with a link", "«a [b](/x) c»"],
  ["for a URL", "«https://old.example/a»"],
  ["for a part of an escaped character", "a\\«*b»"],
  ["after an exclamation mark, which would make it an image", "a!«b»"],
])("makes no link %s", (_, marked) => {
  expect(run(linkSelection(url), marked)).toBe(marked);
});
