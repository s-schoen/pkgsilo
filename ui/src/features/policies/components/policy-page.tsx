import IconTrash from "@tabler/icons-react/icons/IconTrash";
import { eq, useLiveQuery } from "@tanstack/react-db";
import { getRouteApi, useNavigate } from "@tanstack/react-router";
import { useState } from "react";

import { NotFound } from "@/components/errors/not-found.tsx";
import { InlineTextFieldForm } from "@/components/form/inline-text-field-form.tsx";
import { DetailLayout } from "@/components/layouts/detail-layout.tsx";
import { PageHeader } from "@/components/layouts/page-header.tsx";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { ActionMenu } from "@/components/ui/menu";
import { policiesCollection } from "@/features/policies/api/policies-collection.ts";
import { PolicyProperties } from "@/features/policies/components/policy-properties.tsx";
import { PolicySource } from "@/features/policies/components/policy-source.tsx";
import { useDeletePolicies } from "@/features/policies/hooks/use-delete-policies.ts";
import { usePolicyPermissions } from "@/features/policies/hooks/use-policy-permissions.ts";
import { useSavePolicyField } from "@/features/policies/hooks/use-save-policy-field.ts";
import { policyName } from "@/features/policies/utils/policy-name.ts";
import { policyNameSchema } from "@/features/policies/utils/policy-schema.ts";
import { m } from "@/paraglide/messages.js";

import type { PolicyResponse } from "@/api/gen/client/model/policyResponse.ts";

const route = getRouteApi("/_authenticated/policies/$id");

// A policy's page, at /policies/<id>: its name as the title, its properties in the sidebar and its
// Cedar source below the title, from policiesCollection, which the route's loader has loaded. The
// user edits the name in place and the source in its editor, where the actor may update them. A policy that isn't there, since it
// doesn't exist or the actor can't read it, is a page that doesn't exist. A source that the actor
// can't read leaves its section out. The header's ⋯ menu deletes the policy, where the actor may
// (usePolicyPermissions); without it, there's no menu. The breadcrumb "Policies" links to the list
// only where the actor may open it.
export function PolicyPage() {
  const { id } = route.useParams();
  const { data: live } = useLiveQuery((q) =>
    q
      .from({ policy: policiesCollection })
      .where(({ policy: row }) => eq(row.id, id))
      .findOne(),
  );
  // The policy that's being deleted: the collection drops it at once, but the page shows it until
  // the API has answered, and then leaves, or keeps it if the delete failed.
  const [deleting, setDeleting] = useState<PolicyResponse>();
  const policy = live ?? deleting;

  if (policy === undefined) {
    return <NotFound />;
  }
  return <PolicyDetails policy={policy} onDeletingChange={setDeleting} />;
}

type PolicyDetailsProps = {
  policy: PolicyResponse;
  // Gets the policy while its delete runs, and undefined once it failed.
  onDeletingChange: (policy: PolicyResponse | undefined) => void;
};

// The page of a policy that's there: its header, title, source and sidebar.
function PolicyDetails({ policy, onDeletingChange }: PolicyDetailsProps) {
  const save = useSavePolicyField(policy.id);
  const permissions = usePolicyPermissions();
  const { canDelete, canEdit } = permissions.of(policy);
  const name = policyName(policy);

  return (
    <>
      <PageHeader
        breadcrumbs={[
          { label: m.policies(), href: permissions.canList ? "/policies" : undefined },
          { label: name },
        ]}
        actions={[
          {
            id: "menu",
            element: <PolicyActions policy={policy} onDeletingChange={onDeletingChange} />,
            isVisible: canDelete,
          },
        ]}
      />
      <DetailLayout
        title={
          // Without a readable name, the title falls back to the id, which isn't a name to edit.
          policy.name === undefined ? (
            <h1>{name}</h1>
          ) : (
            <InlineTextFieldForm
              value={policy.name}
              schema={policyNameSchema}
              label={m.policyName()}
              placeholder={m.policyName()}
              variant="title"
              isReadOnly={!canEdit.name}
              onSave={async (value) => save("name", value)}
            />
          )
        }
        sidebar={<PolicyProperties policy={policy} />}
      >
        {policy.source !== undefined && (
          <PolicySource
            source={policy.source}
            canEdit={canEdit.source}
            onSave={async (value) => save("source", value)}
          />
        )}
      </DetailLayout>
    </>
  );
}

type PolicyActionsProps = {
  policy: PolicyResponse;
  // Gets the policy while its delete runs, and undefined once it failed.
  onDeletingChange: (policy: PolicyResponse | undefined) => void;
};

// The ⋯ menu of a policy's page, with Delete, which asks first. Once the API has deleted the
// policy, the page goes to the list; if the delete fails, which a toast reports, the dialog and the
// page stay.
function PolicyActions({ policy, onDeletingChange }: PolicyActionsProps) {
  const [isDeleteOpen, setDeleteOpen] = useState(false);
  const deletePolicies = useDeletePolicies();
  const navigate = useNavigate();

  const confirmDelete = async () => {
    onDeletingChange(policy);
    const { deleted } = await deletePolicies([policy]);
    if (deleted === 0) {
      onDeletingChange(undefined);
      throw new Error("the policy wasn't deleted");
    }
    await navigate({ to: "/policies" });
  };

  return (
    <>
      <ActionMenu
        aria-label={m.policyActions()}
        items={[
          {
            id: "delete",
            label: m.policyDelete(),
            icon: IconTrash,
            variant: "danger",
            onAction: () => {
              setDeleteOpen(true);
            },
          },
        ]}
      />
      <ConfirmDialog
        isOpen={isDeleteOpen}
        onOpenChange={setDeleteOpen}
        title={m.policyDeleteTitle({ name: policyName(policy) })}
        description={m.policyDeleteDescription()}
        confirmLabel={m.policyDelete()}
        onConfirm={confirmDelete}
      />
    </>
  );
}
