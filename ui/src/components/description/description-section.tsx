import IconPencil from "@tabler/icons-react/icons/IconPencil";
import { useEffect, useId, useRef, useState } from "react";

import { EditorButton } from "@/components/editor-button/editor-button.tsx";
import { Markdown } from "@/components/markdown/markdown.tsx";
import { Button } from "@/components/ui/button";
import { InlineEditError } from "@/components/ui/inline-edit";
import { onDemand } from "@/lib/on-demand.ts";
import { m } from "@/paraglide/messages.js";

import type { MarkdownEditor } from "@/components/markdown/markdown-editor.tsx";
import type { CodeEditorHandle } from "@/components/ui/code-editor";
import type { z } from "zod/v4";

import styles from "@/components/description/description-section.module.css";

// CodeMirror is large, and most visits only read the description.
const markdownEditor = onDemand(async () => import("@/components/markdown/markdown-editor.tsx"));

type DescriptionSectionProps = {
  // The object's description, as the API holds it: empty when it has none.
  description: string;
  // The rules of a description of this kind of object, whose messages show under the editor.
  schema: z.ZodType<string>;
  // Whether the actor may change the description: without it, there's no Edit button.
  canEdit?: boolean;
  // Saves the changed description, as useSaveRepositoryDescription does for a repository. It
  // rejects with InlineEditError to show its message under the field; any other rejection is the
  // caller's to report, as with a toast. Either way the editor keeps the draft.
  onSave?: (description: string) => Promise<void>;
};

// The fewest lines of the editor, and those that it grows to before it scrolls.
const minLines = 4;
const maxLines = 20;

// An object's description on its details page, as a repository's or a signing key's, under a
// section heading: the text rendered as Markdown, or a note where it's empty.
//
// Where the actor may change it, Edit swaps the text for the MarkdownEditor with Save and Cancel, once the
// editor has loaded: Cancel discards the draft, Save checks it (schema) and saves it through onSave. A failed
// save keeps the draft and the edit mode, so that nothing the user wrote is lost.
export function DescriptionSection({
  description,
  schema,
  canEdit = false,
  onSave,
}: DescriptionSectionProps) {
  const headingId = useId();
  // The editor, once Edit has loaded it.
  const [Editor, setEditor] = useState<typeof MarkdownEditor>();
  // The description that the user is writing, or undefined outside the edit mode.
  const [draft, setDraft] = useState<string>();
  const [error, setError] = useState<string>();
  const [isSaving, setSaving] = useState(false);
  // The edit mode ends too once the actor may no longer change the description, as after a denied
  // save.
  const isEditing = canEdit && Editor !== undefined && draft !== undefined;

  // The focus follows the mode: to the editor on Edit, back to Edit once the mode ends.
  const editButton = useRef<HTMLButtonElement>(null);
  const editor = useRef<CodeEditorHandle>(null);
  const wasEditing = useRef(isEditing);
  useEffect(() => {
    if (isEditing === wasEditing.current) {
      return;
    }
    wasEditing.current = isEditing;
    (isEditing ? editor : editButton).current?.focus();
  }, [isEditing]);

  const close = () => {
    setDraft(undefined);
    setError(undefined);
  };

  const save = async () => {
    if (draft === undefined) {
      return;
    }
    const checked = schema.safeParse(draft);
    if (!checked.success) {
      setError(checked.error.issues[0]?.message);
      return;
    }
    // Nothing changed, so there's nothing to send.
    if (draft === description || onSave === undefined) {
      close();
      return;
    }
    setSaving(true);
    try {
      await onSave(draft);
      close();
    } catch (failure) {
      if (failure instanceof InlineEditError) {
        setError(failure.message);
      }
    } finally {
      setSaving(false);
    }
  };

  return (
    <section className={styles.section} aria-labelledby={headingId}>
      <div className={styles.header}>
        <h2 id={headingId} className={styles.heading}>
          {m.description()}
        </h2>
        {canEdit && !isEditing && (
          <EditorButton
            ref={editButton}
            editor={markdownEditor}
            variant="secondary"
            size="sm"
            icon={IconPencil}
            onPress={(module) => {
              setEditor(() => module.MarkdownEditor);
              setDraft(description);
            }}
          >
            {m.descriptionEdit()}
          </EditorButton>
        )}
      </div>
      {isEditing ? (
        <>
          <Editor
            ref={editor}
            label={m.description()}
            isLabelHidden
            value={draft}
            onChange={(value) => {
              setDraft(value);
              setError(undefined);
            }}
            isInvalid={error !== undefined}
            errorMessage={error}
            isReadOnly={isSaving}
            minLines={minLines}
            maxLines={maxLines}
          />
          <div className={styles.actions}>
            <Button variant="secondary" isDisabled={isSaving} onPress={close}>
              {m.cancel()}
            </Button>
            <Button isPending={isSaving} onPress={() => void save()}>
              {m.descriptionSave()}
            </Button>
          </div>
        </>
      ) : description === "" ? (
        <p className={styles.empty}>{m.descriptionEmpty()}</p>
      ) : (
        <Markdown text={description} />
      )}
    </section>
  );
}
