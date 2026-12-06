import IconCalendarPlus from "@tabler/icons-react/icons/IconCalendarPlus";
import IconCpu from "@tabler/icons-react/icons/IconCpu";
import IconFile from "@tabler/icons-react/icons/IconFile";
import IconFingerprint from "@tabler/icons-react/icons/IconFingerprint";
import IconUser from "@tabler/icons-react/icons/IconUser";
import IconUserPlus from "@tabler/icons-react/icons/IconUserPlus";
import IconWeight from "@tabler/icons-react/icons/IconWeight";
import IconWorld from "@tabler/icons-react/icons/IconWorld";

import { CopyButton } from "@/components/ui/copy-button";
import { Link } from "@/components/ui/link";
import { PropertyItem, PropertyList } from "@/components/ui/property-list";
import { RelativeTime } from "@/components/ui/relative-time";
import { IdentityReference } from "@/features/identities/components/identity-reference.tsx";
import { formatFileSize } from "@/features/packages/utils/file-size.ts";
import { homepageHref, packageFileHref } from "@/features/packages/utils/package-links.ts";
import { m } from "@/paraglide/messages.js";
import { getLocale } from "@/paraglide/runtime.js";

import type { PackageResponse } from "@/api/gen/client/model/packageResponse.ts";

import styles from "@/features/packages/components/package-properties.module.css";

type PackagePropertiesProps = {
  // The repository that holds the package, whose API path its file's link names.
  repositoryId: string;
  pkg: PackageResponse;
  // Whether the user may download the file (usePackagePermissions().of(pkg).canDownload).
  canDownload: boolean;
};

// A package's properties in its page's sidebar: its architecture, its file's name, which downloads
// the file where canDownload allows it, its size, its SHA-256 with a button that copies it, its
// maintainer, its homepage, which links out where it's an http or https URL, and who uploaded it
// and when. A field that the actor can't read is absent, and its row with it; an empty maintainer
// or homepage, which the file didn't state, says that it's empty.
export function PackageProperties({ repositoryId, pkg, canDownload }: PackagePropertiesProps) {
  const { architecture, filename, size, sha256, maintainer, homepage, createdBy, createdAt } = pkg;
  const homepageLink = homepage === undefined ? undefined : homepageHref(homepage);

  return (
    <PropertyList>
      {architecture !== undefined && (
        <PropertyItem icon={IconCpu} label={m.packageArchitecture()}>
          {architecture}
        </PropertyItem>
      )}
      {filename !== undefined && (
        <PropertyItem icon={IconFile} label={m.packageFilename()}>
          {canDownload ? (
            <Link
              href={packageFileHref(repositoryId, pkg.id)}
              download={filename}
              aria-label={m.packageDownload({ filename })}
            >
              {filename}
            </Link>
          ) : (
            filename
          )}
        </PropertyItem>
      )}
      {size !== undefined && (
        <PropertyItem icon={IconWeight} label={m.packageSize()}>
          {formatFileSize(size, getLocale())}
        </PropertyItem>
      )}
      {sha256 !== undefined && (
        <PropertyItem icon={IconFingerprint} label={m.packageSha256()}>
          <span className={styles.hash}>
            <code className={styles.hashValue}>{sha256}</code>
            <CopyButton value={sha256} label={m.packageSha256Copy()} />
          </span>
        </PropertyItem>
      )}
      {maintainer !== undefined && (
        <PropertyItem icon={IconUser} label={m.packageMaintainer()}>
          {maintainer || undefined}
        </PropertyItem>
      )}
      {homepage !== undefined && (
        <PropertyItem icon={IconWorld} label={m.packageHomepage()}>
          {homepageLink === undefined ? (
            homepage || undefined
          ) : (
            <Link href={homepageLink} target="_blank" rel="noreferrer">
              {homepage}
            </Link>
          )}
        </PropertyItem>
      )}
      {createdBy !== undefined && (
        <PropertyItem icon={IconUserPlus} label={m.packageCreatedBy()}>
          <IdentityReference id={createdBy} />
        </PropertyItem>
      )}
      {createdAt !== undefined && (
        <PropertyItem icon={IconCalendarPlus} label={m.packageCreatedAt()}>
          <RelativeTime date={createdAt} />
        </PropertyItem>
      )}
    </PropertyList>
  );
}
