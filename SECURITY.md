# Security Policy

## Supported Versions

Only the [latest release](https://github.com/s-schoen/pkgsilo/releases/latest) gets security fixes, always in a new release.
From the day a new release is out, the one before it gets none, and no fix is backported.

So upgrade to the latest release to get a fix.
Only a new major version breaks things; the release notes say what to do before you move to one.

## Reporting a Vulnerability

Report suspected security vulnerabilities through GitHub private vulnerability reporting:

<https://github.com/s-schoen/pkgsilo/security/advisories/new>

Do not open public GitHub issues for suspected security vulnerabilities.

## What to Include

Helpful reports include:

- A description of the vulnerability.
- Steps to reproduce or a proof of concept.
- The affected code path, configuration, or deployment scenario.
- The expected impact.
- Known mitigations or workarounds, if any.

## What Happens Next

pkgsilo is a hobby project with one maintainer, so there are no guaranteed response or fix times.
Reports are taken seriously and handled as soon as time allows, usually like this:

1. The report is investigated, and you hear whether it's confirmed.
2. A confirmed vulnerability is fixed in a private fork that belongs to the advisory.
3. The fix is published in a new release, together with the advisory.
4. The advisory credits you for the report, unless you don't want it.

Please keep the details private until the advisory is published, or until you hear that the report isn't a vulnerability.

## Published Vulnerabilities

Vulnerabilities in pkgsilo are published as [security advisories](https://github.com/s-schoen/pkgsilo/security/advisories) of this repository, and in the notes of the release that fixes them.

## Known Vulnerabilities and Scanner Findings

A known vulnerability of medium severity or higher that affects pkgsilo, in its own code or in a dependency, is fixed as soon as time allows, before other work.

Scanners check the code and the dependencies, and these findings should be resolved before the next release:

- **Dependencies:** a known vulnerability of medium ("moderate") severity or higher, or a license that doesn't let pkgsilo stay under the MIT license.
  A pull request may not add a dependency with either.
- **pkgsilo's own code:** any finding of golangci-lint, and a finding of CodeQL with high or critical security severity.

A finding that doesn't affect pkgsilo, such as a vulnerability in a function that it never calls, is dismissed with the reason instead of fixed.

## Non-Security Issues

Please use regular GitHub issues for:

- General bugs without a security impact.
- Dependency update requests without a known exploitable vulnerability.
- Scanner findings without a plausible impact explanation.
- Questions, support requests, or feature requests.
