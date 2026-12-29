import { ensureSyntaxTree, syntaxTree } from "@codemirror/language";
import { EditorSelection } from "@uiw/react-codemirror";

import type { ChangeSpec, EditorState, StateCommand, TransactionSpec } from "@uiw/react-codemirror";

type Tree = ReturnType<typeof syntaxTree>;
type SyntaxNode = Tree["topNode"];
type Range = { from: number; to: number };

// The names of the nodes, in the tree of @lezer/markdown.
type Format = "StrongEmphasis" | "Emphasis";

const markers = { StrongEmphasis: "**", Emphasis: "*" };

// The most milliseconds that the parser takes for the text up to the selection.
const parseTimeout = 200;

// The blocks whose text has no formats.
const literalBlocks = new Set([
  "FencedCode",
  "CodeBlock",
  "HTMLBlock",
  "CommentBlock",
  "ProcessingInstructionBlock",
  "LinkReference",
]);

// What a format can't include: these, and the markers of the other blocks.
const boundaries = new Set([
  ...literalBlocks,
  "HeaderMark",
  "ListMark",
  "QuoteMark",
  "TaskMarker",
  "TableDelimiter",
  "HorizontalRule",
]);

// The blocks whose text has formats and links.
const textBlocks = new Set([
  "Paragraph",
  "Task",
  "TableCell",
  "ATXHeading1",
  "ATXHeading2",
  "ATXHeading3",
  "ATXHeading4",
  "ATXHeading5",
  "ATXHeading6",
  "SetextHeading1",
  "SetextHeading2",
]);

// What a link's text can't include: another link, and the markers of its block.
const notInLinks = new Set([
  "Link",
  "Autolink",
  "URL",
  "Image",
  "HeaderMark",
  "QuoteMark",
  "TaskMarker",
]);

// The formats whose markers go around those of another one.
const formats = new Set(["StrongEmphasis", "Emphasis", "Strikethrough"]);

// What a format can only include as a whole, since markers in it would be text or break it.
const indivisible = new Set([
  "InlineCode",
  "Image",
  "URL",
  "Autolink",
  "HTMLTag",
  "Comment",
  "Escape",
  "Entity",
]);
const inline = new Set([...formats, ...indivisible, "Link"]);

// Where a * isn't the marker of a format that the tree doesn't have, but has a meaning already.
const literal = new Set([...literalBlocks, ...indivisible, "EmphasisMark", "ListMark"]);

// What Markdown takes for a letter or for punctuation, by which it tells whether a marker is one.
const letter = /[^\s\p{P}\p{S}]/u;
const punctuation = /[\p{P}\p{S}]/u;

// A command that makes the selection bold (StrongEmphasis) or italic (Emphasis), and takes it back if all of
// it is already, also where that started or ends outside of it. Without a selection, it writes the markers
// around the caret; inside a formatted text, it takes the format back, but right before the closing
// marker it goes past it, and first puts it where Markdown takes it for one.
export function toggleMarkdownFormat(format: Format): StateCommand {
  return ({ state, dispatch }) => {
    if (state.readOnly) {
      return false;
    }
    const { main } = state.selection;
    const tree = treeUpTo(state, main.to);
    if (main.empty) {
      const { changes, caret } = toggleAtCaret(state, tree, main.head, format);
      dispatch(
        state.update({ changes, selection: { anchor: caret }, scrollIntoView: true, userEvent }),
      );
      return true;
    }

    const { changes, selected } = toggleRanges(state, tree, main, format);
    dispatch(state.update({ ...changeAround(state, changes, selected), userEvent }));
    return true;
  };
}

// A command that makes the selected text a link to the URL. It doesn't apply where Markdown can't have one,
// as in code, around another link or around more than one paragraph.
export function linkSelection(url: string): StateCommand {
  return ({ state, dispatch }) => {
    const { main } = state.selection;
    const text = state.sliceDoc(main.from, main.to);
    if (state.readOnly || text.trim() === "") {
      return false;
    }
    const range = {
      from: main.from + text.length - text.trimStart().length,
      to: main.to - text.length + text.trimEnd().length,
    };
    const tree = treeUpTo(state, main.to);
    const block = ancestors(tree.resolveInner(range.from, 1)).find(({ name }) =>
      textBlocks.has(name),
    );
    const isLinkable = (node: SyntaxNode) =>
      node.to <= range.from ||
      node.from >= range.to ||
      (!notInLinks.has(node.name) && (!inline.has(node.name) || !crosses(range, node)));
    // After a !, it would be an image.
    const isAfterBang = charAt(state, range.from, -1) === "!";
    if (!block || block.to < range.to || isAfterBang || !nodesIn(tree, range).every(isLinkable)) {
      return false;
    }

    const changes = [
      { from: range.from, insert: "[" },
      { from: range.to, insert: `](${url})` },
    ];
    dispatch(state.update({ ...changeAround(state, changes, range), userEvent: "input.paste" }));
    return true;
  };
}

function treeUpTo(state: EditorState, position: number): Tree {
  return ensureSyntaxTree(state, position, parseTimeout) ?? syntaxTree(state);
}

// The changes, which put markers around the selected text: they stay outside the selection.
function changeAround(
  state: EditorState,
  specs: Array<ChangeSpec>,
  selected: Range,
): TransactionSpec {
  const { main } = state.selection;
  const changes = state.changes(specs);
  const from = changes.mapPos(selected.from, 1);
  const to = Math.max(from, changes.mapPos(selected.to, -1));
  const [anchor, head] = main.anchor <= main.head ? [from, to] : [to, from];
  return { changes, selection: EditorSelection.single(anchor, head), scrollIntoView: true };
}

// Undo joins what the user types, but not this, with the typing right before it.
const userEvent = "input";

function toggleAtCaret(
  state: EditorState,
  tree: Tree,
  caret: number,
  format: Format,
): { changes: Array<ChangeSpec>; caret: number } {
  const around = ancestors(tree.resolveInner(caret, -1)).filter(
    ({ from, to }) => from < caret && to > caret,
  );
  if (around.some(({ name }) => literalBlocks.has(name) || indivisible.has(name))) {
    return { changes: [], caret };
  }

  const formatted = around.find(({ name }) => name === format);
  if (formatted) {
    const [open, close] = marksOf(formatted);
    if (close.from === caret) {
      return { changes: [], caret: close.to };
    }
    const changes = [open, close];
    return { changes, caret: state.changes(changes).mapPos(caret) };
  }

  const marker = markers[format];
  const open = openMarkerBefore(state, tree, caret, format);
  if (open) {
    // Both markers are text so far, since there's nothing between them, or something that they can't be
    // next to, as the space that the user typed last.
    const written = { from: open.to, to: caret };
    const close = { from: caret, to: caret + marker.length };
    const changes = state.changes([
      open,
      close,
      ...formattableRanges(state, tree, written).flatMap((range) =>
        addMarkers(tree, fitMarkers(state, tree, range, format), format),
      ),
    ]);
    return { changes: [changes], caret: changes.mapPos(close.to, 1) };
  }
  return { changes: [{ from: caret, insert: marker + marker }], caret: caret + marker.length };
}

// The opening marker before the caret, in the same block, that belongs to a closing one right after it, but
// that Markdown takes both for text.
function openMarkerBefore(
  state: EditorState,
  tree: Tree,
  caret: number,
  format: Format,
): Range | undefined {
  const block = ancestors(tree.resolveInner(caret, -1)).find(({ name }) => textBlocks.has(name));
  const start = block?.from ?? state.doc.lineAt(caret).from;
  for (let at = caret; at > start; at--) {
    const isInMarker = at < caret && countLiteral(state, tree, at, 1) > 0;
    if (!isInMarker && hasLiteralMarkers(state, tree, { from: at, to: caret }, format)) {
      return { from: at - markers[format].length, to: at };
    }
  }
  return undefined;
}

// Whether the markers of the format are directly around the range, but Markdown takes them for text: ** is
// bold, * italic and *** both.
function hasLiteralMarkers(state: EditorState, tree: Tree, range: Range, format: Format): boolean {
  const count = Math.min(
    countLiteral(state, tree, range.from, -1),
    countLiteral(state, tree, range.to, 1),
  );
  return format === "StrongEmphasis" ? count >= 2 : count % 2 === 1;
}

// How many * are next to the position, on the side, that aren't a marker in the tree.
function countLiteral(state: EditorState, tree: Tree, position: number, side: -1 | 1): number {
  let count = 0;
  for (let at = position; charAt(state, at, side) === "*"; at += side) {
    if (literal.has(tree.resolveInner(at, side).name)) {
      break;
    }
    count++;
  }
  return count;
}

// The character next to the position, on the side, or nothing at the end of the text.
function charAt(state: EditorState, position: number, side: -1 | 1): string {
  return side === 1
    ? state.sliceDoc(position, position + 1)
    : state.sliceDoc(Math.max(0, position - 1), position);
}

// The changes for the selection, and what of it they format, up to the whitespace around that.
function toggleRanges(
  state: EditorState,
  tree: Tree,
  selection: Range,
  format: Format,
): { changes: Array<ChangeSpec>; selected: Range } {
  const { length } = markers[format];
  const ranges = formattableRanges(state, tree, selection);
  const marks = ranges.map((range) => {
    const formatted = ancestors(tree.resolveInner(range.from, 1)).find(
      (node) => node.name === format && node.from <= range.from && node.to >= range.to,
    );
    if (formatted) {
      return marksOf(formatted);
    }
    return hasLiteralMarkers(state, tree, range, format)
      ? [
          { from: range.from - length, to: range.from },
          { from: range.to, to: range.to + length },
        ]
      : undefined;
  });

  if (marks.every((ofRange) => ofRange !== undefined)) {
    // Several lines can be in one formatted text.
    const unique = new Map(marks.flat().map((mark) => [mark.from, mark]));
    return { changes: Array.from(unique.values()), selected: selection };
  }

  const fitted = ranges.map((range, index) =>
    marks[index] ? range : fitMarkers(state, tree, range, format),
  );
  const [first, last] = [fitted.at(0), fitted.at(-1)];
  return {
    changes: merge(fitted.filter((_, index) => !marks[index])).flatMap((range) =>
      addMarkers(tree, range, format),
    ),
    // Without the punctuation that a marker had to leave out, so that the command takes the format back.
    selected: {
      from: first && first.from > (ranges.at(0)?.from ?? 0) ? first.from : selection.from,
      to: last && last.to < (ranges.at(-1)?.to ?? 0) ? last.to : selection.to,
    },
  };
}

// The changes that put the markers around the range. Its parts that have the format already lose their own.
function addMarkers(tree: Tree, range: Range, format: Format): Array<ChangeSpec> {
  const marker = markers[format];
  return [
    { from: range.from, insert: marker },
    ...nodesIn(tree, range)
      .filter((node) => node.name === format && node.from >= range.from && node.to <= range.to)
      .flatMap(marksOf),
    { from: range.to, insert: marker },
  ];
}

// The range as Markdown can format it: with the whole of each element that it crosses, and with its ends
// where a marker is one. Between a letter and punctuation, a marker is text, as in config**.json**, so it
// goes behind the punctuation. Where that isn't possible, the range gets the rest of the word instead.
function fitMarkers(state: EditorState, tree: Tree, range: Range, format: Format): Range {
  const grown = grow(tree, range, format);
  // The side is where the range is.
  const isMarker = (position: number, side: -1 | 1) => {
    const inside = charAt(state, beyondMarkers(state, position, side), side);
    const back = side === 1 ? -1 : 1;
    const outside = charAt(state, beyondMarkers(state, position, back), back);
    return /\S/.test(inside) && !(punctuation.test(inside) && letter.test(outside));
  };

  let { from, to } = grown;
  while (from < to && !isMarker(from, 1)) {
    from++;
  }
  while (from < to && !isMarker(to, -1)) {
    to--;
  }
  const inner = grow(tree, { from, to }, format);
  if (from < to && inner.from === from && inner.to === to) {
    return inner;
  }

  ({ from, to } = grown);
  if (!isMarker(from, 1)) {
    from = beyondMarkers(state, from, -1);
    while (letter.test(charAt(state, from, -1))) {
      from--;
    }
  }
  if (!isMarker(to, -1)) {
    to = beyondMarkers(state, to, 1);
    while (letter.test(charAt(state, to, 1))) {
      to++;
    }
  }
  return grow(tree, { from, to }, format);
}

// The position past the * next to it, on the side: Markdown takes several of them for one marker.
function beyondMarkers(state: EditorState, position: number, side: -1 | 1): number {
  let at = position;
  while (charAt(state, at, side) === "*") {
    at += side;
  }
  return at;
}

// The parts of the selection that can have a format, one for each line, without the whitespace around them:
// next to it, Markdown takes a marker for text.
function formattableRanges(state: EditorState, tree: Tree, selection: Range): Array<Range> {
  const parts: Array<Range> = [];
  let start = selection.from;
  for (const node of nodesIn(tree, selection)) {
    if (boundaries.has(node.name)) {
      parts.push({ from: start, to: node.from });
      start = Math.max(start, node.to);
    }
  }
  parts.push({ from: start, to: selection.to });

  return parts.flatMap(({ from, to }) =>
    from >= to
      ? []
      : Array.from(state.sliceDoc(from, to).matchAll(/\S(?:.*\S)?/g), ({ 0: text, index }) =>
          withoutMarks(tree, { from: from + index, to: from + index + text.length }),
        ),
  );
}

// What's inside the markers, where the range is a whole formatted text: the markers of another format go
// inside them too.
function withoutMarks(tree: Tree, range: Range): Range {
  const node = ancestors(tree.resolveInner(range.from, 1)).find(
    ({ name, from, to }) => formats.has(name) && from === range.from && to === range.to,
  );
  if (!node) {
    return range;
  }
  const [open, close] = marksOf(node);
  return withoutMarks(tree, { from: open.to, to: close.from });
}

// The range with the whole of each element that it crosses, such as a link, since the markers would break it,
// and of each text next to it that has the format already.
function grow(tree: Tree, range: Range, format: Format): Range {
  for (const node of nodesIn(tree, range)) {
    const { parent } = node;
    const isTarget = node.name === "URL" && (parent?.name === "Link" || parent?.name === "Image");
    const element = isTarget ? parent : node;
    const { name, from, to } = element;
    const isBesideRange = to === range.from || from === range.to;
    if (inline.has(name) && crosses(range, element) && !(isBesideRange && name !== format)) {
      return grow(tree, { from: Math.min(from, range.from), to: Math.max(to, range.to) }, format);
    }
  }
  return range;
}

// Whether the range has only a part of an inline element, so that markers around it would break that: neither
// all of it, nor only what's between its own markers.
function crosses(range: Range, node: SyntaxNode): boolean {
  if (node.from >= range.from && node.to <= range.to) {
    return false;
  }
  if (indivisible.has(node.name)) {
    return true;
  }
  // Of a link, the first two are around its text.
  const [open, close] = node.name === "Link" ? node.getChildren("LinkMark") : marksOf(node);
  return open.to > range.from || close.from < range.to;
}

function merge(ranges: Array<Range>): Array<Range> {
  const merged: Array<Range> = [];
  for (const range of ranges) {
    const last = merged.at(-1);
    if (last && range.from <= last.to) {
      last.from = Math.min(last.from, range.from);
      last.to = Math.max(last.to, range.to);
    } else {
      merged.push({ ...range });
    }
  }
  return merged;
}

// The nodes that the range has a part of or touches, in the order of the text.
function nodesIn(tree: Tree, { from, to }: Range): Array<SyntaxNode> {
  const nodes: Array<SyntaxNode> = [];
  tree.iterate({
    from,
    to,
    enter: ({ node }) => {
      nodes.push(node);
    },
  });
  return nodes;
}

function ancestors(node: SyntaxNode): Array<SyntaxNode> {
  return node.parent ? [node, ...ancestors(node.parent)] : [node];
}

// The opening and the closing marker of a formatted text, which always has both.
function marksOf({ firstChild, lastChild }: SyntaxNode): Array<Range> {
  return [firstChild, lastChild].flatMap((mark) =>
    mark ? [{ from: mark.from, to: mark.to }] : [],
  );
}
