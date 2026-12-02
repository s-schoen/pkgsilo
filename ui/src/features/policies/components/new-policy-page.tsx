import { useNavigate } from "@tanstack/react-router";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { Button } from "@/components/ui/button";
import { showToast } from "@/components/ui/toast";
import { useCreatePolicy } from "@/features/policies/hooks/use-create-policy.ts";
import { policyName } from "@/features/policies/utils/policy-name.ts";
import { createPolicySchema } from "@/features/policies/utils/policy-schema.ts";
import { m } from "@/paraglide/messages.js";

import styles from "@/features/policies/components/new-policy-page.module.css";

// The lines that the source's editor starts with; the user can drag it larger.
const sourceRows = 12;

// The page that creates a policy, at /policies/new: it looks as the policy's page will, with the
// name as the large title, always editing, and the Cedar source in a monospace text area below it.
// Create, or Enter in the name, submits; a taken name shows on the name's field, a source that the
// API rejects shows the API's reason on the source's, and any other failure keeps the input after
// its toast. Once created, the policy's page replaces this one.
export function NewPolicyPage() {
  const navigate = useNavigate();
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
          onSubmit: { fields: { source: result.detail } },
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

  return (
    <form.AppForm>
      <form.Form layout="page">
        <PageHeader
          breadcrumbs={[{ label: m.policies(), href: "/policies" }, { label: m.policyNew() }]}
          actions={[
            {
              // Cancel and Create stay side by side, as one action: they don't wrap apart.
              id: "form",
              element: (
                <div className={styles.actions}>
                  <Button
                    variant="secondary"
                    onPress={() => {
                      void navigate({ to: "/policies" });
                    }}
                  >
                    {m.cancel()}
                  </Button>
                  <form.SubmitButton label={m.policyCreate()} />
                </div>
              ),
            },
          ]}
        />
        <DetailLayout
          title={
            <>
              <h1 className={styles.heading}>{m.policyNew()}</h1>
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
          // A new policy has no properties to show: who created it and when come with the API's.
          sidebar={null}
        >
          <form.AppField name="source">
            {(field) => (
              <field.TextArea label={m.policySource()} variant="code" rows={sourceRows} />
            )}
          </form.AppField>
        </DetailLayout>
      </form.Form>
    </form.AppForm>
  );
}
