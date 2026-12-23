import IconKey from "@tabler/icons-react/icons/IconKey";
import IconPlus from "@tabler/icons-react/icons/IconPlus";
import { useLiveQuery } from "@tanstack/react-db";
import { useMemo, useState } from "react";

import { Button } from "@/components/ui/button";
import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import { apiKeysCollection } from "@/features/identities/api/api-keys-collection.ts";
import { identitiesCollection } from "@/features/identities/api/identities-collection.ts";
import { apiKeyColumns, apiKeySorting } from "@/features/identities/components/api-key-columns.tsx";
import { CreateAPIKeyDialog } from "@/features/identities/components/create-api-key-dialog.tsx";
import { useAPIKeyPermissions } from "@/features/identities/hooks/use-api-key-permissions.ts";
import { useDeleteAPIKeys } from "@/features/identities/hooks/use-delete-api-keys.ts";
import { loadFailureOf } from "@/lib/load-failure.ts";
import { m } from "@/paraglide/messages.js";

import type { ReactNode } from "react";

import styles from "@/features/identities/components/api-keys-tab.module.css";

type APIKeysTabProps = {
  // The identity whose API keys the tab shows.
  identityId: string;
};

// The API keys tab of an identity's page: the identity's keys, newest first, which the route's
// loader has loaded into apiKeysCollection where the actor may read them, with the search but
// without filters, grouping or display options. The user deletes keys, one or the selected ones,
// as far as each key allows (useAPIKeyPermissions). "Create API key", in the toolbar and the empty
// state where the actor may create keys, opens the dialog that creates one (CreateAPIKeyDialog). An
// actor that may only create keys sees no list, only the empty state, whose button creates one. The
// API leaves out the keys that the actor may not read, so the empty state doesn't claim that there
// are none.
export function APIKeysTab({ identityId }: APIKeysTabProps) {
  const { canRead, canCreate, canSetExpiry } = useAPIKeyPermissions(identityId);
  const [isCreating, setCreating] = useState(false);
  const openCreate = () => {
    setCreating(true);
  };
  const emptyState = (
    <DataTableEmptyState icon={IconKey} message={m.apiKeysEmpty()}>
      {canCreate && (
        <Button variant="secondary" onPress={openCreate}>
          {m.apiKeyCreate()}
        </Button>
      )}
    </DataTableEmptyState>
  );
  const createButton = canCreate && (
    <Button icon={IconPlus} onPress={openCreate}>
      {m.apiKeyCreate()}
    </Button>
  );

  return (
    <>
      {canRead ? (
        <APIKeyList identityId={identityId} emptyState={emptyState} toolbarActions={createButton} />
      ) : (
        emptyState
      )}
      {canCreate && (
        <CreateAPIKeyDialog
          identityId={identityId}
          canSetExpiry={canSetExpiry}
          isOpen={isCreating}
          onOpenChange={setCreating}
        />
      )}
    </>
  );
}

type APIKeyListProps = {
  identityId: string;
  // What the list shows without keys.
  emptyState: ReactNode;
  // The list's own actions, at the toolbar's end, while it has keys.
  toolbarActions: ReactNode;
};

// The list of the identity's keys, for an actor that may read them.
function APIKeyList({ identityId, emptyState, toolbarActions }: APIKeyListProps) {
  const live = useLiveQuery((q) => q.from({ key: apiKeysCollection(identityId) }));
  const { data: keys, isLoading } = live;
  const loadFailure = loadFailureOf(live);
  // The identities that the creators' chips name.
  const { data: identities } = useLiveQuery((q) => q.from({ identity: identitiesCollection }));
  const { of } = useAPIKeyPermissions(identityId);
  const deleteKeys = useDeleteAPIKeys(identityId);

  const byId = useMemo(
    () => new Map(identities.map((identity) => [identity.id, identity])),
    [identities],
  );
  const columns = useMemo(() => apiKeyColumns(byId), [byId]);

  return (
    <div className={styles.list}>
      <DataTable
        label={m.apiKeys()}
        columns={columns}
        rows={keys}
        isLoading={isLoading}
        loadFailure={loadFailure}
        getRowId={(key) => key.id}
        initialSorting={apiKeySorting}
        hasDisplayOptions={false}
        // Without keys, the empty state's button creates one instead.
        toolbarActions={(keys.length > 0 || loadFailure) && toolbarActions}
        onDelete={async (selected) => {
          await deleteKeys(selected);
        }}
        canDelete={(key) => of(key).canDelete}
        emptyState={emptyState}
      />
    </div>
  );
}
