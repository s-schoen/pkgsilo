import { ensureSyntaxTree, syntaxTree } from "@codemirror/language";
import { EditorSelection } from "@uiw/react-codemirror";

import type { ChangeSpec, EditorState, StateCommand } from "@uiw/react-codemirror";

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

// The formats whose markers go around those of another one.
const formats = new Set(["StrongEmphasis", "Emphasis", "Strikethrough"]);

// What a format can only include as a whole, since markers in it would be text or break it.
const indivisible = new Set(["InlineCode", "Image", "URL", "Autolink", "HTMLTag", "Comment"]);
const inline = new Set([...formats, ...indivisible, "Link"]);

// A command that makes the selection bold (StrongEmphasis) or italic (Emphasis), and takes it back if all of
// it is already, also where that started or ends outside of it. Without a selection, it writes the markers
// around the caret; inside a formatted text, it takes the format back, but right before the closing
// marker it goes past it.
export function toggleMarkdownFormat(format: Format): StateCommand {
  return ({ state, dispatch }) => {
    if (state.readOnly) {
      return false;
    }
    const { main } = state.selection;
    const tree = ensureSyntaxTree(state, main.to, parseTimeout) ?? syntaxTree(state);
    if (main.empty) {
      const { changes, caret } = toggleAtCaret(state, tree, main.head, format);
      dispatch(
        state.update({ changes, selection: { anchor: caret }, scrollIntoView: true, userEvent }),
      );
      return true;
    }

    const changes = state.changes(toggleRanges(state, tree, main, format));
    // The markers stay outside the selection.
    const from = changes.mapPos(main.from, 1);
    const to = Math.max(from, changes.mapPos(main.to, -1));
    const [anchor, head] = main.anchor <= main.head ? [from, to] : [to, from];
    dispatch(
      state.update({
        changes,
        selection: EditorSelection.single(anchor, head),
        scrollIntoView: true,
        userEvent,
      }),
    );
    return true;
  };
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
  if (hasEmptyFormat(state, tree, caret, format)) {
    return {
      changes: [{ from: caret - marker.length, to: caret + marker.length }],
      caret: caret - marker.length,
    };
  }
  return { changes: [{ from: caret, insert: marker + marker }], caret: caret + marker.length };
}

// Whether the caret is between the markers of the format with nothing in it yet, which Markdown takes for
// text: ** is bold, * italic and *** both.
function hasEmptyFormat(state: EditorState, tree: Tree, caret: number, format: Format): boolean {
  if (tree.resolveInner(caret, -1).name === "EmphasisMark") {
    return false;
  }
  const line = state.doc.lineAt(caret);
  const before = /\**$/.exec(line.text.slice(0, caret - line.from))?.[0].length ?? 0;
  const after = /^\**/.exec(line.text.slice(caret - line.from))?.[0].length ?? 0;
  const count = Math.min(before, after);
  return format === "StrongEmphasis" ? count >= 2 : count % 2 === 1;
}

function toggleRanges(
  state: EditorState,
  tree: Tree,
  selection: Range,
  format: Format,
): Array<ChangeSpec> {
  const ranges = formattableRanges(state, tree, selection).map((range) => ({
    range,
    formatted: ancestors(tree.resolveInner(range.from, 1)).find(
      (node) => node.name === format && node.from <= range.from && node.to >= range.to,
    ),
  }));

  if (ranges.every(({ formatted }) => formatted !== undefined)) {
    // Several lines can be in one of them.
    const nodes = new Map(ranges.map(({ formatted }) => [formatted?.from, formatted]));
    return Array.from(nodes.values()).flatMap((node) => (node ? marksOf(node) : []));
  }

  const marker = markers[format];
  return merge(
    ranges
      .filter(({ formatted }) => formatted === undefined)
      .map(({ range }) => grow(tree, range, format)),
  ).flatMap((range) => [
    { from: range.from, insert: marker },
    // Its parts that have the format already lose their own markers.
    ...nodesIn(tree, range)
      .filter((node) => node.name === format && node.from >= range.from && node.to <= range.to)
      .flatMap(marksOf),
    { from: range.to, insert: marker },
  ]);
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
    const { name, from, to } = isTarget ? parent : node;
    const isInRange = from >= range.from && to <= range.to;
    const isAroundRange = from <= range.from && to >= range.to;
    const isBesideRange = to === range.from || from === range.to;
    if (
      inline.has(name) &&
      !isInRange &&
      !(isAroundRange && !isTarget && !indivisible.has(name)) &&
      !(isBesideRange && name !== format)
    ) {
      return grow(tree, { from: Math.min(from, range.from), to: Math.max(to, range.to) }, format);
    }
  }
  return range;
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
