import IconPencil from "@tabler/icons-react/icons/IconPencil";
import { useEffect, useId, useRef, useState } from "react";

import { Button } from "@/components/ui/button";
import { InlineEditError } from "@/components/ui/inline-edit";
import { TextArea } from "@/components/ui/text-field";
import { policySourceSchema } from "@/features/policies/utils/policy-schema.ts";
import { m } from "@/paraglide/messages.js";

import styles from "@/features/policies/components/policy-source.module.css";

type PolicySourceProps = {
  // The policy's Cedar source, as the API holds it.
  source: string;
  // Whether the actor may change the source: without it, there's no Edit button.
  canEdit?: boolean;
  // Saves the changed source, as useSavePolicyField does. It rejects with InlineEditError to show
  // its message under the field, such as the API's reason for an invalid policy; any other
  // rejection is the caller's to report, as with a toast. Either way the editor keeps the draft.
  onSave?: (source: string) => Promise<void>;
};

// The fewest and the most lines that the editor starts with; the user can drag it larger.
const minRows = 8;
const maxRows = 30;

// A policy's Cedar source on its page, under a section heading: read-only, in the monospace font,
// with its line breaks and indentation as written. A long line scrolls instead of wrapping, since
// Cedar's layout is the author's.
//
// Where the actor may change it, Edit swaps the block for a text area with Save and Cancel: Cancel
// discards the draft, Save checks it (policySourceSchema) and saves it through onSave. A failed
// save keeps the draft and the edit mode, so that nothing the user wrote is lost.
export function PolicySource({ source, canEdit = false, onSave }: PolicySourceProps) {
  const headingId = useId();
  // The source that the user is writing, or undefined outside the edit mode.
  const [draft, setDraft] = useState<string>();
  const [error, setError] = useState<string>();
  const [isSaving, setSaving] = useState(false);
  // The edit mode ends too once the actor may no longer change the source, as after a denied save.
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
    const checked = policySourceSchema.safeParse(draft);
    if (!checked.success) {
      setError(checked.error.issues[0]?.message);
      return;
    }
    // Nothing changed, so there's nothing to send.
    if (draft === source || onSave === undefined) {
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
          {m.policySource()}
        </h2>
        {canEdit && !isEditing && (
          <Button
            ref={editButton}
            variant="secondary"
            size="sm"
            icon={IconPencil}
            onPress={() => {
              setDraft(source);
            }}
          >
            {m.policySourceEdit()}
          </Button>
        )}
      </div>
      {isEditing ? (
        <>
          <TextArea
            ref={textArea}
            label={m.policySource()}
            isLabelHidden
            variant="code"
            rows={Math.min(Math.max(source.split("\n").length + 1, minRows), maxRows)}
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
              {m.policySourceSave()}
            </Button>
          </div>
        </>
      ) : (
        <>
          {/* The block scrolls, so the keyboard needs to reach it. */}
          {/* oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- a scrollable region must be focusable (axe: scrollable-region-focusable) */}
          <pre className={styles.source} tabIndex={0}>
            <code>{source}</code>
          </pre>
        </>
      )}
    </section>
  );
}
