import {
  markdownExtensions,
  markdownReadOnlyExtensions,
} from "@/components/markdown/markdown-extensions.ts";
import { CodeEditor } from "@/components/ui/code-editor";
import { m } from "@/paraglide/messages.js";

import type { ComponentProps } from "react";

type MarkdownEditorProps = Omit<
  ComponentProps<typeof CodeEditor>,
  "mode" | "extensions" | "data" | "description"
>;

// The CodeEditor for a text in Markdown, as a description: it highlights the syntax, continues lists and
// quotes, and makes the selection bold with Ctrl+B, italic with Ctrl+I, or a link when a URL is pasted. A
// hint below tells that it takes Markdown. In a form of useAppForm, use the MarkdownEditor of
// @/components/form/markdown-editor.tsx, which binds it to the field.
export function MarkdownEditor(props: MarkdownEditorProps) {
  return (
    <CodeEditor
      {...props}
      mode="prose"
      description={m.markdownEditorHint()}
      extensions={props.isReadOnly ? markdownReadOnlyExtensions : markdownExtensions}
    />
  );
}
