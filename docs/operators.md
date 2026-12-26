# Operating pkgsilo

pkgsilo reads its configuration from the environment; `.env.example` lists every variable with its meaning.

## Debian package

The package from the [releases page](https://github.com/s-schoen/pkgsilo/releases) runs pkgsilo as the systemd service `pkgsilo`, under the system user of the same name.
It needs systemd, and a PostgreSQL 18 database on this host or another one.

### PostgreSQL 18

Debian 13 ships PostgreSQL 17, which is too old.
The PostgreSQL project's [APT repository](https://wiki.postgresql.org/wiki/Apt) has version 18 for Debian and Ubuntu:

```sh
sudo apt install postgresql-common
sudo /usr/share/postgresql-common/pgdg/apt.postgresql.org.sh
sudo apt install postgresql-18
```

Create a role and a database for pkgsilo; the first command asks for the role's password:

```sh
sudo -u postgres createuser --pwprompt pkgsilo
sudo -u postgres createdb --owner pkgsilo pkgsilo
```

### Install

1. Install the downloaded file; the `./` tells apt that it's a file:

   ```sh
   sudo apt install ./pkgsilo_1.0.0_linux_amd64.deb
   ```

2. Set `DATABASE_URL` in `/etc/pkgsilo/pkgsilo.env`, with the characters of the password that are special in a URL percent-encoded:

   ```sh
   DATABASE_URL=postgres://pkgsilo:<password>@localhost:5432/pkgsilo?sslmode=disable
   ```

3. Start the service, now and at every boot:

   ```sh
   sudo systemctl enable --now pkgsilo
   ```

4. Create an administrator, who logs in with the password that this asks for:

   ```sh
   sudo systemd-run --quiet --pty --pipe --wait --collect --uid=pkgsilo \
     --property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /usr/bin/pkgsilo identity create admin --admin
   ```

   [First start](#first-start) has the details, and how to go on.

If the service doesn't come up, `sudo journalctl -u pkgsilo` says why.
It tries again every 5 seconds, for example until its database is reachable.

### Configuration file

`/etc/pkgsilo/pkgsilo.env` holds the whole configuration, and only root can read it.
The first installation creates it with a generated `API_KEY_PEPPER` and `SIGNING_KEY_SECRET`: keep a copy of it, apart from the database backups (see [Signing key secret](#signing-key-secret)).
Run `sudo systemctl restart pkgsilo` after a change.

No upgrade changes the file.
Settings that a new version adds appear in its template, `/usr/share/pkgsilo/pkgsilo.env`, and have their defaults until you add them to your file.
In bash, this compares the two without printing any value, such as a secret:

```bash
names='s/^# //; s/=.*//'
diff <(sudo sed "$names" /etc/pkgsilo/pkgsilo.env) <(sed "$names" /usr/share/pkgsilo/pkgsilo.env)
```

### Upgrade the package

**Back up before `apt install`,** since it restarts a running service at once, and the new version then migrates the database.

1. Back up the database and the storage directory (see [Storage and backups](#storage-and-backups)).
2. Install the new file with `sudo apt install ./pkgsilo_<version>_linux_amd64.deb`.
3. Watch the journal, with `sudo journalctl -u pkgsilo -f`, for `server started`.
   apt succeeds even if the new version fails to start.

A service that was stopped stays stopped: start it with `sudo systemctl start pkgsilo`.
With several instances on one database, stop all of them first, as [Upgrading](#upgrading) says.
After an upgrade from 0.1.0, [delete its API key `bootstrap`](#upgrading-from-010).

### Run the migrate and identity commands

The [`migrate` commands](#migrations) and the [`identity` commands](#the-identity-commands) need the configuration and the user of the service, which `systemd-run` gives them:

```sh
sudo systemd-run --quiet --pipe --wait --collect --uid=pkgsilo \
  --property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /usr/bin/pkgsilo migrate status
```

The `identity` commands need `--pty` as well, since they ask for a password:

```sh
sudo systemd-run --quiet --pty --pipe --wait --collect --uid=pkgsilo \
  --property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /usr/bin/pkgsilo identity set-password admin
```

With `--pipe` alone, Ctrl-C at the prompt ends only `systemd-run`: the command keeps waiting for the password, and the terminal no longer shows what you type.
With both, Ctrl-C ends the command, and piped input still works.

### Go back to an older package

This is [Going back to an older version](#going-back-to-an-older-version) with the package.
The newer version has to revert its migrations before the older one replaces it:

1. Unpack the older package next to the installed one, and run its `migrate status`, which shows the version to revert to:

   ```sh
   sudo dpkg-deb --extract ./pkgsilo_<older>_linux_amd64.deb /opt/pkgsilo-older
   sudo systemd-run --quiet --pipe --wait --collect --uid=pkgsilo \
     --property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /opt/pkgsilo-older/usr/bin/pkgsilo migrate status
   ```

2. Stop the service with `sudo systemctl stop pkgsilo`.
3. Back up the database and the storage directory.
4. Revert the migrations with the installed, newer version, which **deletes the data** that they added:

   ```sh
   sudo systemd-run --quiet --pipe --wait --collect --uid=pkgsilo \
     --property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /usr/bin/pkgsilo migrate down --to <version>
   ```

5. Install the older package, and start the service:

   ```sh
   sudo apt install --allow-downgrades ./pkgsilo_<older>_linux_amd64.deb
   sudo systemctl start pkgsilo
   sudo rm -r /opt/pkgsilo-older
   ```

### Move the storage directory

The packages are in `/var/lib/pkgsilo`.
`STORAGE_DIR` can be any other directory that belongs to `pkgsilo`, except below `/usr`, `/etc`, `/home`, `/root` and `/tmp`, which the service can't write to or doesn't see:

```sh
sudo systemctl stop pkgsilo
sudo install -d -o pkgsilo -g pkgsilo -m 0750 /srv/pkgsilo
sudo cp -a /var/lib/pkgsilo/. /srv/pkgsilo/
sudo sed -i 's|^STORAGE_DIR=.*|STORAGE_DIR=/srv/pkgsilo|' /etc/pkgsilo/pkgsilo.env
sudo systemctl start pkgsilo
```

Delete the files in `/var/lib/pkgsilo` once the service works with the new directory.

### Uninstall

`sudo apt remove pkgsilo` stops and disables the service.
It keeps the configuration, the packages and the user `pkgsilo`, so that installing the package again and enabling the service goes on where it stopped.

`sudo apt purge pkgsilo` keeps them too, and prints where they are: the database may live on, and its private signing keys are lost without the `SIGNING_KEY_SECRET` in the configuration.
Once you need neither the database nor its backups anymore, delete `/etc/pkgsilo`, the storage directory, the database and the user yourself.

## First start

pkgsilo creates no identity by itself.
While there is none, it logs a warning at every start that nobody can log in.
Create an administrator with the command `identity create`, which asks for a password:

- With the Debian package:

  ```sh
  sudo systemd-run --quiet --pty --pipe --wait --collect --uid=pkgsilo \
    --property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /usr/bin/pkgsilo identity create admin --admin
  ```

- In a container:

  ```sh
  docker exec -it <container> pkgsilo identity create admin --admin
  ```

Then log in to the web UI as `admin`, and create an API key on the page of the identity.
Over the API, `POST /api/v1/sessions` logs in and `POST /api/v1/identities/me/api-keys` creates the key; the [quickstart](../README.md#quickstart) does both with curl.

### The identity commands

| Command | What it does |
| --- | --- |
| `pkgsilo identity create <username>` | Creates an identity with a password, which has no special rights. `--display-name <name>` sets its display name, which is otherwise the username; `--admin` makes it an administrator. |
| `pkgsilo identity set-password <username>` | Sets the password of an identity without asking for the current one, also a first one. It ends every session of the identity; its API keys stay valid. A disabled identity stays disabled, which the command warns about. |
| `pkgsilo identity disable <username>` | [Disables](#disabling-identities) an identity and ends its sessions. |
| `pkgsilo identity enable <username>` | Enables a disabled identity. |

- They work on the database directly, so they need no login: whoever can read `DATABASE_URL` can run them.
  They read `ENV` and `LOG_LEVEL` too, and no other variable.
- They may run while the server does, which sees the change at the next request.
- They never migrate, and refuse to run while migrations are pending: start the server first, or run [`pkgsilo migrate up`](#migrations).
- On any error, they exit with the code 1 and change nothing.
  `create` fails if the username is taken, with `--admin` too: it never promotes an existing identity.
  To do that, add the identity to the administrators' group in the web UI or over the API.
- `disable` and `enable` succeed if the identity already is in that state, and say so.

### What `--admin` does

The new identity joins the group that the policy `administrators` grants everything.
What else happens depends on that policy:

| The policy `administrators` | What `--admin` does |
| --- | --- |
| is as pkgsilo created it | Adds the identity to the policy's group, even if the group was renamed. |
| is missing, as on a new database | Creates the policy for the group `administrators`, and the group if it's missing too. |
| is as pkgsilo created it, but its group was deleted | Replaces the policy with one for the group `administrators`, and creates the group if it's missing. |
| was edited, even if only by a comment | Fails and changes nothing, unless `--replace-policy` is given too, which **replaces the policy** in the same way. |

Replacing an edited policy can take rights from others: if it names a group that isn't called `administrators` anymore, the members of that group lose what it granted them at their next request.
The error names such groups.
To keep the policy, create the identity without `--admin`, and add it to a group that has the rights in the web UI or over the API.

Whenever the policy is replaced, the old source is printed to stderr: save it if you need it, since pkgsilo keeps no history of policies.
Control characters and invisible ones are printed as escapes, such as `\u{1b}`.
A created or replaced policy grants everything to all members that the group `administrators` already has, too.

### Passwords from scripts

Without a terminal, the commands need `--password-stdin`, and then read the password from the first line of stdin.
No option or environment variable takes the password itself, since it would show up in process lists, the shell history or the metadata of the container.
For example, in a script that runs as root, with the password in a file that only root can read:

```sh
systemd-run --quiet --pty --pipe --wait --collect --uid=pkgsilo \
  --property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /usr/bin/pkgsilo identity create admin --admin \
  --password-stdin </root/pkgsilo-admin-password
```

In a container, `docker exec` needs `-i` for it, without `-t`:

```sh
docker exec -i <container> pkgsilo identity create admin --admin --password-stdin </root/pkgsilo-admin-password
```

## Getting back in

### Lost password

Set a new password, here with the Debian package:

```sh
sudo systemd-run --quiet --pty --pipe --wait --collect --uid=pkgsilo \
  --property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /usr/bin/pkgsilo identity set-password admin
```

and in a container:

```sh
docker exec -it <container> pkgsilo identity set-password admin
```

If the command warns that the identity is disabled, the new password doesn't log in yet: run `pkgsilo identity enable admin` in the same way.

### No administrator left

If nobody has the rights of an administrator anymore, for example because the policy `administrators` was edited, its group deleted or its last member [disabled](#disabling-identities), create another one with `identity create <username> --admin`.
If the policy was edited, that needs `--replace-policy` as well: [What `--admin` does](#what---admin-does) has the details.
If the last one was only disabled, `identity enable <username>` is enough.

### A policy that locks everyone out

A `forbid` in any policy wins over every `permit`, so one that is too broad locks out administrators too, new ones included.
Delete its policy in the database, with `sudo -u postgres psql pkgsilo` or another client.
Find it first:

```sql
SELECT name, source FROM policies WHERE source LIKE '%forbid%';
```

Then delete it by its name:

```sql
BEGIN;
UPDATE policy_revision SET revision = revision + 1;
DELETE FROM policies WHERE name = '<name>';
COMMIT;
```

Advancing the revision makes every running server load the policies again at its next request; without it, they keep applying the deleted policy.
Both belong in one transaction, so that no server loads the old policies under the new revision.

## TLS

pkgsilo serves plain HTTP by default.
To serve HTTPS, set both variables, or let a proxy in front of pkgsilo terminate TLS:

- `TLS_CERT_FILE` is the path of the certificate chain in PEM, the server's certificate first, then the intermediates.
- `TLS_KEY_FILE` is the path of its private key in PEM, without a passphrase.

`HTTP_ADDR` then serves only HTTPS, for the API, the web UI, `/mcp` and `/repos/`; nothing redirects from HTTP.

- The user that pkgsilo runs as must be able to read both files; for the Debian package, that's `pkgsilo`.
- The service of the Debian package may listen on ports below 1024, such as `HTTP_ADDR=:443`.
  It doesn't see `/home` and `/root`, so the files can't be there.
- pkgsilo reads the files once, when it starts: restart it after each renewal of the certificate.
  It doesn't check or log when the certificate expires.
- If only one variable is set, or the files are missing, unreadable or don't belong together, pkgsilo refuses to start, before it opens the database.
- `/metrics` on `METRICS_ADDR` stays plain HTTP.
- Failed TLS handshakes are logged at warn level, since any client can cause them, such as a port scanner or one that doesn't trust the certificate.

### HSTS

`HSTS_MAX_AGE`, a Go duration of at least `1s`, such as `8760h` for a year, makes browsers use only HTTPS for the host: every response on `HTTP_ADDR` then has `Strict-Transport-Security: max-age=<seconds>`.
It's off by default, because browsers remember it and apply it to every port of the host: `http://<host>:9090/metrics`, for example, stops working in them.

- pkgsilo sends the header only if it terminates TLS itself, and refuses to start if `HSTS_MAX_AGE` is set without the two TLS variables.
  Behind a proxy that terminates TLS, let the proxy send it.
- To withdraw it, set `HSTS_MAX_AGE=1s` and keep serving HTTPS: the new value replaces the remembered one at a browser's next visit.
  Unsetting the variable isn't enough, since browsers then keep the old value until it expires.
  Go back to HTTP only once the browsers have visited: one that hasn't can't reach pkgsilo over HTTP until its old value expires.

## Storage and backups

pkgsilo keeps its objects in PostgreSQL and the files of the packages in the directory `STORAGE_DIR`, which is required.

- pkgsilo creates the directory if it's missing and refuses to start unless it can write in it.
- `GET /api/v1/health` checks this too, by creating and removing an empty file in the subdirectory `tmp`: it answers 503 with the component `storage` as `unhealthy` when that fails or takes longer than 2 seconds, and the log has the cause.
  A full disk usually goes unnoticed, since an empty file still fits, so monitor the free space separately.
- Both images set `STORAGE_DIR=/var/lib/pkgsilo`, owned by user and group 65532, the user the images run as, and declare no volume.
  Mount a named volume there, such as `-v pkgsilo-data:/var/lib/pkgsilo`, which takes the directory's owner from the image, or a host directory owned by 65532 (`chown -R 65532:65532 <dir>`).
  Without a mount, the packages live in the container and are lost with it.
- Files are written to the subdirectory `tmp` and moved into place once complete.
  At every start, pkgsilo removes the files in `tmp` older than a day, left behind by writes that a crash interrupted.
- More than one instance needs the same directory, shared, for example over NFS.
- A backup needs the database and the directory together, taken at about the same time, and a restore needs both from the same backup: the rows refer to the files and the files are useless without the rows.
  Back up the database first, then the directory: a package uploaded in between then leaves only an unused file, not a row without its file.
  A restore needs `SIGNING_KEY_SECRET` as well (see [Signing key secret](#signing-key-secret)).
- `MAX_PACKAGE_SIZE` caps an upload, in bytes, 1 GiB by default.

## Migrations

The binary holds the migrations of the database schema and applies or reverts them itself.
By default, the server applies the pending ones when it starts, before it serves any request, so starting a new version is all that an upgrade needs.

`MIGRATE_ON_START=false` turns that off: the server then refuses to start while migrations are pending, with an error that names them, until `pkgsilo migrate up` has applied them.
Either way, it refuses to start on a database that is [newer than itself](#going-back-to-an-older-version).

The `migrate` commands ignore `MIGRATE_ON_START`.
They need only `DATABASE_URL`, and read `ENV` and `LOG_LEVEL` too:

| Command | What it does |
| --- | --- |
| `pkgsilo migrate up` | Applies every pending migration. |
| `pkgsilo migrate down --to <version>` | Reverts every migration newer than the version, newest first; `--to 0` reverts everything. |
| `pkgsilo migrate status` | Lists the migrations on stdout, with their versions and when each was applied (in UTC), or `pending`. |

- The commands log to stderr, each migration that they apply or revert included, and exit with a non-zero code on any error.
- Each migration runs in a transaction: one that fails or is interrupted leaves nothing behind, and those completed before it stay.
  Run the command again once the cause is fixed.
- Only one `up` or `down` runs at a time on a database; another one waits for up to 5 minutes, then fails.
- **`down` deletes data:** reverting a migration drops the tables and columns that it created, with everything in them.
  It doesn't ask for confirmation.

### Upgrading

1. Back up the database and the storage directory (see [Storage and backups](#storage-and-backups)).
2. Stop every instance of pkgsilo.
   Rolling updates aren't supported across a migration: an old instance may fail on the new schema, and refuses to start again once the database is migrated.
3. Start the new version, and watch its log for `applied migration` and then `server started`.

Several instances may start at once, on an empty database too: one of them migrates, and the others wait for it, for up to 5 minutes, then fail.

The ports open only after the migrations, so probes fail while they run, and nothing limits how long they take.
A strict liveness probe would kill the server during a long migration, which rolls back and begins anew at the next start.
In Kubernetes, use a startup probe on `GET /api/v1/health` that allows for the longest migration, since the liveness probe only begins after it.

### Upgrading from 0.1.0

The first start of 0.1.0 created the identity `admin` with the API key `bootstrap`, and logged the key.
**The key survives the upgrade:** it never expires, has the rights of an administrator, and may still be in old logs, such as the journal.
Later versions create no such key, and don't delete this one, so delete it yourself:

1. If `admin` has no password yet, set one with [`pkgsilo identity set-password admin`](#lost-password).
   This alone leaves the key valid.
2. Log in to the web UI as `admin`.
   If a script or a package client still uses the key `bootstrap`, create another key for it.
3. Delete the key `bootstrap` on the page of the identity `admin`.

### A separate database role

The server's role needs no right to change the schema if another role migrates:

1. Set `MIGRATE_ON_START=false` for the server.
2. Before each start of a new version, run `pkgsilo migrate up` as a job whose `DATABASE_URL` has the role that owns the tables.
3. Grant the server's role access to those tables, among them `goose_db_version`, from which it reads the applied migrations.

For a job role `pkgsilo_migrate` and a server role `pkgsilo`, run this once as `pkgsilo_migrate`, in pkgsilo's database and before the first migration; it covers the tables of later migrations too:

```sql
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO pkgsilo;
```

For tables that exist already, run this as well:

```sql
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO pkgsilo;
```

`pkgsilo_migrate` itself needs the right to create tables: `GRANT CREATE ON SCHEMA public TO pkgsilo_migrate`, unless it owns the database.

### Going back to an older version

A version of pkgsilo refuses to start on or migrate a database that has migrations it doesn't know, with the error `the database is newer than this version of pkgsilo`, which names the version to revert to.
The older version can't revert them, since it doesn't have them, so use the newer one:

1. Find the newest migration of the older version: run its `pkgsilo migrate status`, and take the version from the error, or from the last line of the table if it prints one.
2. Stop every instance of pkgsilo.
3. Back up the database and the storage directory (see [Storage and backups](#storage-and-backups)).
4. Run `pkgsilo migrate down --to <version>` with the newer version.
5. Start the older version.

With the Debian package, [Go back to an older package](#go-back-to-an-older-package) has the commands.
Restoring a backup from before the upgrade works as well, and loses what changed since.

## Change log

pkgsilo logs every change as one JSON line at info level once it's committed, so that the logs tell who changed what, and when.
A change that is denied or fails logs no such line, nor does one that writes nothing, such as publishing a package into a distribution that already holds it.
A `PUT` or `PATCH` with the values that an object already has logs one, since it updates `updatedBy`, except on a signing key.
Keep the logs for as long as you need that history: pkgsilo stores only the current state.

| `msg` | Attributes besides `identity_id` |
| --- | --- |
| `created identity`, `changed identity`, `deleted identity` | `target_identity_id`, `username` |
| `disabled identity`, `enabled identity` (after the `changed identity` of the same change) | `target_identity_id`, `username` |
| `created administrator` (`pkgsilo identity create --admin`) | `target_identity_id`, `username`, `group_id`, and `policy_source` if it wrote the policy |
| `set password`, `deleted password` | `target_identity_id` |
| `created api key`, `deleted api key` | `target_identity_id`, `target_api_key_id`, `name` |
| `created group`, `changed group`, `deleted group` | `group_id`, `name` |
| `added group member`, `removed group member` | `group_id`, `name`, `target_identity_id` |
| `created policy`, `changed policy`, `deleted policy` | `policy_id`, `name`, `source` (missing if a change left it alone) |
| `created repository`, `changed repository` | `repository_id`, `name`, `signing_key_id` (`none` without one) |
| `deleted repository` | `repository_id`, `name` |
| `created distribution`, `changed distribution` | `repository_id`, `name` (the repository's), `distribution`, `max_versions` (`0` for unlimited) |
| `deleted distribution` | `repository_id`, `name` (the repository's), `distribution` |
| `uploaded package` | `repository_id`, `package_id`, `name`, `version`, `architecture` |
| `published package`, `unpublished package` | those, and `distribution`; an unpublished one also `reason` if a [limit of versions](#limiting-versions) removed it |
| `deleted package` | those of `uploaded package`, `distributions`, which it was published in, and `reason` like `unpublished package` |
| `generated signing key`, `imported signing key`, `deleted signing key` | `signing_key_id`, `fingerprint` |
| `changed signing key` | those, and `name` |
| `changed signing key expiry` | those of `generated signing key`, and `expires_at` (`never` without one) |

- `identity_id` is who made the change.
  The nil UUID, `00000000-0000-0000-0000-000000000000`, is pkgsilo itself, as for the `pkgsilo identity` commands, which log to stderr.
- A request's lines share its `request_id` with the `request` line, which has the client's address.
- Publishing several packages at once logs one line per package.
- `reason` is `max_versions` on the packages that a distribution's limit of versions removed.
  Their `identity_id` is who published the newer version, and `distributions` are those that the limit took the package out of.
  Packages that someone removed by hand have no `reason`.
- Policy lines hold the whole source of the policy, so whoever reads the logs can read the policies.
  Passwords, API keys and private keys are never logged.
- Who published a package into a distribution, and when, is also stored, and shown on the package's page and in `publications` of the API.
  Both are unknown (`null`) for packages published before pkgsilo recorded them.

## Signing key secret

The private signing keys are stored encrypted, under a key derived from `SIGNING_KEY_SECRET`, which is required.

- Generate it once, with `openssl rand -hex 32`, and reuse it on every start: it's used as raw bytes, at least 32 characters.
- A backup needs the database, the storage directory and the secret: without the secret, the private keys in the database can't be decrypted, and losing it loses every one of them.
  Keep the secret apart from the database backups, since together they give the private keys.
- Rotating the secret isn't supported yet: pkgsilo refuses to start if any stored key was encrypted under another secret, with an error that says the secret changed.
  Start it with the previous secret again.
- `POST /api/v1/signing-keys/{id}/export` answers a key's private key, without any passphrase: once exported, a key is only as safe as wherever it went.
  Administrators may export every key; other identities need a policy that permits `signingkey:export`, which reading a key doesn't grant.
- Every export is logged at warn level as `exported signing key`, with the identity, the key's ID and its fingerprint, but never the key.
  That log line is the only record of an export, so keep the logs, and alert on it if exports should be rare.
- No MCP tool imports or exports a key, so that private keys never pass through a model's context.

## Disabling identities

- A disabled identity can't authenticate in any way: no login, no session and no API key, on the API, `/mcp` and `/repos/`.
  It gets a `401` on public distributions too while it sends its key.
- `PATCH /api/v1/identities/{id}` with `{"disabled": true}` disables an identity and with `{"disabled": false}` enables it; `PUT` requires `disabled`, and agents use the MCP tool `identity_update`.
  `disabledAt` says since when an identity is disabled.
- [`pkgsilo identity disable <username>` and `pkgsilo identity enable <username>`](#the-identity-commands) do the same from the command line, also when nobody can log in anymore.
- In the web UI, the ⋯ menu of an identity's page disables and enables it, except for the signed-in identity's own.
  The page of a disabled identity says so, and since when.
  The list of identities and a group's members mark who is disabled, and the list filters by status: `/identities?status=disabled` shows the disabled ones.
- Disabling ends the identity's sessions for good.
  Its password, API keys and group memberships stay, and work again once it's enabled.
- The action is `identity:update:disabled`, which the group `identity:update` includes: a policy that lets identities edit all of themselves or others lets them disable and enable them too.
  To take it away, forbid it, or permit the fields one by one:

  ```cedar
  forbid (principal, action == Action::"identity:update:disabled", resource)
  unless { principal in Group::"<administrators' group id>" };
  ```

- Nothing stops an actor from disabling itself or the last administrator, as with deleting them: see [No administrator left](#no-administrator-left).
- Each change is logged as `disabled identity` or `enabled identity`: see [Change log](#change-log).

## Passwords

- An identity has at most one password, which an administrator sets with `PUT /api/v1/identities/{identityID}/password`.
  Nobody can give themselves a first password.
- `pkgsilo identity set-password <username>` sets one from the command line, also when [nobody can log in anymore](#lost-password).
- The seeded, editable policy `manage-own-password` lets every identity see when its own password was set and change it with `PUT`, giving the current one in `currentPassword`.
- `DELETE` on the same path removes a password; the identity then only uses its API keys.
- Passwords are stored as Argon2id hashes, each of which takes 19 MiB of memory.
  At most as many hashes run at once as Go uses cores (`GOMAXPROCS`).
- No MCP tool sets a password, so that plaintext passwords never pass through a model's context.

## Sessions

- A browser logs in with `POST /api/v1/sessions`, taking `{username, password}`, and gets the cookie `__Host-session` (Secure, HttpOnly, SameSite=Strict), which lasts `SESSION_MAX_AGE` (a `Max-Age`), so that it outlasts a restart of the browser.
  Closing the browser doesn't log out: on a shared machine, log out in the web UI.
  The cookie authenticates the routes under `/api/v1`, never `/mcp`.
  An API key wins when a request carries both.
- `GET /api/v1/sessions/current` returns the caller's session, and `DELETE` on the same path logs out.
  No policy governs these or logging in, so that no policy can block a logout.
- `GET /api/v1/identities/{identityID}/sessions` lists the sessions of an identity, `me` for the caller's own, and `GET` and `DELETE` on `/api/v1/identities/{identityID}/sessions/{id}` return and end one.
  An ended session's cookie stops working at once.
  Each session tells when it was created, last used and ends at the latest, and the IP address and user agent of its login; later addresses aren't tracked.
  No response holds a session's token.
- Policies govern these with the actions `session:read`, `session:read:<field>` and `session:delete` on the entity type `Session`, whose `resource.owner` is the identity.
  Reading an identity's sessions also needs `identity:read` on the identity.
- In the web UI, the Sessions tab of an identity's page lists its sessions, the last used first, and ends one or several.
  It marks the current session, which only signing out ends.
  It leaves out sessions that the policies don't let the user read, though those still work.
- Agents use the MCP tools `session_list` and `session_delete`, under the same policies.
- The seeded, editable policy `manage-own-sessions` lets every identity see and end its own sessions.
  Upgrading adds it to an existing database, unless a policy already has that name.
- A policy that permits the action group `read` on every resource shows the sessions of everyone, with their IP addresses and user agents.
  To keep those to the administrators and the identity itself, forbid reading them:

  ```cedar
  forbid (
      principal,
      action in [Action::"session:read:clientIp", Action::"session:read:userAgent"],
      resource is Session
  ) unless { principal in Group::"<administrators' group id>" || resource.owner == principal };
  ```

- A session expires after `SESSION_IDLE_TIMEOUT` without a request (default `1h`) or `SESSION_MAX_AGE` after its login (default `24h`), whichever comes first.
  Both take Go durations, such as `15m` or `12h`, and the defaults are the limits of NIST SP 800-63B-4 for AAL2.
  The last use is written at most once a minute, so the idle timeout is accurate to about a minute.
- Expired sessions are deleted at the next login; there is no background job.
  Until then they are left out of the lists and answered like missing ones.
- The web UI must be served on the same origin as the API.
  State-changing requests that a browser sends from another site are rejected, and there is no CORS with credentials.
- Logging in needs HTTPS: [turn on TLS](#tls) in pkgsilo, or run it behind a proxy that terminates TLS.
  `Strict-Transport-Security` is opt-in, see [HSTS](#hsts).
  Browsers accept the `Secure` cookie on `http://localhost` without TLS.
- Rejected logins are logged at info level as `login rejected`, with the reason `unknown` (no such identity, or no password), `invalid` (wrong password) or `disabled` (correct password of a disabled identity) and the `identity_id` if the identity exists.
  The username and the password are never logged.
  A session or an API key of a disabled identity is rejected too: `authentication rejected`, with the reason `disabled`.
  Logins are counted in `pkgsilo.authn.attempts` with the method `password`, and rejected ones with the same reasons.
  There is no brute-force limit yet beyond the cost of the password hash.

## Limiting versions

Every version of a package stays until someone deletes it, so storage and indexes grow with every build that CI publishes.
A distribution's `maxVersions`, set when it's created or later with `PATCH /api/v1/repositories/{id}/distributions/{name}`, limits how many versions of each package it holds; `0`, the default, keeps all of them.

- The limit counts per name and architecture, and keeps the highest versions, as dpkg or rpm compares them, not the latest published ones.
- It applies whenever a package is newly published into the distribution, in the same transaction, and only to the versions of that package.
  Setting or lowering the limit removes nothing by itself, and a package that nobody publishes anymore keeps its versions.
- A version past the limit is taken out of the distribution.
  If no other distribution of the repository holds it, it's **deleted for good**, with its file.
  Packages that are in no distribution are never touched.
- A publish or upload of a version that the distribution wouldn't keep answers `409 version-too-old`, and changes nothing.
  Running an old pipeline again can answer this, once its version was removed.
- Whoever may publish a package triggers the cleanup, without the right to unpublish or delete: whoever set the limit allowed it.
  Setting one needs `repository:updateDistribution`, also when creating the distribution, so permit that action only to those who may decide that old versions get deleted.
- Raising the limit or turning it off also protects versions from a publish that is still waiting for its turn.
  A publish that has started to clean up finishes with the limit it found.
- The [change log](#change-log) names every version removed, with the `reason` `max_versions`.

Before you set one, know that:

- A client whose index is from before a cleanup gets a `404` for a version deleted by it, until it refreshes the index.
  A limit of 2 or more avoids that for clients that install the newest version.
- With a limit on `testing`, a version can be deleted before anyone promotes it to `stable`.
- Going back to an older version means uploading it again, if it was deleted, and raising the limit if the distribution wouldn't keep it.

## Serving repositories

Package clients read the repositories under `/repos/`, on the same listener as the API and the web UI; [the client guide](clients.md) sets them up.

- **Behind a proxy,** forward `/repos/` along with `/api/` and `/` to the same address, and pass on:
  - the `Authorization` header, which carries the clients' Basic credentials, and the `WWW-Authenticate` of `401` answers, which yum on EL7 and zypper wait for before they send theirs;
  - `Range`, `If-Modified-Since`, `If-None-Match` and `HEAD` requests, which clients use to resume and revalidate;
  - paths with `..` in them, or normalise them yourself: yum on EL7 asks for `dists/<dist>/../../pool/…` literally, and pkgsilo normalises it.
- **Caching:** the indexes' entry points (`InRelease`, `Release`, `repomd.xml` and their signatures, `key.asc`) answer `Cache-Control: no-cache`, and the files named by their hash and the packages `max-age=31536000, immutable`.
  The index files carry their SHA-256 as their `ETag`; the entry points have no `Last-Modified`, since two indexes built within one second would share it.
  The immutable files are `public` only where the anonymous principal may pull them, and `private` otherwise, so a shared cache in front of pkgsilo never keeps an authenticated answer.
- **Clocks:** run NTP on every instance.
  apt rejects a `Release` whose `Date` is more than 10 seconds in the future, and pkgsilo never dates a new index before the previous one, so one instance whose clock runs ahead dates the indexes of every instance ahead of it.
- **Public repositories are policies.**
  A request without credentials on `/repos/` acts as the anonymous principal, which only a policy naming `Anonymous` lets pull a distribution; the API, MCP and the web UI always need credentials.
  To find what's public, look for policies with `Anonymous` in their source; to close a repository, delete the policy.
- **Indexes are rebuilt at startup** for every distribution whose index is missing or was built by an older version of pkgsilo.
  A distribution that fails to build, for example because its repository's key expired, is logged at error level as `the index of a distribution failed to build at startup, and stays as it was`; startup goes on.

### Orphaned files

Every change to a distribution writes its new index files under `STORAGE_DIR/<repository id>/index/<distribution>/<version id>/`, and the database refers to them only once the change commits.
pkgsilo keeps the current index version and the two before it, and deletes the files of older ones after the commit.

- A crash between writing the files and the commit, or a delete that fails, leaves files that no row refers to.
  Nothing removes them; they only take space.
- Failed deletes are logged at error level, with the IDs and names that locate the files, as `the files of a dropped index version are left behind`, `a file of an index version that wasn't stored is left behind` or `the index files of a deleted distribution are left behind`.
  Packages log `the file of a deleted package is left behind` and `the file of a package that wasn't stored is left behind` the same way.
- To remove orphaned index files by hand, compare the version directories under a distribution's `index/` with the `id`s of its rows in `index_versions`, and delete the directories that have no row and are older than a day: a change that's still building has written its files but not yet committed its row.
