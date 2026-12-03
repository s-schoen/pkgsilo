import { useNavigate } from "@tanstack/react-router";
import { VisuallyHidden } from "react-aria-components/VisuallyHidden";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { ListBoxItem } from "@/components/ui/list-box";
import { showToast } from "@/components/ui/toast";
import { useCreateRepository } from "@/features/repositories/hooks/use-create-repository.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { repositoryFormatInfo } from "@/features/repositories/utils/repository-format.ts";
import { repositoryName } from "@/features/repositories/utils/repository-name.ts";
import {
  newRepositoryFormSchema,
  repositoryFormats,
} from "@/features/repositories/utils/repository-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { NewRepositoryFormValues } from "@/features/repositories/utils/repository-schema.ts";

import styles from "@/features/repositories/components/new-repository-page.module.css";

// The lines that the description's text area starts with; the user can drag it larger.
const descriptionRows = 6;

const defaultValues: NewRepositoryFormValues = { name: "", format: null, description: "" };

// The format picker's options, in the locale at the time of the render.
function formatItems() {
  return repositoryFormats.map((id) => ({
    id,
    label: repositoryFormatInfo[id].label(),
    description: repositoryFormatInfo[id].description(),
  }));
}

// The page that creates a repository, at /repositories/new: it looks as the repository's page will,
// with the name as the large title, always editing, then the format, which both can't change once
// the repository exists, and a plain text area for the description, where the actor may set one
// (useRepositoryPermissions). Create, or Enter in the name, submits; a taken name shows on the name's
// field, and any other failure keeps the input after its toast. Once created, the repository's page
// replaces this one.
export function NewRepositoryPage() {
  const navigate = useNavigate();
  const create = useCreateRepository();
  const { canCreateDescription } = useRepositoryPermissions();
  const form = useAppForm({
    defaultValues,
    validators: { onChange: newRepositoryFormSchema },
    onSubmit: async ({ value, formApi }) => {
      // The schema ensures a format.
      if (value.format === null) {
        return;
      }
      const result = await create({
        name: value.name,
        format: value.format,
        // An empty description is none, which an actor who may not set one sends too.
        description:
          canCreateDescription && value.description !== "" ? value.description : undefined,
      });
      if (result.status === "name-taken") {
        // The field's next valid change clears it.
        formApi.setErrorMap({
          onSubmit: { fields: { name: m.repositoryNameTaken() } },
        });
        return;
      }
      if (result.status === "created") {
        showToast({
          title: m.repositoryCreated({ name: repositoryName(result.repository) }),
          variant: "success",
        });
        await navigate({
          to: "/repositories/$id",
          params: { id: result.repository.id },
          replace: true,
        });
      }
    },
  });

  return (
    <form.AppForm>
      <form.Form layout="page">
        <PageHeader
          breadcrumbs={[
            { label: m.repositories(), href: "/repositories" },
            { label: m.repositoryNew() },
          ]}
          actions={[
            {
              id: "form",
              element: (
                <form.PageActions
                  submitLabel={m.repositoryCreate()}
                  onCancel={() => {
                    void navigate({ to: "/repositories" });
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
              <VisuallyHidden elementType="h1">{m.repositoryNew()}</VisuallyHidden>
              <form.AppField name="name">
                {(field) => (
                  <field.TextField
                    label={m.repositoryName()}
                    placeholder={m.repositoryName()}
                    variant="title"
                    isLabelHidden
                  />
                )}
              </form.AppField>
            </>
          }
          // A new repository has no properties to show: who created it and when come with the API's.
          sidebar={null}
        >
          <div className={styles.fields}>
            <form.AppField name="format">
              {(field) => (
                <field.Select
                  label={m.repositoryFormat()}
                  description={m.repositoryFixedHint()}
                  items={formatItems()}
                >
                  {(item) => (
                    <ListBoxItem id={item.id} description={item.description}>
                      {item.label}
                    </ListBoxItem>
                  )}
                </field.Select>
              )}
            </form.AppField>
            {canCreateDescription && (
              <form.AppField name="description">
                {(field) => (
                  <field.TextArea label={m.repositoryDescription()} rows={descriptionRows} />
                )}
              </form.AppField>
            )}
          </div>
        </DetailLayout>
      </form.Form>
    </form.AppForm>
  );
}
