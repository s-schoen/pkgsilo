import type { RepositoryResponseFormat } from "@/api/gen/client/model/repositoryResponseFormat.ts";

// The package clients that the Use tab sets up: apt for a deb repository, dnf (and yum) and zypper
// for an rpm one.
export type PackageClient = "apt" | "dnf" | "zypper";

// What a step of a client's setup does: download the public key, write a file of the client's
// configuration, or write the file with the credentials.
export type ClientSetupStepKind = "key" | "source" | "credentials";

// One step of a client's setup: a command to run (path undefined), or the content of the file at
// path.
export type ClientSetupStep = {
  kind: ClientSetupStepKind;
  path?: string;
  text: string;
};

export type ClientSetup = { client: PackageClient; steps: Array<ClientSetupStep> };

export type ClientSetupOptions = {
  // The origin that serves pkgsilo, as window.location.origin gives it, such as
  // https://pkgs.example.com.
  origin: string;
  repository: string;
  format: RepositoryResponseFormat;
  distribution: string;
  // Whether the distribution's index is signed, so that clients check it with key.asc.
  signed: boolean;
  // What stands for the API key in the snippets: a placeholder, never a real key.
  apiKey: string;
};

// The username that the clients send with the API key as the password: the server takes any, and
// the docs use token.
const username = "token";

// How to set up the package clients of a distribution, as the repo-serve PRD's A14 lays them out:
// apt for a deb repository; dnf, which yum on EL7 reads too, and zypper for an rpm one. Each step
// is a command or a file's content, built from origin and the names, with apiKey standing for the
// API key. An unsigned distribution's clients trust it without a signature.
export function clientSetups(options: ClientSetupOptions): Array<ClientSetup> {
  return options.format === "deb"
    ? [{ client: "apt", steps: aptSteps(options) }]
    : [
        { client: "dnf", steps: dnfSteps(options) },
        { client: "zypper", steps: zypperSteps(options) },
      ];
}

// The URL of the repository under /repos/, without a trailing slash.
function repositoryURL({ origin, repository }: ClientSetupOptions): string {
  return `${origin}/repos/${repository}`;
}

// The lines of a file, each ended by a line break, as the clients write them.
function file(lines: ReadonlyArray<string>): string {
  return `${lines.join("\n")}\n`;
}

// apt's setup: the public key into /etc/apt/keyrings, which a deb822 source's Signed-By names,
// since Debian 11 doesn't take an inline key, and the credentials in /etc/apt/auth.conf.d, whose
// machine names the scheme, as apt matches an entry without one to https only.
function aptSteps(options: ClientSetupOptions): Array<ClientSetupStep> {
  const { repository, distribution, signed, apiKey } = options;
  const url = repositoryURL(options);
  const keyring = `/etc/apt/keyrings/${repository}.asc`;
  return [
    ...(signed
      ? [
          {
            kind: "key" as const,
            text: file([
              "sudo install -d -m 0755 /etc/apt/keyrings",
              `sudo curl -fsSL -u '${username}:${apiKey}' -o ${keyring} ${url}/key.asc`,
            ]),
          },
        ]
      : []),
    {
      kind: "source",
      path: `/etc/apt/sources.list.d/${repository}.sources`,
      text: file([
        "Types: deb",
        `URIs: ${url}`,
        `Suites: ${distribution}`,
        "Components: main",
        signed ? `Signed-By: ${keyring}` : "Trusted: yes",
      ]),
    },
    {
      kind: "credentials",
      path: `/etc/apt/auth.conf.d/${repository}.conf`,
      text: file([`machine ${url}/`, `login ${username}`, `password ${apiKey}`]),
    },
  ];
}

// The id of an rpm source, which names its .repo file, its section and zypper's credentials file.
function rpmSourceId({ repository, distribution }: ClientSetupOptions): string {
  return `${repository}-${distribution}`;
}

// The lines of a .repo file that the dnf and zypper sources share: the section, the baseurl with
// query, and the checks. The packages aren't signed by pkgsilo, so only the index is checked, with
// key.asc, where it's signed.
function rpmRepoLines(options: ClientSetupOptions, query: string): Array<string> {
  const { repository, distribution, signed } = options;
  const url = repositoryURL(options);
  return [
    `[${rpmSourceId(options)}]`,
    `name=${repository} ${distribution}`,
    `baseurl=${url}/dists/${distribution}/${query}`,
    "enabled=1",
    "gpgcheck=0",
    ...(signed ? ["repo_gpgcheck=1", `gpgkey=${url}/key.asc${query}`] : ["repo_gpgcheck=0"]),
  ];
}

// dnf's setup, which yum on EL7 reads too: a .repo file with the credentials in it.
function dnfSteps(options: ClientSetupOptions): Array<ClientSetupStep> {
  return [
    {
      kind: "source",
      path: `/etc/yum.repos.d/${rpmSourceId(options)}.repo`,
      text: file([
        ...rpmRepoLines(options, ""),
        `username=${username}`,
        `password=${options.apiKey}`,
      ]),
    },
  ];
}

// zypper's setup: the credentials in a file of their own, which the .repo file's URLs name with
// ?credentials=.
function zypperSteps(options: ClientSetupOptions): Array<ClientSetupStep> {
  const id = rpmSourceId(options);
  return [
    {
      kind: "credentials",
      path: `/etc/zypp/credentials.d/${id}`,
      text: file([`username=${username}`, `password=${options.apiKey}`]),
    },
    {
      kind: "source",
      path: `/etc/zypp/repos.d/${id}.repo`,
      text: file([
        ...rpmRepoLines(options, `?credentials=${id}`),
        "pkg_gpgcheck=0",
        "autorefresh=1",
      ]),
    },
  ];
}
