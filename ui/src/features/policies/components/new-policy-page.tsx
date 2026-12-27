import IconTemplate from "@tabler/icons-react/icons/IconTemplate";
import { useNavigate } from "@tanstack/react-router";
import { useId, useRef, useState } from "react";
import { VisuallyHidden } from "react-aria-components/VisuallyHidden";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { Button } from "@/components/ui/button";
import { showToast } from "@/components/ui/toast";
import { cedarExtensions } from "@/features/policies/components/cedar-extensions.ts";
import { PolicyTemplateDialog } from "@/features/policies/components/policy-template-dialog.tsx";
import { useCreatePolicy } from "@/features/policies/hooks/use-create-policy.ts";
import { policyName } from "@/features/policies/utils/policy-name.ts";
import { createPolicySchema } from "@/features/policies/utils/policy-schema.ts";
import { textToAppend } from "@/features/policies/utils/policy-template-form.ts";
import { m } from "@/paraglide/messages.js";

import type { CodeEditorHandle } from "@/components/ui/code-editor";
import type { PolicyTemplateResult } from "@/features/policies/utils/policy-templates.ts";

import styles from "@/features/policies/components/new-policy-page.module.css";

// The lines that the source's editor starts with, and those that it grows to before it scrolls.
const minSourceLines = 12;
const maxSourceLines = 30;

// The page that creates a policy, at /policies/new: it looks as the policy's page will, with the
// name as the large title, always editing, and the Cedar source in an editor below it. "Use a
// template" above the editor opens the dialog that writes Cedar into it, below what's there, and
// suggests a name if there's none yet.
// Create, or Enter in the name, submits; a taken name shows on the name's field, a source that the
// API rejects shows the API's reason on the source's, and any other failure keeps the input after
// its toast. Once created, the policy's page replaces this one.
export function NewPolicyPage() {
  const navigate = useNavigate();
  const sourceHeadingId = useId();
  const create = useCreatePolicy();
  const form = useAppForm({
    defaultValues: { name: "", source: "" },
    validators: { onChange: createPolicySchema },
    onSubmit: async ({ value, formApi }) => {
      const result = await create(value);
      // The field's next valid change clears its error.
      if (result.status === "name-taken") {
        formApi.setErrorMap({
          onSubmit: { fields: { name: m.policyNameTaken() } },
        });
        return;
      }
      if (result.status === "invalid-source") {
        formApi.setErrorMap({
          onSubmit: { fields: { source: result.message } },
        });
        return;
      }
      if (result.status === "created") {
        showToast({
          title: m.policyCreated({ name: policyName(result.policy) }),
          variant: "success",
        });
        await navigate({
          to: "/policies/$id",
          params: { id: result.policy.id },
          replace: true,
        });
      }
    },
  });

  const [isTemplateOpen, setTemplateOpen] = useState(false);
  const editor = useRef<CodeEditorHandle>(null);
  const insert = (policy: PolicyTemplateResult) => {
    const source = form.getFieldValue("source");
    const added = textToAppend(source, policy.source);
    // Through the editor, so that undo takes the insert back. Without one, its code hasn't loaded yet.
    if (editor.current) {
      editor.current.append(added);
      editor.current.focus();
    } else {
      form.setFieldValue("source", source + added);
    }
    if (form.getFieldValue("name") === "") {
      form.setFieldValue("name", policy.name);
    }
  };

  return (
    <form.AppForm>
      <form.Form layout="page">
        <PageHeader
          breadcrumbs={[{ label: m.policies(), href: "/policies" }, { label: m.policyNew() }]}
          actions={[
            {
              id: "form",
              element: (
                <form.PageActions
                  submitLabel={m.policyCreate()}
                  onCancel={() => {
                    void navigate({ to: "/policies" });
                  }}
                />
              ),
            },
          ]}
        />
        <DetailLayout
          title={
            <>
              {/* The page's <h1>, for a screen reader's list of headings: the title field shows the name. */}
              <VisuallyHidden elementType="h1">{m.policyNew()}</VisuallyHidden>
              <form.AppField name="name">
                {(field) => (
                  <field.TextField
                    label={m.policyName()}
                    placeholder={m.policyName()}
                    variant="title"
                    isLabelHidden
                  />
                )}
              </form.AppField>
            </>
          }
        >
          <section className={styles.section} aria-labelledby={sourceHeadingId}>
            <div className={styles.header}>
              <h2 id={sourceHeadingId} className={styles.heading}>
                {m.policySource()}
              </h2>
              <Button
                variant="secondary"
                size="sm"
                icon={IconTemplate}
                onPress={() => {
                  setTemplateOpen(true);
                }}
              >
                {m.policyTemplateUse()}
              </Button>
            </div>
            <form.AppField name="source">
              {(field) => (
                <field.CodeEditor
                  ref={editor}
                  label={m.policySource()}
                  isLabelHidden
                  extensions={cedarExtensions}
                  minLines={minSourceLines}
                  maxLines={maxSourceLines}
                />
              )}
            </form.AppField>
          </section>
        </DetailLayout>
      </form.Form>
      <PolicyTemplateDialog
        isOpen={isTemplateOpen}
        onOpenChange={setTemplateOpen}
        onInsert={insert}
      />
    </form.AppForm>
  );
}
