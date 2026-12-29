import IconFileImport from "@tabler/icons-react/icons/IconFileImport";
import IconPlus from "@tabler/icons-react/icons/IconPlus";
import IconSignature from "@tabler/icons-react/icons/IconSignature";
import { useLiveQuery } from "@tanstack/react-db";
import { getRouteApi } from "@tanstack/react-router";
import { useMemo, useState } from "react";

import { EditorButton } from "@/components/editor-button/editor-button.tsx";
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
import { onDemand } from "@/lib/on-demand.ts";
import { m } from "@/paraglide/messages.js";
import { routeHref } from "@/utils/route-href.ts";

import type { MarkdownEditor } from "@/components/form/markdown-editor.tsx";
import type { ComponentProps } from "react";

import styles from "@/features/signing-keys/components/signing-keys-page.module.css";

// CodeMirror is large, and most visits only read the list. The buttons of both dialogs share it.
const markdownEditor = onDemand(async () => import("@/components/form/markdown-editor.tsx"));

const route = getRouteApi("/_authenticated/signing-keys/");

// Which of the two dialogs is open, if any.
type OpenDialog = "generate" | "import" | undefined;

type OpenDialogButtonProps = {
  // The button's text: a message.
  children: string;
  variant?: ComponentProps<typeof Button>["variant"];
  icon?: ComponentProps<typeof Button>["icon"];
  // Whether the dialog has the description, whose editor the button then loads before it opens it.
  hasDescription: boolean;
  // Opens the dialog, with the editor if it has the description.
  onOpen: (editor?: typeof MarkdownEditor) => void;
};

// A button that opens one of the dialogs: at once, or with the description's editor once that has
// loaded.
function OpenDialogButton({ hasDescription, onOpen, ...props }: OpenDialogButtonProps) {
  return hasDescription ? (
    <EditorButton
      {...props}
      editor={markdownEditor}
      onPress={(module) => {
        onOpen(module.MarkdownEditor);
      }}
    />
  ) : (
    <Button
      {...props}
      onPress={() => {
        onOpen();
      }}
    />
  );
}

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
  // The description's editor, once a button has loaded it.
  const [LoadedEditor, setLoadedEditor] = useState<typeof MarkdownEditor>();
  const DescriptionEditor = canCreateDescription ? LoadedEditor : undefined;
  const columns = useMemo(() => signingKeyColumns(), []);

  const openGenerate = (editor?: typeof MarkdownEditor) => {
    setLoadedEditor(() => editor);
    setOpenDialog("generate");
  };
  const openImport = (editor?: typeof MarkdownEditor) => {
    setLoadedEditor(() => editor);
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
              <OpenDialogButton
                variant="secondary"
                icon={IconFileImport}
                hasDescription={canCreateDescription}
                onOpen={openImport}
              >
                {m.signingKeyImport()}
              </OpenDialogButton>
            ),
            isVisible: canImport,
          },
          {
            id: "generate",
            element: (
              <OpenDialogButton
                icon={IconPlus}
                hasDescription={canCreateDescription}
                onOpen={openGenerate}
              >
                {m.signingKeyGenerate()}
              </OpenDialogButton>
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
                <OpenDialogButton
                  variant="secondary"
                  hasDescription={canCreateDescription}
                  onOpen={openImport}
                >
                  {m.signingKeyImport()}
                </OpenDialogButton>
              )}
              {canGenerate && (
                <OpenDialogButton
                  variant="secondary"
                  hasDescription={canCreateDescription}
                  onOpen={openGenerate}
                >
                  {m.signingKeyGenerate()}
                </OpenDialogButton>
              )}
            </div>
          </DataTableEmptyState>
        }
        {...search}
      />
      {canGenerate && (
        <GenerateSigningKeyDialog
          DescriptionEditor={DescriptionEditor}
          canCreateExpiry={canCreateExpiry}
          isOpen={openDialog === "generate"}
          onOpenChange={closeOn}
        />
      )}
      {canImport && (
        <ImportSigningKeyDialog
          DescriptionEditor={DescriptionEditor}
          isOpen={openDialog === "import"}
          onOpenChange={closeOn}
        />
      )}
    </>
  );
}
