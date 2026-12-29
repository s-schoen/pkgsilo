import type { Nodes, Root } from "mdast";

// The most levels of the syntax tree. A list takes two for each of its own levels, so that's more than a
// text for people needs, and far less than what crashes a browser: Chromium's tab dies while it lays out some
// 1,000 lists or 2,000 quotes in each other.
const maxDepth = 100;

// A plugin of remark that throws for a text nested too deeply, such as one that starts with 3,000 ">", before
// it becomes elements. It goes first: it doesn't recurse, as the others do. Markdown shows such a text as it is.
export function remarkLimitDepth() {
  return (tree: Root) => {
    let level: Array<Nodes> = [tree];
    for (let depth = 0; level.length > 0; depth++) {
      if (depth > maxDepth) {
        throw new Error("The Markdown is nested too deeply.");
      }
      level = level.flatMap((node): Array<Nodes> => ("children" in node ? node.children : []));
    }
  };
}
