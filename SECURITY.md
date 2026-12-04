# Security Policy

## Supported Versions

Security fixes are provided for the latest release only. Please reproduce the
issue on the latest release before reporting; older releases are not supported.

## Reporting a Vulnerability

Report suspected vulnerabilities privately through GitHub Security Advisories:

<https://github.com/la5nta/pat/security/advisories/new>

Do not open a public issue or discuss the vulnerability publicly until we agree
that disclosure is appropriate. If you cannot use GitHub, contact the
maintainer through the [pat-users](https://groups.google.com/group/pat-users)
list and ask for a private channel without including exploit details.

Please include the Pat version or commit, your OS and architecture, a
description of the issue and its impact, and steps to reproduce or a minimal
proof of concept.

Please write reports in your own words. Do not use an AI tool to write the
report for you. If an AI tool helped you find the bug, disclose that and verify
the finding before submitting.

Pat is maintained by volunteers. Reports are handled on a best-effort basis,
with no guaranteed response or fix timeline.

## Scope

This covers vulnerabilities in Pat itself, including the CLI, web interface,
message handling, and session protocols. Report dependency issues upstream
unless Pat's own code makes them exploitable. Out of scope: physical access,
compromised hosts or credentials, social engineering, and unsupported versions.

Issues that require a non-default configuration, such as exposing the HTTP
server to an untrusted network, may be treated as lower priority.
