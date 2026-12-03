import { SubmitButton } from "@/components/form/submit-button.tsx";
import { Button } from "@/components/ui/button";
import { m } from "@/paraglide/messages.js";

import styles from "@/components/form/page-actions.module.css";

// The actions of a form that holds a whole page (layout="page"), as a create page's, for its
// PageHeader: Cancel, which calls onCancel, as to go back to the list, and the submit button with
// submitLabel, side by side as one action, so that they don't wrap apart. Render it with
// <form.AppForm>…<PageHeader actions={[{ id: "form", element: <form.PageActions … /> }]} />.
export function PageActions({
  submitLabel,
  onCancel,
}: {
  submitLabel: string;
  onCancel: () => void;
}) {
  return (
    <div className={styles.actions}>
      <Button variant="secondary" onPress={onCancel}>
        {m.cancel()}
      </Button>
      <SubmitButton label={submitLabel} />
    </div>
  );
}
