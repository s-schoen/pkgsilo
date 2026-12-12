import { describe, expect, it } from "vitest";

import { clientSetups } from "@/features/repositories/utils/client-setup.ts";

import type { ClientSetupOptions } from "@/features/repositories/utils/client-setup.ts";

const deb: ClientSetupOptions = {
  origin: "https://pkgs.example.com",
  repository: "internal",
  format: "deb",
  distribution: "bookworm",
  signed: true,
  apiKey: "<API key>",
};

const rpm: ClientSetupOptions = {
  ...deb,
  repository: "internal-el9",
  format: "rpm",
  distribution: "el9",
};

describe("clientSetups", () => {
  it("sets up apt for a signed deb repository: key, deb822 source with Signed-By, credentials", () => {
    expect(clientSetups(deb)).toEqual([
      {
        client: "apt",
        steps: [
          {
            kind: "key",
            text:
              "sudo install -d -m 0755 /etc/apt/keyrings\n" +
              "sudo curl -fsSL -u 'token:<API key>' -o /etc/apt/keyrings/internal.asc https://pkgs.example.com/repos/internal/key.asc\n",
          },
          {
            kind: "source",
            path: "/etc/apt/sources.list.d/internal.sources",
            text:
              "Types: deb\n" +
              "URIs: https://pkgs.example.com/repos/internal\n" +
              "Suites: bookworm\n" +
              "Components: main\n" +
              "Signed-By: /etc/apt/keyrings/internal.asc\n",
          },
          {
            kind: "credentials",
            path: "/etc/apt/auth.conf.d/internal.conf",
            text:
              "machine https://pkgs.example.com/repos/internal/\n" +
              "login token\n" +
              "password <API key>\n",
          },
        ],
      },
    ]);
  });

  it("trusts an unsigned deb repository instead of downloading a key", () => {
    const [apt] = clientSetups({ ...deb, signed: false });
    const source = apt.steps.find(({ kind }) => kind === "source")?.text;

    expect(apt.steps.map(({ kind }) => kind)).toEqual(["source", "credentials"]);
    expect(source).toContain("Trusted: yes\n");
    expect(source).not.toContain("Signed-By");
  });

  it("sets up dnf with the credentials in the .repo file, and zypper with a credentials file", () => {
    const [dnf, zypper] = clientSetups(rpm);

    expect(dnf).toEqual({
      client: "dnf",
      steps: [
        {
          kind: "source",
          path: "/etc/yum.repos.d/internal-el9-el9.repo",
          text:
            "[internal-el9-el9]\n" +
            "name=internal-el9 el9\n" +
            "baseurl=https://pkgs.example.com/repos/internal-el9/dists/el9/\n" +
            "enabled=1\n" +
            "gpgcheck=0\n" +
            "repo_gpgcheck=1\n" +
            "gpgkey=https://pkgs.example.com/repos/internal-el9/key.asc\n" +
            "username=token\n" +
            "password=<API key>\n",
        },
      ],
    });
    expect(zypper).toEqual({
      client: "zypper",
      steps: [
        {
          kind: "credentials",
          path: "/etc/zypp/credentials.d/internal-el9-el9",
          text: "username=token\npassword=<API key>\n",
        },
        {
          kind: "source",
          path: "/etc/zypp/repos.d/internal-el9-el9.repo",
          text:
            "[internal-el9-el9]\n" +
            "name=internal-el9 el9\n" +
            "baseurl=https://pkgs.example.com/repos/internal-el9/dists/el9/?credentials=internal-el9-el9\n" +
            "enabled=1\n" +
            "gpgcheck=0\n" +
            "repo_gpgcheck=1\n" +
            "gpgkey=https://pkgs.example.com/repos/internal-el9/key.asc?credentials=internal-el9-el9\n" +
            "pkg_gpgcheck=0\n" +
            "autorefresh=1\n",
        },
      ],
    });
  });

  it("turns the index check off for an unsigned rpm repository", () => {
    for (const setup of clientSetups({ ...rpm, signed: false })) {
      const source = setup.steps.find(({ kind }) => kind === "source")?.text ?? "";
      expect(source).toContain("repo_gpgcheck=0\n");
      expect(source).not.toContain("gpgkey=");
    }
  });
});
