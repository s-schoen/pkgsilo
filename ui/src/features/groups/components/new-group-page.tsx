import { useNavigate } from "@tanstack/react-router";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { Button } from "@/components/ui/button";
import { showToast } from "@/components/ui/toast";
import { useCreateGroup } from "@/features/groups/hooks/use-create-group.ts";
import { groupName } from "@/features/groups/utils/group-name.ts";
import { createGroupSchema } from "@/features/groups/utils/group-schema.ts";
import { m } from "@/paraglide/messages.js";

import styles from "@/features/groups/components/new-group-page.module.css";

// The page that creates a group, at /groups/new: it looks as the group's page will, with the name
// as the large title, always editing, and no properties yet. Create, or Enter in the field, submits;
// a taken name shows on its field, and any other failure keeps the input after its toast. Once
// created, the group's page replaces this one.
export function NewGroupPage() {
  const navigate = useNavigate();
  const create = useCreateGroup();
  const form = useAppForm({
    defaultValues: { name: "" },
    validators: { onChange: createGroupSchema },
    onSubmit: async ({ value, formApi }) => {
      const result = await create(value);
      if (result.status === "name-taken") {
        // The field's next valid change clears it.
        formApi.setErrorMap({
          onSubmit: { fields: { name: m.groupNameTaken() } },
        });
        return;
      }
      if (result.status === "created") {
        showToast({
          title: m.groupCreated({ name: groupName(result.group) }),
          variant: "success",
        });
        await navigate({
          to: "/groups/$id",
          params: { id: result.group.id },
          replace: true,
        });
      }
    },
  });

  return (
    <form.AppForm>
      <form.Form layout="page">
        <PageHeader
          breadcrumbs={[{ label: m.groups(), href: "/groups" }, { label: m.groupNew() }]}
          actions={[
            {
              // Cancel and Create stay side by side, as one action: they don't wrap apart.
              id: "form",
              element: (
                <div className={styles.actions}>
                  <Button
                    variant="secondary"
                    onPress={() => {
                      void navigate({ to: "/groups" });
                    }}
                  >
                    {m.cancel()}
                  </Button>
                  <form.SubmitButton label={m.groupCreate()} />
                </div>
              ),
            },
          ]}
        />
        <DetailLayout
          title={
            <>
              <h1 className={styles.heading}>{m.groupNew()}</h1>
              <form.AppField name="name">
                {(field) => (
                  <field.TextField
                    label={m.groupName()}
                    placeholder={m.groupName()}
                    variant="title"
                    isLabelHidden
                  />
                )}
              </form.AppField>
            </>
          }
          // A new group has no properties to show: who created it and when come with the API's.
          sidebar={null}
        />
      </form.Form>
    </form.AppForm>
  );
}
