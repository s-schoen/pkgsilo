// Tests against real package clients: apt, dnf, dnf5, zypper and yum run in containers and read repositories that the
// app serves on the host, as they read them in production. They need Docker, take minutes on the first run while the
// images download, and are skipped by `go test -short` (`task test:short`). Run them alone with
//
//	go test -run TestClients -v ./feature/index/
//
// and one client with, for example, -run TestClients/zypper. The packages they install are in testdata/clients,
// built by its build.sh.

package index_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"uuid"

	"github.com/moby/moby/api/types/container"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"

	packageapi "pkgsilo/feature/package/api"
	"pkgsilo/test/apitest"
	"pkgsilo/test/apptest"
)

// source is a distribution as a client's configuration names it.
type source struct {
	// id names the source in the client's configuration: its files, its repository ID and its credentials.
	id string
	// repoURL is the URL of the repository under /repos, such as http://host:port/repos/name, without a slash at the
	// end.
	repoURL string
	// repo and dist are the names of the repository and the distribution.
	repo, dist string
	// apiKey is the API key that the client sends as the password of Basic authentication, or empty for none.
	apiKey string
	// signed tells whether the repository has a signing key, whose public key the client then imports and checks
	// the index with; otherwise the client trusts the repository unsigned.
	signed bool
}

// packageClient is a package client in a container image, with the shell scripts that drive it.
type packageClient struct {
	name, image string
	// format is the format of the repositories that it reads, deb or rpm.
	format string
	// prepare removes the image's own sources, so that the client reads nothing but pkgsilo.
	prepare string
	// reset removes every source that configure added and hello, so that the next source starts from scratch.
	reset string
	// configure returns the script that adds the source, as the snippets of the UI's Use tab do.
	configure func(s source) string
	// update returns the script that fetches the source's index anew, which fails if the client can't read it.
	update func(s source) string
	// install installs hello, or upgrades it to the newest version that the sources hold.
	install string
	// installed prints the installed version of hello.
	installed string
}

// clients are the package clients that TestClients runs.
var clients = []packageClient{
	{
		name: "apt", image: "debian:trixie-slim", format: "deb",
		prepare: "rm -f /etc/apt/sources.list /etc/apt/sources.list.d/*; mkdir -p /etc/apt/keyrings",
		reset: "rm -rf /etc/apt/sources.list.d/* /etc/apt/auth.conf.d/* /etc/apt/keyrings/* /var/lib/apt/lists/*; " +
			"dpkg --purge hello >/dev/null 2>&1; true",
		configure: func(s source) string {
			var script strings.Builder
			trust := "Trusted: yes"
			if s.apiKey != "" {
				// apt uses an entry without a scheme for https only.
				script.WriteString("printf 'machine " + s.repoURL + "/\\nlogin token\\npassword " + s.apiKey +
					"\\n' >/etc/apt/auth.conf.d/" + s.id + ".conf\n")
				script.WriteString("chmod 600 /etc/apt/auth.conf.d/" + s.id + ".conf\n")
			}
			if s.signed {
				keyring := "/etc/apt/keyrings/" + s.repo + ".asc"
				script.WriteString("/usr/lib/apt/apt-helper download-file " + s.repoURL + "/key.asc " + keyring + "\n")
				trust = "Signed-By: " + keyring
			}
			script.WriteString("printf 'Types: deb\\nURIs: " + s.repoURL + "\\nSuites: " + s.dist +
				"\\nComponents: main\\n" + trust + "\\n' >/etc/apt/sources.list.d/" + s.id + ".sources\n")

			return script.String()
		},
		update:    func(source) string { return "apt-get update -o Acquire::Retries=0" },
		install:   "DEBIAN_FRONTEND=noninteractive apt-get install -y hello",
		installed: "dpkg-query --show --showformat '${Version}' hello",
	},
	dnfClient("dnf", "rockylinux/rockylinux:9"),
	dnfClient("dnf5", "fedora:43"),
	{
		name: "yum", image: "centos:7", format: "rpm",
		prepare:   "rm -f /etc/yum.repos.d/*",
		reset:     "rm -f /etc/yum.repos.d/*; rpm --erase hello >/dev/null 2>&1; yum clean all >/dev/null; true",
		configure: func(s source) string { return yumRepo("/etc/yum.repos.d/", s, "") },
		update:    func(source) string { return "yum -y makecache" },
		install:   "yum -y install hello && yum -y update hello",
		installed: rpmInstalled,
	},
	{
		name: "zypper", image: "opensuse/leap:15.6", format: "rpm",
		prepare: "rm -f /etc/zypp/repos.d/*",
		reset: "rm -f /etc/zypp/repos.d/* /etc/zypp/credentials.d/*; rpm --erase hello >/dev/null 2>&1; " +
			"zypper --non-interactive clean --all >/dev/null; true",
		configure: func(s source) string {
			var script strings.Builder
			query := ""
			if s.apiKey != "" {
				query = "?credentials=" + s.id
				script.WriteString("mkdir -p /etc/zypp/credentials.d\n")
				script.WriteString("printf 'username=token\\npassword=" + s.apiKey + "\\n' >/etc/zypp/credentials.d/" +
					s.id + "\n")
				script.WriteString("chmod 600 /etc/zypp/credentials.d/" + s.id + "\n")
			}
			script.WriteString(yumRepo("/etc/zypp/repos.d/", s, query))

			return script.String()
		},
		update: func(s source) string {
			return "zypper --non-interactive --gpg-auto-import-keys refresh --force " + s.id
		},
		install:   "zypper --non-interactive install hello && zypper --non-interactive update hello",
		installed: rpmInstalled,
	},
}

// rpmInstalled prints the installed version of hello, for the clients of rpm.
const rpmInstalled = "rpm --query --queryformat '%{VERSION}-%{RELEASE}' hello"

// dnfClient returns the client dnf of the image, dnf4 or dnf5, which take the same commands.
func dnfClient(name, image string) packageClient {
	return packageClient{
		name: name, image: image, format: "rpm",
		prepare:   "rm -f /etc/yum.repos.d/*",
		reset:     "rm -f /etc/yum.repos.d/*; rpm --erase hello >/dev/null 2>&1; dnf clean all >/dev/null; true",
		configure: func(s source) string { return yumRepo("/etc/yum.repos.d/", s, "") },
		update:    func(source) string { return "dnf -y makecache --refresh" },
		install:   "dnf -y install hello && dnf -y upgrade hello",
		installed: rpmInstalled,
	}
}

// yumRepo returns the script that writes the .repo file of the source into dir, as dnf, yum and zypper read it, with
// the query appended to the baseurl. The packages aren't signed, so only the index is checked.
func yumRepo(dir string, s source, query string) string {
	lines := []string{
		"[" + s.id + "]",
		"name=" + s.id,
		"baseurl=" + s.repoURL + "/dists/" + s.dist + "/" + query,
		"enabled=1",
		"metadata_expire=0",
		// Fedora's dnf5 skips a repository that it can't read unless told otherwise.
		"skip_if_unavailable=0",
		"gpgcheck=0",
		"pkg_gpgcheck=0",
	}
	if s.signed {
		lines = append(lines, "repo_gpgcheck=1", "gpgkey="+s.repoURL+"/key.asc"+query)
	} else {
		lines = append(lines, "repo_gpgcheck=0")
	}
	if s.apiKey != "" && query == "" {
		lines = append(lines, "username=token", "password="+s.apiKey)
	}

	return "printf '" + strings.Join(lines, "\\n") + "\\n' >" + dir + s.id + ".repo\n"
}

// TestClients installs packages with each real package client, in a container of its own, from repositories of its
// own that the app serves on the host:
//
//  1. Import a signing key and create the repository <client>-signed linked to it, with the distributions stable and
//     public, and the repository <client>-unsigned with stable. Upload hello 1.0-1 into each distribution, and
//     permit the anonymous principal repository:pull on <client>-signed's public.
//  2. Signed, with Basic authentication: the client imports key.asc, updates and installs hello 1.0-1, yum and
//     zypper too, which send their credentials only after a 401.
//  3. The swap: upload hello 1.1-1 into stable, which builds a new index version. The client updates and upgrades
//     hello to 1.1-1. Meanwhile, apt fetched the Packages index by hash, and yum fetched the package with the
//     literal .. of its location.
//  4. Unsigned, with Basic authentication: the client trusts the repository, updates and installs hello 1.0-1.
//  5. Public, without credentials: the client imports key.asc, updates and installs hello 1.0-1.
//  6. Private, without credentials: the update fails, and the app answered 401.
func TestClients(t *testing.T) {
	t.Parallel()
	api := apptest.New(t)
	key := importSigningKey(t, api)

	requests := &requestLog{}
	server := httptest.NewServer(requests.wrap(api.Handler()))
	t.Cleanup(server.Close)
	serverURL, err := url.Parse(server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(serverURL.Port())
	require.NoError(t, err)
	reposURL := "http://" + testcontainers.HostInternal + ":" + serverURL.Port() + "/repos/"
	apiKey := api.Header().Get("X-Api-Key")

	for _, client := range clients {
		t.Run(client.name, func(t *testing.T) {
			t.Parallel()
			api := api.For(t)
			ctr := startClient(t, client, port)

			// 1. Create.
			signed := createRepository(api, client.name+"-signed", client.format, &key.ID)
			unsigned := createRepository(api, client.name+"-unsigned", client.format, nil)
			api.Post(signed.distributions, `{"name":"stable"}`).AssertStatus(http.StatusCreated)
			api.Post(signed.distributions, `{"name":"public"}`).AssertStatus(http.StatusCreated)
			api.Post(unsigned.distributions, `{"name":"stable"}`).AssertStatus(http.StatusCreated)
			hello := uploadFixture(t, api, signed, client.format, "1.0-1", "stable")
			api.Post(signed.pkgs+"/publications", `{"distribution":"public","publish":["`+hello.String()+`"]}`).
				AssertStatus(http.StatusNoContent)
			uploadFixture(t, api, unsigned, client.format, "1.0-1", "stable")
			addPolicy(t, api, `permit (principal == Anonymous::"anonymous", action == Action::"repository:pull",
				resource == Repository::"`+signed.id.String()+`") when { context.distribution == "public" };`)

			signedStable := source{
				id: client.name + "-signed-stable", repoURL: reposURL + client.name + "-signed",
				repo: client.name + "-signed", dist: "stable", apiKey: apiKey, signed: true,
			}

			// 2. Signed, with Basic authentication.
			ctr.installFrom(t, signedStable, "1.0-1")

			// 3. The swap.
			swapped := requests.mark()
			uploadFixture(t, api, signed, client.format, "1.1-1", "stable")
			ctr.run(t, client.update(signedStable))
			ctr.run(t, client.install)
			assert.Equal(t, "1.1-1", ctr.run(t, client.installed))
			switch client.name {
			case "apt":
				assert.True(t, requests.served(swapped, "/repos/apt-signed/dists/stable/main/binary-all/by-hash/SHA256/"),
					"apt fetched no Packages index by hash")
			case "yum":
				assert.True(t, requests.served(swapped, "/repos/yum-signed/dists/stable/../../pool/"),
					"yum fetched no package through ..")
			}

			// 4. Unsigned.
			ctr.installFrom(t, source{
				id: client.name + "-unsigned-stable", repoURL: reposURL + client.name + "-unsigned",
				repo: client.name + "-unsigned", dist: "stable", apiKey: apiKey,
			}, "1.0-1")

			// 5. Public.
			ctr.installFrom(t, source{
				id: client.name + "-signed-public", repoURL: signedStable.repoURL,
				repo: signedStable.repo, dist: "public", signed: true,
			}, "1.0-1")

			// 6. Private, without credentials.
			private := signedStable
			private.id, private.apiKey = client.name+"-private", ""
			ctr.run(t, client.reset)
			ctr.run(t, client.configure(private))
			unauthenticated := requests.mark()
			code, output := ctr.exec(t, client.update(private))
			assert.NotEqual(t, 0, code, "the update without credentials succeeded:\n%s", output)
			assert.True(t, requests.answered(unauthenticated, "/repos/"+private.repo+"/dists/stable/", http.StatusUnauthorized),
				"the app answered no 401 to %s", client.name)
		})
	}
}

// uploadFixture uploads the version of hello of the format from testdata/clients into the distribution of the
// repository, and returns its ID.
func uploadFixture(
	t *testing.T, api *apitest.Client, repo testRepository, format, version, distribution string,
) uuid.UUID {
	t.Helper()
	name, contentType := "hello_"+version+"_all.deb", "application/vnd.debian.binary-package"
	if format == "rpm" {
		name, contentType = "hello-"+version+".noarch.rpm", "application/x-rpm"
	}
	content, err := os.ReadFile(filepath.Join("testdata", "clients", name))
	require.NoError(t, err)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, repo.pkgs+"?distribution="+distribution,
		bytes.NewReader(content))
	req.Header.Set("Content-Type", contentType)

	return api.Do(req).DecodeResource[packageapi.PackageResponse](http.StatusCreated).ID
}

// clientContainer is the running container of a package client.
type clientContainer struct {
	packageClient

	ctr testcontainers.Container
}

// startClient starts the container of the client, which reaches the port on the host as testcontainers.HostInternal,
// and prepares it. It's removed at the end of the test.
func startClient(t *testing.T, client packageClient, port int) clientContainer {
	t.Helper()
	ctr, err := testcontainers.Run(t.Context(), client.image,
		testcontainers.WithEntrypoint("sleep", "infinity"),
		testcontainers.WithHostPortAccess(port),
		// Rootless Podman can't lower the oom_score_adj of an exec'd process below that of its API service, which
		// it gives the container by default; any higher value works on Docker and Podman alike.
		testcontainers.WithHostConfigModifier(func(hc *container.HostConfig) { hc.OomScoreAdj = 1000 }),
	)
	testcontainers.CleanupContainer(t, ctr)
	require.NoError(t, err, "start %s", client.image)

	c := clientContainer{packageClient: client, ctr: ctr}
	c.run(t, client.prepare)

	return c
}

// installFrom removes every source and hello, adds the source, updates, installs hello and asserts that the version is
// installed.
func (c clientContainer) installFrom(t *testing.T, s source, version string) {
	t.Helper()
	c.run(t, c.reset)
	c.run(t, c.configure(s))
	c.run(t, c.update(s))
	c.run(t, c.install)
	assert.Equal(t, version, c.run(t, c.installed), "the installed version of hello from %s", s.id)
}

// run runs the script in the container, stops the test if it fails, and returns its output without surrounding
// space.
func (c clientContainer) run(t *testing.T, script string) string {
	t.Helper()
	code, output := c.exec(t, script)
	require.Equal(t, 0, code, "exit code of\n%s\nin %s, whose output is:\n%s", script, c.name, output)

	return strings.TrimSpace(output)
}

// exec runs the script in the container and returns its exit code and output, stdout and stderr combined.
func (c clientContainer) exec(t *testing.T, script string) (code int, output string) {
	t.Helper()
	code, reader, err := c.ctr.Exec(t.Context(), []string{"sh", "-c", script}, tcexec.Multiplexed())
	require.NoError(t, err, "run in %s:\n%s", c.name, script)
	out, err := io.ReadAll(reader)
	require.NoError(t, err)

	return code, string(out)
}

// requestLog records the requests that the app answers to the clients.
type requestLog struct {
	mu       sync.Mutex
	requests []loggedRequest
}

// loggedRequest is a request of a requestLog: its literal target, such as the .. that yum sends, and the status of
// the answer.
type loggedRequest struct {
	target string
	status int
}

// wrap returns the handler h, recording every request into the log.
func (l *requestLog) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		h.ServeHTTP(recorder, r)
		l.mu.Lock()
		defer l.mu.Unlock()
		l.requests = append(l.requests, loggedRequest{target: r.RequestURI, status: recorder.status})
	})
}

// mark returns the position of the next request in the log, for served and answered.
func (l *requestLog) mark() int {
	l.mu.Lock()
	defer l.mu.Unlock()

	return len(l.requests)
}

// served tells whether the app answered a request since the mark for a target that starts with the prefix with 200.
func (l *requestLog) served(mark int, prefix string) bool {
	return l.answered(mark, prefix, http.StatusOK)
}

// answered tells whether the app answered a request since the mark for a target that starts with the prefix with the
// status.
func (l *requestLog) answered(mark int, prefix string, status int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.requests[mark:] {
		if strings.HasPrefix(r.target, prefix) && r.status == status {
			return true
		}
	}

	return false
}

// statusRecorder is a ResponseWriter that records the status of the answer.
type statusRecorder struct {
	http.ResponseWriter

	status int
}

// WriteHeader records the status and writes it.
func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// Unwrap returns the wrapped ResponseWriter, for http.ResponseController.
func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}
