import { hoverTooltip } from "@uiw/react-codemirror";

import type { EditorState, EditorView, Extension, Rect } from "@uiw/react-codemirror";

// What the editor tells about a part of its text.
export type CodeEditorHoverInfo = {
  // The part: the tooltip stays while the pointer is on it.
  from: number;
  to: number;
  // CodeMirror takes a DOM node, not a React element.
  content: HTMLElement;
};

// Shows a tooltip about what the pointer rests on, also in a read-only editor. The function gets the
// position nearest to the pointer, and 1 if the pointer is after it, or -1 before it. A pointer on a hint
// of codeEditorHints is after the hint's position. code-editor-theme.ts styles the tooltip.
export function codeEditorHover(
  find: (state: EditorState, position: number, side: -1 | 1) => CodeEditorHoverInfo | undefined,
): Extension {
  return hoverTooltip(
    (view, position, side) => {
      const info = find(view.state, position, side);
      if (info === undefined) {
        return null;
      }
      const { from, to, content } = info;
      return {
        pos: from,
        end: to,
        above: true,
        create: () => {
          const dom = document.createElement("div");
          dom.setAttribute("role", "tooltip");
          dom.append(content);
          return { dom, getCoords: () => visibleStart(view, from, position) };
        },
      };
    },
    // The text that it's about may no longer be there. A click hides it too, as the library's tooltip.
    { hideOnChange: true },
  );
}

// Where a part of the text starts on the screen, or the edge of the text if it starts beyond it in a long
// line that has scrolled: CodeMirror hides a tooltip whose anchor is out of sight. The hovered position is
// always in sight.
function visibleStart(view: EditorView, from: number, hovered: number): Rect {
  const anchor = view.coordsAtPos(hovered, -1);
  const gutters = view.dom.querySelector(".cm-gutters");
  const edge = (gutters ?? view.scrollDOM).getBoundingClientRect();
  const textLeft = gutters === null ? edge.left : edge.right;
  const { top, bottom, left: hoveredLeft } = anchor ?? edge;
  const start = view.coordsAtPos(from)?.left ?? textLeft;
  const left = Math.min(hoveredLeft, Math.max(start, textLeft));
  return { top, bottom, left, right: left };
}
