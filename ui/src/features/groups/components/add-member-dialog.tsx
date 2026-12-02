import { useLiveQuery } from "@tanstack/react-db";
import { useStore } from "@tanstack/react-form";
import { useMemo, useState } from "react";
import { useFilter } from "react-aria-components/Autocomplete";

import { useAppForm } from "@/components/form/use-app-form.ts";
import { Button } from "@/components/ui/button";
import { ListBoxItem } from "@/components/ui/list-box";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { groupMembersCollection } from "@/features/groups/api/group-members-collection.ts";
import { useAddGroupMember } from "@/features/groups/hooks/use-add-group-member.ts";
import { addMemberFormSchema } from "@/features/groups/utils/member-schema.ts";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { IdentityAvatar } from "@/features/identities/components/identity-avatar.tsx";
import { handle, identityName } from "@/features/identities/utils/identity-name.ts";
import { m } from "@/paraglide/messages.js";

import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type { AddMemberFormValues } from "@/features/groups/utils/member-schema.ts";

type AddMemberDialogProps = {
  // The group that the dialog adds a member to.
  groupId: string;
  // Whether the actor may read the group's members, which the dialog then leaves out of its
  // options; without, it offers every identity, and adding a member again changes nothing.
  canReadMembers: boolean;
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
};

// The dialog that adds a member to a group: a combobox of the identities that the actor may read,
// without the group's members, by name, each with its avatar and @username, which the user searches
// by name and by username. An identity that the API doesn't find shows on the field; any other
// failure shows a toast (useAddGroupMember). Either way, the dialog keeps the picked identity. Once
// added, a toast says so and the dialog closes. Nothing closes it while the API adds the member,
// Cancel neither, since the outcome would then come once the dialog has gone. Each time the dialog
// opens, it starts with nothing picked.
export function AddMemberDialog({
  groupId,
  canReadMembers,
  isOpen,
  onOpenChange,
}: AddMemberDialogProps) {
  const { add, isPending: isAdding } = useAddGroupMember(groupId);

  return (
    <Modal
      title={m.groupMemberAdd()}
      size="sm"
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={!isAdding}
      isKeyboardDismissDisabled={isAdding}
      hasCloseButton={!isAdding}
    >
      {({ close }) => (
        <AddMemberForm
          groupId={groupId}
          canReadMembers={canReadMembers}
          add={add}
          isAdding={isAdding}
          close={close}
        />
      )}
    </Modal>
  );
}

type AddMemberFormProps = {
  groupId: string;
  canReadMembers: boolean;
  // Adds the member (useAddGroupMember), and whether it does so at the moment, which disables
  // Cancel.
  add: ReturnType<typeof useAddGroupMember>["add"];
  isAdding: boolean;
  close: () => void;
};

// Keeps every option: the dialog filters them itself, by the identity, which an option's text alone
// doesn't tell, as identities may share a name.
function keepAll() {
  return true;
}

// The identities that the dialog offers: those not in memberIds, by name.
function candidates(
  identities: ReadonlyArray<IdentityResponse>,
  memberIds: ReadonlySet<string>,
): Array<IdentityResponse> {
  return identities
    .filter((identity) => !memberIds.has(identity.id))
    .toSorted((a, b) => identityName(a).localeCompare(identityName(b)));
}

// The dialog's form, inside the Modal, so that it starts anew each time the dialog opens.
function AddMemberForm({ groupId, canReadMembers, add, isAdding, close }: AddMemberFormProps) {
  const { data: identities } = useLiveQuery((q) => q.from({ identity: identitiesCollection }));
  const { data: members } = useLiveQuery((q) =>
    canReadMembers ? q.from({ member: groupMembersCollection(groupId) }) : undefined,
  );

  const items = useMemo(
    () =>
      candidates(
        identities,
        new Set((members ?? []).flatMap(({ identityId }) => identityId ?? [])),
      ),
    [identities, members],
  );

  const defaultValues: AddMemberFormValues = { identityId: null };
  const form = useAppForm({
    defaultValues,
    validators: { onChange: addMemberFormSchema },
    onSubmit: async ({ value, formApi }) => {
      // Among every identity, not only the options: the picked one may have become a member since,
      // which leaves the options, and adding it again changes nothing.
      const identity = identities.find(({ id }) => id === value.identityId);
      const result =
        identity === undefined ? ({ status: "notFound" } as const) : await add(identity);
      if (result.status === "notFound") {
        // The field's next valid change clears it.
        formApi.setErrorMap({
          onSubmit: { fields: { identityId: m.groupMemberIdentityNotFound() } },
        });
        return;
      }
      if (result.status === "added") {
        close();
      }
    },
  });

  // The options are the identities whose name or username, with or without the @, matches what
  // the user typed. While the input shows the picked identity's name, as once it's picked, they're
  // every identity, as when the menu opens from its button.
  const [inputText, setInputText] = useState("");
  const pickedId = useStore(form.store, (state) => state.values.identityId);
  const picked = identities.find(({ id }) => id === pickedId);
  const search = picked !== undefined && inputText === identityName(picked) ? "" : inputText;
  const { contains } = useFilter({ sensitivity: "base" });
  const options = useMemo(() => {
    if (search === "") {
      return items;
    }
    const username = search.replace(/^@/, "");
    return items.filter(
      (identity) =>
        contains(identityName(identity), search) ||
        (identity.username !== undefined && contains(identity.username, username)),
    );
  }, [items, search, contains]);

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <form.AppField name="identityId">
            {(field) => (
              <field.ComboBox
                label={m.groupMemberIdentity()}
                placeholder={m.groupMemberIdentitySearch()}
                items={options}
                defaultFilter={keepAll}
                onInputChange={setInputText}
              >
                {(identity) => (
                  <ListBoxItem
                    id={identity.id}
                    leading={<IdentityAvatar name={identityName(identity)} />}
                    description={
                      identity.username !== undefined &&
                      identity.username !== identityName(identity)
                        ? handle(identity.username)
                        : undefined
                    }
                  >
                    {identityName(identity)}
                  </ListBoxItem>
                )}
              </field.ComboBox>
            )}
          </form.AppField>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" isDisabled={isAdding} onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton label={m.groupMemberAddSubmit()} />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}
