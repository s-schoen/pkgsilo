import IconPencil from "@tabler/icons-react/icons/IconPencil";
import { useEffect, useId, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { InlineEditError } from "@/components/ui/inline-edit";
import { TextArea } from "@/components/ui/text-field";
import { repositoryDescriptionSchema } from "@/features/repositories/utils/repository-schema.ts";
import { m } from "@/paraglide/messages.js";

import styles from "@/features/repositories/components/repository-description.module.css";

type RepositoryDescriptionProps = {
  // The repository's description, as the API holds it: empty when it has none.
  description: string;
  // Whether the actor may change the description: without it, there's no Edit button.
  canEdit?: boolean;
  // Saves the changed description, as useSaveRepositoryDescription does. It rejects with
  // InlineEditError to show its message under the field; any other rejection is the caller's to
  // report, as with a toast. Either way the editor keeps the draft.
  onSave?: (description: string) => Promise<void>;
};

// The fewest and the most lines that the editor starts with; the user can drag it larger.
const minRows = 4;
const maxRows = 20;

// A repository's description on its page, under a section heading: the raw text, with its line
// breaks and indentation as written, since it may hold Markdown that the UI doesn't render yet; a
// note where it's empty.
//
// Where the actor may change it, Edit swaps the text for a plain text area with Save and Cancel:
// Cancel discards the draft, Save checks it (repositoryDescriptionSchema) and saves it through
// onSave. A failed save keeps the draft and the edit mode, so that nothing the user wrote is lost.
export function RepositoryDescription({
  description,
  canEdit = false,
  onSave,
}: RepositoryDescriptionProps) {
  const headingId = useId();
  // The description that the user is writing, or undefined outside the edit mode.
  const [draft, setDraft] = useState<string>();
  const [error, setError] = useState<string>();
  const [isSaving, setSaving] = useState(false);
  // The edit mode ends too once the actor may no longer change the description, as after a denied
  // save.
  const isEditing = canEdit && draft !== undefined;

  // The focus follows the mode: to the text area on Edit, back to Edit once the mode ends.
  const editButton = useRef<HTMLButtonElement>(null);
  const textArea = useRef<HTMLTextAreaElement>(null);
  const wasEditing = useRef(isEditing);
  useEffect(() => {
    if (isEditing === wasEditing.current) {
      return;
    }
    wasEditing.current = isEditing;
    (isEditing ? textArea : editButton).current?.focus();
  }, [isEditing]);

  const close = () => {
    setDraft(undefined);
    setError(undefined);
  };

  const save = async () => {
    if (draft === undefined) {
      return;
    }
    const checked = repositoryDescriptionSchema.safeParse(draft);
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
          {m.repositoryDescription()}
        </h2>
        {canEdit && !isEditing && (
          <Button
            ref={editButton}
            variant="secondary"
            size="sm"
            icon={IconPencil}
            onPress={() => {
              setDraft(description);
            }}
          >
            {m.repositoryDescriptionEdit()}
          </Button>
        )}
      </div>
      {isEditing ? (
        <>
          <TextArea
            ref={textArea}
            label={m.repositoryDescription()}
            isLabelHidden
            rows={Math.min(Math.max(description.split("\n").length + 1, minRows), maxRows)}
            value={draft}
            onChange={(value) => {
              setDraft(value);
              setError(undefined);
            }}
            isInvalid={error !== undefined}
            errorMessage={error}
            isReadOnly={isSaving}
          />
          <div className={styles.actions}>
            <Button variant="secondary" isDisabled={isSaving} onPress={close}>
              {m.cancel()}
            </Button>
            <Button isPending={isSaving} onPress={() => void save()}>
              {m.repositoryDescriptionSave()}
            </Button>
          </div>
        </>
      ) : description === "" ? (
        <p className={styles.empty}>{m.repositoryDescriptionEmpty()}</p>
      ) : (
        <p className={styles.text}>{description}</p>
      )}
    </section>
  );
}
