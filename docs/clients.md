# Installing from pkgsilo

pkgsilo serves every distribution of a repository to apt, dnf, yum and zypper under `/repos/`.
The "Use" tab of a distribution's page in the web UI shows the snippets of this guide with your server's address and the names filled in.

The examples use the server `https://pkgs.example.com`, the repository `internal` and its distribution `stable`.
Replace `<API key>` with one of your API keys, which you create on your identity's page in the web UI or with `POST /api/v1/identities/{id}/api-keys`.

## What's served

| Path                                       | What it is                                                         |
| ------------------------------------------ | ------------------------------------------------------------------ |
| `/repos/{repository}/dists/{distribution}/` | The distribution's index: apt's `InRelease`, or rpm's `repodata/`. |
| `/repos/{repository}/pool/…`               | The package files that the indexes point to.                       |
| `/repos/{repository}/key.asc`              | The public key of the repository's signing key, armored.           |

For an rpm repository, a distribution's `baseurl` is `/repos/{repository}/dists/{distribution}/`.
apt reads the component `main` of a distribution, which holds every package published into it.

## Authentication

Package clients authenticate with HTTP Basic authentication: an API key is the password, and the username can be anything; the snippets use `token`.
The key's identity needs `repository:pull` on the repository, for the distribution; the `administrators` policy grants it.
For any other identity or group, create a policy: "Use a template" on the page of a new policy in the web UI writes it, with the template "Pull a private distribution".
Over the API, send this source to `POST /api/v1/policies`:

```cedar
permit (
  principal == Identity::"<identity id>",
  action == Action::"repository:pull",
  resource == Repository::"<repository id>"
) when { context.distribution == "stable" };
```

- For the members of a group, use `principal in Group::"<group id>"`.
- Leave out the `when` clause to permit every distribution of the repository, including future ones.
- The policy doesn't let the identity see the repository in the web UI or the API.

curl and scripts can send the key in `X-API-Key` instead.

- apt, dnf and dnf5 send the credentials with every request.
- yum on EL7 and zypper send them only after the server answers `401`, which pkgsilo does for every request without credentials that it doesn't serve to everyone.
- An identity that may not pull a distribution gets `404`, as if it didn't exist.

Keep the files with the credentials readable by root only, as the snippets do with `chmod 600`.

## apt (Debian, Ubuntu)

Download the public key of a signed repository:

```sh
sudo install -d -m 0755 /etc/apt/keyrings
sudo curl -fsSL -u 'token:<API key>' -o /etc/apt/keyrings/internal.asc https://pkgs.example.com/repos/internal/key.asc
```

Add the repository as `/etc/apt/sources.list.d/internal.sources`:

```text
Types: deb
URIs: https://pkgs.example.com/repos/internal
Suites: stable
Components: main
Signed-By: /etc/apt/keyrings/internal.asc
```

`Signed-By` names the key's file rather than holding the key inline, which Debian 11's apt can't read.

Store the credentials in `/etc/apt/auth.conf.d/internal.conf`, then `sudo chmod 600` it:

```text
machine https://pkgs.example.com/repos/internal/
login token
password <API key>
```

apt matches a `machine` without a scheme to `https` only, so the entry names the scheme.
Then `sudo apt update` and install as usual.

## dnf and yum (Fedora, RHEL, Rocky Linux, CentOS)

Add the repository as `/etc/yum.repos.d/internal-stable.repo`, then `sudo chmod 600` it, since it holds the API key:

```ini
[internal-stable]
name=internal stable
baseurl=https://pkgs.example.com/repos/internal/dists/stable/
enabled=1
gpgcheck=0
repo_gpgcheck=1
gpgkey=https://pkgs.example.com/repos/internal/key.asc
username=token
password=<API key>
```

The same file works for dnf4, dnf5 and yum on EL7.
`repo_gpgcheck=1` checks the signature of the index, whose checksums cover every package.
pkgsilo doesn't sign the packages themselves, so `gpgcheck=0` skips their signatures; set `gpgcheck=1` and import your own key if you sign your packages before uploading them.
On the first update, dnf asks to import the key from `gpgkey`; check its fingerprint against the one the signing key's page shows.

## zypper (openSUSE, SUSE Linux Enterprise)

zypper keeps the credentials in a file of their own, `/etc/zypp/credentials.d/internal-stable`, which `sudo chmod 600` makes readable by root only:

```text
username=token
password=<API key>
```

Add the repository as `/etc/zypp/repos.d/internal-stable.repo`, whose URLs name the credentials file with `?credentials=`:

```ini
[internal-stable]
name=internal stable
baseurl=https://pkgs.example.com/repos/internal/dists/stable/?credentials=internal-stable
enabled=1
gpgcheck=0
repo_gpgcheck=1
gpgkey=https://pkgs.example.com/repos/internal/key.asc?credentials=internal-stable
pkg_gpgcheck=0
autorefresh=1
```

Then `sudo zypper refresh`, which asks to trust the key; `--gpg-auto-import-keys` trusts it without asking.

## Public distributions

A distribution is public when a policy permits the anonymous principal `repository:pull` on it.
Clients then read it without credentials: leave out the credentials file, the `username` and `password` lines, `?credentials=` and curl's `-u`.
The template "Make a distribution public" on the page of a new policy in the web UI writes that policy; over the API, send its source to `POST /api/v1/policies`:

```cedar
permit (
  principal == Anonymous::"anonymous",
  action == Action::"repository:pull",
  resource == Repository::"<repository id>"
) when { context.distribution == "stable" };
```

- Leave out the `when` clause to make every distribution of the repository public.
- Only a policy that names `Anonymous` opens anything to requests without credentials; a policy whose `principal` is unconstrained doesn't.
- A request without credentials for a private distribution answers `401`, the same as one for a repository that doesn't exist.
- The public key is served to everyone who may pull any distribution of the repository.

## Unsigned repositories

A repository without a linked signing key is served unsigned: apt gets only `Release`, rpm clients no `repomd.xml.asc`.
Clients can't tell that its packages come from pkgsilo, so link a signing key wherever you can.

- **apt** refuses an unsigned repository unless its source says `Trusted: yes` in place of `Signed-By`.
- **dnf, yum and zypper** need `repo_gpgcheck=0` in place of `repo_gpgcheck=1`, and no `gpgkey`.

## Changing or removing a repository's key

Linking, changing or unlinking a repository's signing key re-signs every distribution of the repository at once, and clients check the new index against the key they have.

- **Unlinking a key breaks apt:** a source that was signed and becomes unsigned fails with "no longer signed", even with `Trusted: yes`.
  Every apt client needs its source changed to `Trusted: yes` and its lists of the repository removed (`/var/lib/apt/lists/`) before it updates again.
- **Changing keys needs the new public key on every client first.**
  Get it from the new signing key's page, or as `publicKey` of `GET /api/v1/signing-keys/{id}`:
  - apt: before you link the key, save it as a second file, such as `/etc/apt/keyrings/internal-new.asc`, and list both files in `Signed-By`, separated by a space; drop the old one after the change.
  - dnf, yum and zypper: `key.asc` serves the new key once it's linked, and they ask to import it from `gpgkey` on their next update; `dnf -y` and `zypper --gpg-auto-import-keys` import it without asking, so check its fingerprint before you rely on them.
- Extending a key's expiry needs nothing on the clients: the existing signatures verify again.
- While a repository's key has expired, its distributions can't change: publishing, unpublishing and deleting packages answer `422 signing-key-expired` until the key is extended or unlinked.

## Things to know

- A change is live for clients when its request returns: every publish, unpublish or delete builds a new, signed index in the same transaction.
- pkgsilo keeps the current index and the two before it, so a client in the middle of an update still finds the files it started with.
  Three changes to one distribution within the seconds of one `apt update` can make apt fail with a hash mismatch; the next update succeeds.
- dnf caches the index for 48 hours by default (`metadata_expire`), so a deleted package can answer `404` until `dnf --refresh` or the cache expires.
- A distribution can be limited to the highest versions of each package.
  A publish then deletes older versions that no other distribution holds, so a client whose index is from before it gets a `404` for them: run `apt update` or `dnf --refresh`, and install again.
- Policies on single packages, such as `package:download` or a `forbid` on a package's name, don't govern client reads: a distribution's index is built once for every client, and whoever may pull a distribution may download everything it lists.
