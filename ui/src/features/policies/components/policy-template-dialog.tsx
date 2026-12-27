import IconUsersGroup from "@tabler/icons-react/icons/IconUsersGroup";
import { useLiveQuery } from "@tanstack/react-db";
import { useStore } from "@tanstack/react-form";
import { useEffect, useEffectEvent, useMemo, useRef, useState } from "react";
import { useFilter } from "react-aria-components/Autocomplete";

import { CheckboxGroup } from "@/components/form/checkbox-group.tsx";
import { ComboBox } from "@/components/form/combo-box.tsx";
import { useFieldContext } from "@/components/form/form-contexts.ts";
import { useAppForm } from "@/components/form/use-app-form.ts";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ListBoxItem } from "@/components/ui/list-box";
import { Modal, ModalBody, ModalFooter } from "@/components/ui/modal";
import { Spinner } from "@/components/ui/spinner";
import { groupsCollection } from "@/features/groups/api/groups-collection.ts";
import { useGroupPermissions } from "@/features/groups/hooks/use-group-permissions.ts";
import { groupName } from "@/features/groups/utils/group-name.ts";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { IdentityAvatar } from "@/features/identities/components/identity-avatar.tsx";
import { useIdentityPermissions } from "@/features/identities/hooks/use-identity-permissions.ts";
import { handle, identityName } from "@/features/identities/utils/identity-name.ts";
import {
  allDistributions,
  exclusiveDistributions,
  hasPrincipal,
  policyTemplateFormSchema,
} from "@/features/policies/utils/policy-template-form.ts";
import { fillPolicyTemplate } from "@/features/policies/utils/policy-templates.ts";
import { repositoriesCollection } from "@/features/repositories/api/repositories-collection.ts";
import {
  distributionKey,
  repositoryDistributionsCollection,
} from "@/features/repositories/api/repository-distributions-collection.ts";
import { useRepositoryPermissions } from "@/features/repositories/hooks/use-repository-permissions.ts";
import { repositoryName } from "@/features/repositories/utils/repository-name.ts";
import { loadFailureOf } from "@/lib/load-failure.ts";
import { m } from "@/paraglide/messages.js";

import type { GroupResponse } from "@/api/gen/client/model/groupResponse.ts";
import type { IdentityResponse } from "@/api/gen/client/model/identityResponse.ts";
import type {
  PolicyTemplateFormValues,
  PolicyTemplateId,
} from "@/features/policies/utils/policy-template-form.ts";
import type {
  PolicyTemplateResult,
  TemplatePrincipal,
} from "@/features/policies/utils/policy-templates.ts";
import type { ReactNode } from "react";

import styles from "@/features/policies/components/policy-template-dialog.module.css";

type PolicyTemplateDialogProps = {
  isOpen: boolean;
  onOpenChange: (isOpen: boolean) => void;
  // Gets the policy of Insert once the dialog has gone, so that the caller can move the focus.
  onInsert: (policy: PolicyTemplateResult) => void;
};

// The dialog that writes a policy from a template: a select of the templates, each with its
// description, then the fields of the picked one, a repository, whom the policy is for and the
// distributions. It offers only what the actor may read, and loads it when it opens. Insert gives the
// Cedar and a suggested name to onInsert; it saves nothing. Each time the dialog opens, it starts
// with nothing picked.
export function PolicyTemplateDialog({
  isOpen,
  onOpenChange,
  onInsert,
}: PolicyTemplateDialogProps) {
  return (
    <Modal title={m.policyTemplateUse()} isOpen={isOpen} onOpenChange={onOpenChange}>
      {({ close }) => <PolicyTemplateForm onInsert={onInsert} close={close} />}
    </Modal>
  );
}

const defaultValues: PolicyTemplateFormValues = {
  template: null,
  repositoryId: null,
  principalId: null,
  distributions: [],
};

// The select's options, in the locale at the time of the render.
function templateItems(): Array<{ id: PolicyTemplateId; label: string; description: string }> {
  return [
    {
      id: "public",
      label: m.policyTemplatePublic(),
      description: m.policyTemplatePublicDescription(),
    },
    {
      id: "publish",
      label: m.policyTemplatePublish(),
      description: m.policyTemplatePublishDescription(),
    },
    { id: "pull", label: m.policyTemplatePull(), description: m.policyTemplatePullDescription() },
  ];
}

// The dialog's form, inside the Modal, so that it starts anew each time the dialog opens.
function PolicyTemplateForm({
  onInsert,
  close,
}: Pick<PolicyTemplateDialogProps, "onInsert"> & { close: () => void }) {
  const repositories = useRepositoryOptions();
  const principals = usePrincipalOptions();

  // The dialog keeps the focus and fades out first, so the policy waits for the form to go.
  const inserted = useRef<PolicyTemplateResult>(undefined);
  const insert = useEffectEvent(() => {
    if (inserted.current) {
      onInsert(inserted.current);
    }
  });
  useEffect(
    () => () => {
      insert();
    },
    [],
  );

  const form = useAppForm({
    defaultValues,
    validators: { onChange: policyTemplateFormSchema },
    // The first pick would disable Insert otherwise, until nothing is missing, without saying what is.
    canSubmitWhenInvalid: true,
    onSubmit: ({ value, formApi }) => {
      const { template, distributions } = value;
      const repository = repositories.items.find(({ id }) => id === value.repositoryId);
      const principal = principals.items.find(({ id }) => id === value.principalId);
      // The schema ensures the picks, but a refetch may have removed one from the options since.
      if (template === null || repository === undefined) {
        formApi.setErrorMap({
          onSubmit: { fields: { repositoryId: m.policyTemplateRepositoryRequired() } },
        });
        return;
      }
      const target = {
        repository: { id: repository.id, name: repositoryName(repository) },
        distributions: distributions.includes(allDistributions) ? ("all" as const) : distributions,
      };
      if (template === "public") {
        inserted.current = fillPolicyTemplate({ template, ...target });
      } else if (principal === undefined) {
        formApi.setErrorMap({
          onSubmit: { fields: { principalId: m.policyTemplatePrincipalRequired() } },
        });
        return;
      } else {
        inserted.current = fillPolicyTemplate({
          template,
          principal: principal.principal,
          ...target,
        });
      }
      close();
    },
  });

  const template = useStore(form.store, (state) => state.values.template);
  const repositoryId = useStore(form.store, (state) => state.values.repositoryId);
  const repository = repositories.items.find(({ id }) => id === repositoryId);
  const templates = templateItems();
  // Without a repository or anyone to pick, Insert could only fail on a field that isn't there.
  const lacksOptions =
    template !== null &&
    (repositories.items.length === 0 || (hasPrincipal(template) && principals.items.length === 0));

  return (
    <form.AppForm>
      <form.Form layout="dialog">
        <ModalBody>
          <div className={styles.fields}>
            <form.AppField name="template">
              {(field) => (
                <field.Select
                  label={m.policyTemplate()}
                  placeholder={m.policyTemplatePlaceholder()}
                  description={templates.find(({ id }) => id === template)?.description}
                  items={templates}
                >
                  {(item) => <ListBoxItem id={item.id}>{item.label}</ListBoxItem>}
                </field.Select>
              )}
            </form.AppField>
            {template === "public" && (
              <Alert variant="warning">{m.policyTemplatePublicWarning()}</Alert>
            )}
            {hasPrincipal(template) && (
              <Options
                {...principals}
                emptyMessage={m.policyTemplatePrincipalsEmpty()}
                failedMessage={m.policyTemplatePrincipalsFailed()}
              >
                <form.AppField name="principalId">
                  {() => <PrincipalField options={principals.items} />}
                </form.AppField>
              </Options>
            )}
            {template !== null && (
              <Options
                {...repositories}
                emptyMessage={m.policyTemplateRepositoriesEmpty()}
                failedMessage={m.policyTemplateRepositoriesFailed()}
              >
                <form.AppField
                  name="repositoryId"
                  listeners={{
                    onChange: () => {
                      form.setFieldValue("distributions", []);
                    },
                  }}
                >
                  {(field) => (
                    <field.ComboBox
                      label={m.policyTemplateRepository()}
                      placeholder={m.policyTemplateRepositorySearch()}
                      items={repositories.items}
                    >
                      {(item) => <ListBoxItem id={item.id}>{repositoryName(item)}</ListBoxItem>}
                    </field.ComboBox>
                  )}
                </form.AppField>
              </Options>
            )}
            {template !== null && repository !== undefined && (
              <form.AppField name="distributions">
                {() => (
                  <DistributionsField
                    // Another repository's distributions are another query.
                    key={repository.id}
                    repositoryId={repository.id}
                    canRead={repositories.canReadDistributions(repository)}
                  />
                )}
              </form.AppField>
            )}
          </div>
        </ModalBody>
        <ModalFooter>
          <Button variant="secondary" onPress={close}>
            {m.cancel()}
          </Button>
          <form.SubmitButton label={m.policyTemplateInsert()} isDisabled={lacksOptions} />
        </ModalFooter>
      </form.Form>
    </form.AppForm>
  );
}

// The repositories that the actor may read, by name, and whether it may read the distributions of
// one.
function useRepositoryOptions() {
  const { canList, of } = useRepositoryPermissions();
  const live = useLiveQuery((q) =>
    canList ? q.from({ repository: repositoriesCollection }) : undefined,
  );
  const items = useMemo(
    () => (live.data ?? []).toSorted((a, b) => repositoryName(a).localeCompare(repositoryName(b))),
    [live.data],
  );

  return {
    items,
    canReadDistributions: (repository: (typeof items)[number]) =>
      of(repository).canReadDistributions,
    isLoading: canList && live.isLoading,
    failures: canList ? [loadFailureOf(live)] : [],
  };
}

// An option of the field that picks whom a policy is for.
type PrincipalOption = {
  id: string;
  // What the option shows, and a second line that tells a group from an identity.
  label: string;
  description: string | undefined;
  // An identity's username, which the search matches too.
  username?: string;
  principal: TemplatePrincipal;
};

function identityOption(identity: IdentityResponse): PrincipalOption {
  const { id, username } = identity;
  const label = identityName(identity);
  return {
    id,
    label,
    description: username !== undefined && username !== label ? handle(username) : undefined,
    username,
    principal: { type: "Identity", id, name: username ?? label },
  };
}

function groupOption(group: GroupResponse): PrincipalOption {
  const { id } = group;
  const label = groupName(group);
  return {
    id,
    label,
    description: m.policyTemplatePrincipalGroup(),
    principal: { type: "Group", id, name: label },
  };
}

// The identities and the groups that the actor may read, together by name.
function usePrincipalOptions() {
  const { canList: canListIdentities } = useIdentityPermissions();
  const { canList: canListGroups } = useGroupPermissions();
  const identities = useLiveQuery((q) =>
    canListIdentities ? q.from({ identity: identitiesCollection }) : undefined,
  );
  const groups = useLiveQuery((q) =>
    canListGroups ? q.from({ group: groupsCollection }) : undefined,
  );
  const items = useMemo(
    () =>
      [
        ...(identities.data ?? []).map(identityOption),
        ...(groups.data ?? []).map(groupOption),
      ].toSorted((a, b) => a.label.localeCompare(b.label)),
    [identities.data, groups.data],
  );

  return {
    items,
    isLoading: (canListIdentities && identities.isLoading) || (canListGroups && groups.isLoading),
    failures: [
      canListIdentities ? loadFailureOf(identities) : undefined,
      canListGroups ? loadFailureOf(groups) : undefined,
    ],
  };
}

type OptionsProps = {
  items: ReadonlyArray<unknown>;
  isLoading: boolean;
  // How each of the lists that make up the options failed to load, if it did.
  failures: ReadonlyArray<ReturnType<typeof loadFailureOf>>;
  emptyMessage: string;
  failedMessage: string;
  // The field that picks one of the options.
  children: ReactNode;
};

// A field whose options the dialog loads: a spinner in its place until they're there, a message if
// there are none, and a failure's message, with the button that loads them again, above the options
// of a list that did load.
function Options({
  items,
  isLoading,
  failures,
  emptyMessage,
  failedMessage,
  children,
}: OptionsProps) {
  const failed = failures.filter((failure) => failure !== undefined);
  if (isLoading) {
    return <Spinner />;
  }
  return (
    <>
      {failed.length > 0 && (
        <LoadFailure
          message={failedMessage}
          isRetrying={failed.some(({ isRetrying }) => isRetrying)}
          onRetry={() => {
            for (const { onRetry } of failed) {
              onRetry();
            }
          }}
        />
      )}
      {items.length > 0 && children}
      {items.length === 0 && failed.length === 0 && <Alert variant="info">{emptyMessage}</Alert>}
    </>
  );
}

function LoadFailure({
  message,
  isRetrying,
  onRetry,
}: {
  message: string;
  isRetrying: boolean;
  onRetry: () => void;
}) {
  return (
    <div className={styles.failure}>
      <Alert>{message}</Alert>
      <Button variant="secondary" size="sm" isPending={isRetrying} onPress={onRetry}>
        {m.tryAgain()}
      </Button>
    </div>
  );
}

// Keeps every option: the field filters them itself, by the username too.
function keepAll() {
  return true;
}

// The field that picks an identity or a group, bound to its form field, by name or by username, with
// or without the @. While the input shows the picked option's name, it offers every option, as when
// the menu opens from its button.
function PrincipalField({ options }: { options: ReadonlyArray<PrincipalOption> }) {
  const pickedId = useFieldContext<string | null>().state.value;
  const [inputText, setInputText] = useState("");
  const { contains } = useFilter({ sensitivity: "base" });
  const search = options.find(({ id }) => id === pickedId)?.label === inputText ? "" : inputText;
  const matches = useMemo(() => {
    const searched = search.replace(/^@/, "");
    return options.filter(
      ({ label, username }) =>
        contains(label, search) || (username !== undefined && contains(username, searched)),
    );
  }, [options, search, contains]);

  return (
    <ComboBox
      label={m.policyTemplatePrincipal()}
      placeholder={m.policyTemplatePrincipalSearch()}
      items={matches}
      defaultFilter={keepAll}
      onInputChange={setInputText}
    >
      {({ id, label, description, principal }) => (
        <ListBoxItem
          id={id}
          leading={
            principal.type === "Group" ? (
              <IconUsersGroup className={styles.groupIcon} />
            ) : (
              <IdentityAvatar name={label} />
            )
          }
          description={description}
        >
          {label}
        </ListBoxItem>
      )}
    </ComboBox>
  );
}

// The boxes of a repository's distributions, bound to their form field, with all of them, including
// future ones, last: checking that one unchecks the others, and the other way round. It's the only
// box while the distributions load, once that failed, and where the actor may not read them.
function DistributionsField({ repositoryId, canRead }: { repositoryId: string; canRead: boolean }) {
  const field = useFieldContext<Array<string>>();
  const live = useLiveQuery((q) =>
    canRead ? q.from({ distribution: repositoryDistributionsCollection(repositoryId) }) : undefined,
  );
  const names = (live.data ?? []).map(distributionKey);
  const failure = canRead ? loadFailureOf(live) : undefined;

  return (
    <>
      <CheckboxGroup
        label={m.policyTemplateDistributions()}
        items={[
          ...names.map((name) => ({ id: name, label: name })),
          { id: allDistributions, label: m.policyTemplateDistributionsAll() },
        ]}
        onChange={(checked) => {
          field.handleChange(exclusiveDistributions(checked, names));
        }}
      />
      {canRead && live.isLoading && <Spinner />}
      {failure && <LoadFailure message={m.policyTemplateDistributionsFailed()} {...failure} />}
    </>
  );
}
