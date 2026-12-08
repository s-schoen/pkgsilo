import IconFileImport from "@tabler/icons-react/icons/IconFileImport";
import IconPlus from "@tabler/icons-react/icons/IconPlus";
import IconSignature from "@tabler/icons-react/icons/IconSignature";
import { useLiveQuery } from "@tanstack/react-db";
import { getRouteApi } from "@tanstack/react-router";
import { useMemo, useState } from "react";

import { PageHeader } from "@/components/layouts/page-header.tsx";
import { Button } from "@/components/ui/button";
import { DataTable, DataTableEmptyState, useDataTableSearch } from "@/components/ui/data-table";
import { signingKeysCollection } from "@/features/signing-keys/api/signing-keys-collection.ts";
import { GenerateSigningKeyDialog } from "@/features/signing-keys/components/generate-signing-key-dialog.tsx";
import { ImportSigningKeyDialog } from "@/features/signing-keys/components/import-signing-key-dialog.tsx";
import {
  SIGNING_KEY_FILTERS,
  signingKeyColumns,
} from "@/features/signing-keys/components/signing-key-columns.tsx";
import { useSigningKeyPermissions } from "@/features/signing-keys/hooks/use-signing-key-permissions.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import styles from "@/features/signing-keys/components/signing-keys-page.module.css";

const route = getRouteApi("/_authenticated/signing-keys/");

// Which of the two dialogs is open, if any.
type OpenDialog = "generate" | "import" | undefined;

// The list of signing keys, at /signing-keys: every key the actor may read, which the route's
// loader has loaded into signingKeysCollection, in the API's order, by creation time, each row linking to its key's page. Its search
// and order live in the URL. The user generates a key or imports one, each in its dialog, as far
// as the actor may (useSigningKeyPermissions); the list shows the new key once the API has made it.
export function SigningKeysPage() {
  const { data: signingKeys, isLoading } = useLiveQuery((q) =>
    q.from({ key: signingKeysCollection }).orderBy(({ key }) => key.position),
  );
  const search = useDataTableSearch(route, { filters: SIGNING_KEY_FILTERS });
  const { canGenerate, canImport, canCreateDescription, canCreateExpiry } =
    useSigningKeyPermissions();
  const [openDialog, setOpenDialog] = useState<OpenDialog>();
  const columns = useMemo(() => signingKeyColumns(), []);

  const openGenerate = () => {
    setOpenDialog("generate");
  };
  const openImport = () => {
    setOpenDialog("import");
  };
  const closeOn = (isOpen: boolean) => {
    if (!isOpen) {
      setOpenDialog(undefined);
    }
  };

  return (
    <>
      <PageHeader
        title={m.signingKeys()}
        actions={[
          {
            id: "import",
            element: (
              <Button variant="secondary" icon={IconFileImport} onPress={openImport}>
                {m.signingKeyImport()}
              </Button>
            ),
            isVisible: canImport,
          },
          {
            id: "generate",
            element: (
              <Button icon={IconPlus} onPress={openGenerate}>
                {m.signingKeyGenerate()}
              </Button>
            ),
            isVisible: canGenerate,
          },
        ]}
      />
      <DataTable
        label={m.signingKeys()}
        columns={columns}
        rows={signingKeys}
        isLoading={isLoading}
        getRowId={(key) => key.id}
        getRowHref={(key) => routeHref("/signing-keys/$id", { id: key.id })}
        emptyState={
          <DataTableEmptyState icon={IconSignature} message={m.signingKeysEmpty()}>
            <div className={styles.emptyActions}>
              {canImport && (
                <Button variant="secondary" onPress={openImport}>
                  {m.signingKeyImport()}
                </Button>
              )}
              {canGenerate && (
                <Button variant="secondary" onPress={openGenerate}>
                  {m.signingKeyGenerate()}
                </Button>
              )}
            </div>
          </DataTableEmptyState>
        }
        {...search}
      />
      {canGenerate && (
        <GenerateSigningKeyDialog
          canCreate={{ description: canCreateDescription, expiresAt: canCreateExpiry }}
          isOpen={openDialog === "generate"}
          onOpenChange={closeOn}
        />
      )}
      {canImport && (
        <ImportSigningKeyDialog
          canCreateDescription={canCreateDescription}
          isOpen={openDialog === "import"}
          onOpenChange={closeOn}
        />
      )}
    </>
  );
}
