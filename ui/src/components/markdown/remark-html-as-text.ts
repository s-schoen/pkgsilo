import type { Nodes, Root } from "mdast";

// The nodes whose children are text and its formatting, not blocks.
const inlineParents = new Set<Nodes["type"]>([
  "paragraph",
  "heading",
  "tableCell",
  "emphasis",
  "strong",
  "delete",
  "link",
  "linkReference",
]);

function showHtmlAsText(parent: Nodes) {
  if (!("children" in parent)) {
    return;
  }
  const inline = inlineParents.has(parent.type);
  const children = parent.children as Array<Nodes>;
  children.forEach((child, index) => {
    if (child.type === "html") {
      const text = { type: "text" as const, value: child.value };
      children[index] = inline ? text : { type: "paragraph", children: [text] };
    } else {
      showHtmlAsText(child);
    }
  });
}

// A plugin of remark that turns raw HTML, comments included, into plain text: a paragraph where it's a block
// of its own. react-markdown shows HTML as text too, but a block of it without a paragraph and without its
// line breaks. Before remark-breaks, which then keeps those.
export function remarkHtmlAsText() {
  return (tree: Root) => {
    showHtmlAsText(tree);
  };
}
