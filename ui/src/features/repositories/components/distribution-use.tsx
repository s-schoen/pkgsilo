import { useQuery } from "@tanstack/react-query";
import { useId } from "react";

import { Alert } from "@/components/ui/alert";
import { CopyButton } from "@/components/ui/copy-button";
import { distributionIndexQueryOptions } from "@/features/repositories/api/distribution-index-query.ts";
import { clientSetups } from "@/features/repositories/utils/client-setup.ts";
import { m } from "@/paraglide/messages.js";

import type { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";
import type {
  ClientSetup,
  ClientSetupStep,
  PackageClient,
} from "@/features/repositories/utils/client-setup.ts";

import styles from "@/features/repositories/components/distribution-use.module.css";

// The heading of each client's setup, which names the systems that use it.
const clientLabels: Record<PackageClient, () => string> = {
  apt: m.distributionUseApt,
  dnf: m.distributionUseDnf,
  zypper: m.distributionUseZypper,
};

// What each kind of step does, above its command or file.
const stepLabels: Record<ClientSetupStep["kind"], () => string> = {
  key: m.distributionUseKey,
  source: m.distributionUseSource,
  credentials: m.distributionUseCredentials,
};

type DistributionUseProps = {
  repositoryId: string;
  // The repository's name and format, which the snippets name.
  repositoryName: string;
  format: RepositoryResponseFormat;
  // The distribution's name.
  distribution: string;
  // The key that the repository links, null for none, or undefined where the actor can't read it:
  // whether the distribution is signed, until its index tells.
  signingKeyId: string | null | undefined;
  // The origin that serves pkgsilo, window.location.origin by default.
  origin?: string;
};

// The Use tab of a distribution's page, which the page shows where the actor may pull the
// repository: how to set up the package clients that read the distribution, as commands and files,
// each with a copy button (clientSetups). apt for a deb repository, dnf (and yum) and zypper for an
// rpm one. The snippets hold a placeholder for the API key, never a real one. Whether the
// distribution is signed comes from its current index, which clients read, or else from the
// repository's signing key; an unsigned one is trusted without a signature, which a warning says.
export function DistributionUse({
  repositoryId,
  repositoryName,
  format,
  distribution,
  signingKeyId,
  origin = window.location.origin,
}: DistributionUseProps) {
  const { data: response } = useQuery(distributionIndexQueryOptions(repositoryId, distribution));
  const indexKeyId = response?.data.data.signingKeyId;
  const signed = indexKeyId === undefined ? signingKeyId !== null : indexKeyId !== null;
  const setups = clientSetups({
    origin,
    repository: repositoryName,
    format,
    distribution,
    signed,
    apiKey: m.distributionUseApiKeyPlaceholder(),
  });

  return (
    <div className={styles.panel}>
      <p className={styles.intro}>{m.distributionUseIntro()}</p>
      {!signed && (
        <Alert variant="warning">
          {format === "deb" ? m.distributionUseUnsignedDeb() : m.distributionUseUnsignedRpm()}
        </Alert>
      )}
      {setups.map((setup) => (
        <ClientSection key={setup.client} setup={setup} />
      ))}
    </div>
  );
}

// One client's setup: its heading and its steps, in order.
function ClientSection({ setup }: { setup: ClientSetup }) {
  const headingId = useId();

  return (
    <section className={styles.client} aria-labelledby={headingId}>
      <h3 id={headingId} className={styles.heading}>
        {clientLabels[setup.client]()}
      </h3>
      <ol className={styles.steps}>
        {setup.steps.map((step) => (
          <li key={`${step.kind} ${step.path ?? ""}`} className={styles.step}>
            <Step step={step} />
          </li>
        ))}
      </ol>
    </section>
  );
}

// A step: what it does, the file it writes, if any, and its text with a copy button.
function Step({ step }: { step: ClientSetupStep }) {
  return (
    <>
      <div className={styles.stepHeader}>
        <span className={styles.stepLabel}>
          {stepLabels[step.kind]()}
          {step.path !== undefined && <code className={styles.path}>{step.path}</code>}
        </span>
        <CopyButton
          value={step.text}
          label={
            step.path === undefined
              ? m.distributionUseCopyCommand()
              : m.distributionUseCopyFile({ path: step.path })
          }
        />
      </div>
      {/* oxlint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- The block scrolls, so the keyboard needs to reach it to scroll it (axe's scrollable-region-focusable). */}
      <pre className={styles.code} tabIndex={0}>
        {step.text}
      </pre>
    </>
  );
}
