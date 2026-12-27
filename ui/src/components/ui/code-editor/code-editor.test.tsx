import { act, render, screen } from "@testing-library/react";
import { useLayoutEffect, useRef, useState } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { CodeEditor } from "@/components/ui/code-editor";
import { codeEditorText } from "@/test/code-editor.ts";

import type { CodeEditorHandle } from "@/components/ui/code-editor";
import type { RefObject } from "react";

// Holds the editor's value, as a form does. Once "a" is the value, "b" follows before the effects of
// that render run, as a key can that the user presses right then.
function QuickTyping({ editor }: { editor: RefObject<CodeEditorHandle | null> }) {
  const [value, setValue] = useState("");
  const isTyped = useRef(false);
  useLayoutEffect(() => {
    if (value === "a" && !isTyped.current) {
      isTyped.current = true;
      editor.current?.append("b");
    }
  }, [value, editor]);

  return (
    <>
      <CodeEditor ref={editor} label="Source" value={value} onChange={setValue} />
      <output>{value}</output>
    </>
  );
}

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
});

// The stories test the editor in a browser, but a story can't press a key between a render and its
// effects, or tell that nothing happens later.
it("keeps what the user types while the value before it renders", () => {
  const editor: RefObject<CodeEditorHandle | null> = { current: null };
  render(<QuickTyping editor={editor} />);

  act(() => editor.current?.append("a"));
  expect(screen.getByRole("status")).toHaveTextContent("ab");
  // CodeMirror's wrapper sets the value that it couldn't while the user typed 200 ms after that.
  act(() => {
    vi.advanceTimersByTime(1000);
  });

  expect(codeEditorText(screen.getByRole("textbox", { name: "Source" }))).toBe("ab");
  act(() => editor.current?.append("c"));
  expect(screen.getByRole("status")).toHaveTextContent("abc");
});
