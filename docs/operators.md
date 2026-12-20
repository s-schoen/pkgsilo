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
   sudo apt install ./pkgsilo_0.1.0_linux_amd64.deb
   ```

2. Set `DATABASE_URL` in `/etc/pkgsilo/pkgsilo.env`, with the characters of the password that are special in a URL percent-encoded:

   ```sh
   DATABASE_URL=postgres://pkgsilo:<password>@localhost:5432/pkgsilo?sslmode=disable
   ```

3. Start the service, now and at every boot:

   ```sh
   sudo systemctl enable --now pkgsilo
   ```

4. Take the bootstrap key from the journal, and go on with [First start](#first-start):

   ```sh
   sudo journalctl -u pkgsilo --output cat | grep '"api_key"'
   ```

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

### Run the migrate commands

The [`migrate` commands](#migrations) need the configuration and the user of the service, which `systemd-run` gives them:

```sh
sudo systemd-run --quiet --pipe --wait --collect --uid=pkgsilo \
  --property=EnvironmentFile=/etc/pkgsilo/pkgsilo.env /usr/bin/pkgsilo migrate status
```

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

On its first start, against a database without identities, pkgsilo creates:

- the identity `admin`, with no password;
- the group `administrators`, with `admin` as its member, and a policy that grants the group everything;
- an API key of `admin` that never expires, the bootstrap key.

It logs the bootstrap key once, at warn level, as `api_key` in the message `created identity admin with an api key that never expires`.
The key can't be retrieved later.

There is no default password and no password in the environment.
To log in as `admin` with a password, reset its password with the bootstrap key, here in bash:

```bash
export PKGSILO_URL=https://pkgsilo.example.com
export PKGSILO_KEY=psk_...   # the bootstrap key from the log

# The ID of admin, the only identity so far.
ADMIN_ID=$(curl -s -H "X-API-Key: $PKGSILO_KEY" "$PKGSILO_URL/api/v1/identities" | jq -r '.data[0].id')

# Prompts for the password and pipes it through the printf builtin, so that it stays out of the shell
# history and of every process's arguments.
read -rsp 'Password: ' PASSWORD; echo
printf '%s' "$PASSWORD" | jq -Rs '{newPassword: .}' |
  curl -s -X PUT -H "X-API-Key: $PKGSILO_KEY" -H "Content-Type: application/json" --data-binary @- \
    "$PKGSILO_URL/api/v1/identities/$ADMIN_ID/password"
unset PASSWORD
```

The `administrators` policy lets its members reset any password, their own included, without the current one.
Afterwards, create an API key of your own and delete the bootstrap key.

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

Several instances may start at once on a database that has been in use: one of them migrates, and the others wait for it, for up to 5 minutes, then fail.
On the first start ever, start a single instance: it also creates the `admin` identity, at which all but one of several would fail until they're restarted.

The ports open only after the migrations, so probes fail while they run, and nothing limits how long they take.
A strict liveness probe would kill the server during a long migration, which rolls back and begins anew at the next start.
In Kubernetes, use a startup probe on `GET /api/v1/health` that allows for the longest migration, since the liveness probe only begins after it.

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

## Passwords

- An identity has at most one password, which an administrator sets with `PUT /api/v1/identities/{identityID}/password`.
  Nobody can give themselves a first password.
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
- A session expires after `SESSION_IDLE_TIMEOUT` without a request (default `1h`) or `SESSION_MAX_AGE` after its login (default `24h`), whichever comes first.
  Both take Go durations, such as `15m` or `12h`, and the defaults are the limits of NIST SP 800-63B-4 for AAL2.
  The last use is written at most once a minute, so the idle timeout is accurate to about a minute.
- Expired sessions are deleted at the next login; there is no background job.
- The web UI must be served on the same origin as the API.
  State-changing requests that a browser sends from another site are rejected, and there is no CORS with credentials.
- Logging in needs HTTPS: [turn on TLS](#tls) in pkgsilo, or run it behind a proxy that terminates TLS.
  `Strict-Transport-Security` is opt-in, see [HSTS](#hsts).
  Browsers accept the `Secure` cookie on `http://localhost` without TLS.
- Rejected logins are logged at info level as `login rejected`, with the reason `unknown` (no such identity, or no password) or `invalid` (wrong password) and the `identity_id` if the identity exists.
  The username and the password are never logged.
  Logins are counted in `pkgsilo.authn.attempts` with the method `password`.
  There is no brute-force limit yet beyond the cost of the password hash.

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
