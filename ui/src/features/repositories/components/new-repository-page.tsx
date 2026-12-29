import { useNavigate } from "@tanstack/react-router";
import { VisuallyHidden } from "react-aria-components/VisuallyHidden";

import { MarkdownEditor } from "@/components/form/markdown-editor.tsx";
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
import {
  signingKeyIdOfOption,
  signingKeyOptions,
  unsignedOption,
} from "@/features/repositories/utils/repository-signing-key.ts";
import { useUsableSigningKeys } from "@/features/signing-keys/hooks/use-usable-signing-keys.ts";
import { m } from "@/paraglide/messages.js";

import type { NewRepositoryFormValues } from "@/features/repositories/utils/repository-schema.ts";

import styles from "@/features/repositories/components/new-repository-page.module.css";

// The lines that the description's editor starts with, and those that it grows to before it scrolls.
const minDescriptionLines = 6;
const maxDescriptionLines = 20;

const defaultValues: NewRepositoryFormValues = {
  name: "",
  format: null,
  description: "",
  signingKey: unsignedOption,
};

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
// the repository exists, a Markdown editor for the description and a select of the key that signs
// it, Unsigned at first, each where the actor may set it (useRepositoryPermissions); the select
// offers the keys that the actor may link (useUsableSigningKeys). Create, or Enter in the name,
// submits; a taken name shows on the name's field, a key that the API rejects on the select, and
// any other failure keeps the input after its toast. Once created, the repository's page
// replaces this one.
export function NewRepositoryPage() {
  const navigate = useNavigate();
  const create = useCreateRepository();
  const { canCreateDescription, canCreateSigningKey } = useRepositoryPermissions();
  const signingKeys = signingKeyOptions(useUsableSigningKeys());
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
        // Unsigned is none, which an actor who may not set a key sends too.
        signingKeyId:
          canCreateSigningKey && value.signingKey !== null
            ? (signingKeyIdOfOption(String(value.signingKey)) ?? undefined)
            : undefined,
      });
      if (result.status === "name-taken") {
        // The field's next valid change clears it.
        formApi.setErrorMap({
          onSubmit: { fields: { name: m.repositoryNameTaken() } },
        });
        return;
      }
      if (result.status === "signing-key-not-found" || result.status === "signing-key-expired") {
        formApi.setErrorMap({
          onSubmit: {
            fields: {
              signingKey:
                result.status === "signing-key-expired"
                  ? m.repositorySigningKeyExpired()
                  : m.repositorySigningKeyNotFound(),
            },
          },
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
                {() => (
                  <MarkdownEditor
                    label={m.repositoryDescription()}
                    minLines={minDescriptionLines}
                    maxLines={maxDescriptionLines}
                  />
                )}
              </form.AppField>
            )}
            {canCreateSigningKey && (
              <form.AppField name="signingKey">
                {(field) => (
                  <field.Select
                    label={m.repositorySigningKey()}
                    description={m.repositorySigningKeyHint()}
                    items={signingKeys}
                  >
                    {(item) => (
                      <ListBoxItem id={item.id} description={item.description}>
                        {item.label}
                      </ListBoxItem>
                    )}
                  </field.Select>
                )}
              </form.AppField>
            )}
          </div>
        </DetailLayout>
      </form.Form>
    </form.AppForm>
  );
}
