import IconFile from "@tabler/icons-react/icons/IconFile";
import IconFileOff from "@tabler/icons-react/icons/IconFileOff";
import { useQuery } from "@tanstack/react-query";
import { useId } from "react";

import { Alert } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { CopyButton } from "@/components/ui/copy-button";
import { DataTable, DataTableEmptyState } from "@/components/ui/data-table";
import { RelativeTime } from "@/components/ui/relative-time";
import { distributionIndexQueryOptions } from "@/features/repositories/api/distribution-index-query.ts";
import { isMissingDistribution } from "@/features/repositories/api/repository-distribution-query.ts";
import { SigningKeyReference } from "@/features/signing-keys/components/signing-key-reference.tsx";
import { groupedFingerprint } from "@/features/signing-keys/utils/signing-key-format.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";
import { formatFileSize } from "@/utils/file-size.ts";

import type { IndexResponse } from "@/api/gen/client/model/indexResponse.ts";
import type { IndexResponseFilesItem } from "@/api/gen/client/model/indexResponseFilesItem.ts";
import type { DataTableColumnDef } from "@/components/ui/data-table";

import styles from "@/features/repositories/components/distribution-index.module.css";

// The files that none are, while the index loads.
const noFiles: Array<IndexResponseFilesItem> = [];

// The columns of the index's files: a file icon, the path as the title, and chips for the size and
// the SHA-256's first 12 hex digits, whose card shows the whole digest. The rows keep the API's
// order, by path.
const fileColumns: Array<DataTableColumnDef<IndexResponseFilesItem>> = [
  {
    id: "icon",
    meta: { placement: "leading" },
    cell: () => <IconFile aria-hidden />,
  },
  {
    id: "path",
    accessorKey: "path",
    meta: { label: m.distributionIndexFilePath, placement: "title" },
  },
  {
    id: "size",
    accessorKey: "size",
    meta: { label: m.distributionIndexFileSize, placement: "property" },
    enableGlobalFilter: false,
    cell: ({ row }) => (
      <Badge variant="property">{formatFileSize(row.original.size, getLocale())}</Badge>
    ),
  },
  {
    id: "sha256",
    accessorKey: "sha256",
    meta: { label: m.distributionIndexFileSha256, placement: "property" },
    enableSorting: false,
    cell: ({ row }) => <Badge variant="property">{row.original.sha256.slice(0, 12)}</Badge>,
    preview: {
      content: ({ sha256 }) => <code className={styles.digest}>{sha256}</code>,
    },
  },
];

type DistributionIndexProps = {
  // The repository that holds the distribution.
  repositoryId: string;
  // The distribution's name.
  distribution: string;
};

// The Index tab of a distribution's page: the current version of the index that clients read, from
// distributionIndexQueryOptions, which the route's loader has loaded. It shows the version's
// number, when it was built, the key that signed it with its whole fingerprint, or Unsigned, and
// its files with their sizes and SHA-256, so that the user can check that a change reached the
// clients. A distribution without an index yet says so, and a failure to load it says that too.
export function DistributionIndex({ repositoryId, distribution }: DistributionIndexProps) {
  const {
    data: response,
    error,
    isPending,
  } = useQuery(distributionIndexQueryOptions(repositoryId, distribution));

  if (isPending) {
    return <DistributionIndexFiles files={noFiles} isLoading />;
  }
  if (isMissingDistribution(error)) {
    return <DataTableEmptyState icon={IconFileOff} message={m.distributionIndexMissing()} />;
  }
  if (response === undefined) {
    return <Alert>{m.distributionIndexFailed()}</Alert>;
  }
  return <DistributionIndexDetails index={response.data.data} />;
}

// The version's summary above its files.
function DistributionIndexDetails({ index }: { index: IndexResponse }) {
  const { version, builtAt, signingKeyId, fingerprint, files = noFiles } = index;

  return (
    <div className={styles.panel}>
      <dl className={styles.summary}>
        {version !== undefined && (
          <div className={styles.item}>
            <dt className={styles.label}>{m.distributionIndexVersion()}</dt>
            <dd className={styles.value}>{version}</dd>
          </div>
        )}
        {builtAt !== undefined && (
          <div className={styles.item}>
            <dt className={styles.label}>{m.distributionIndexBuiltAt()}</dt>
            <dd className={styles.value}>
              <RelativeTime date={builtAt} />
            </dd>
          </div>
        )}
        {signingKeyId !== undefined && (
          <div className={styles.item}>
            <dt className={styles.label}>{m.distributionIndexSigningKey()}</dt>
            <dd className={styles.value}>
              {signingKeyId === null ? (
                m.repositoryUnsigned()
              ) : (
                <span className={styles.signer}>
                  <SigningKeyReference id={signingKeyId} />
                  {typeof fingerprint === "string" && (
                    <span className={styles.inline}>
                      <code className={styles.fingerprint}>{groupedFingerprint(fingerprint)}</code>
                      <CopyButton value={fingerprint} label={m.signingKeyCopyFingerprint()} />
                    </span>
                  )}
                </span>
              )}
            </dd>
          </div>
        )}
      </dl>
      <DistributionIndexFiles files={files} />
    </div>
  );
}

// The list of the version's files, or its placeholders while it loads.
function DistributionIndexFiles({
  files,
  isLoading = false,
}: {
  files: Array<IndexResponseFilesItem>;
  isLoading?: boolean;
}) {
  const headingId = useId();

  return (
    <section className={styles.files} aria-labelledby={headingId}>
      <h3 id={headingId} className={styles.heading}>
        {m.distributionIndexFiles()}
      </h3>
      <div className={styles.list}>
        <DataTable
          label={m.distributionIndexFiles()}
          columns={fileColumns}
          rows={files}
          isLoading={isLoading}
          getRowId={(file) => file.path}
          hasDisplayOptions={false}
        />
      </div>
    </section>
  );
}
