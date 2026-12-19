# Security Policy

## Supported versions

Security fixes are prioritized for the latest published Inspect release. Older releases may not receive fixes; upgrade to the latest release when possible.

## Reporting a vulnerability

Please do not report security vulnerabilities through public GitHub issues, discussions or pull requests.

Use [GitHub Private Vulnerability Reporting](https://github.com/aisearchkit/inspector/security/advisories/new) to send a report privately. Include the affected Inspect version, impact, reproduction steps and any relevant sanitized evidence. Do not attach live credentials, API keys or customer data.

If private vulnerability reporting is unavailable, contact the repository maintainers through the contact information listed on the GitHub organization/profile and request a private security-reporting channel. Do not publish exploit details while a report is being coordinated.

## Scope and deployment notes

Inspect connects to search-engine clusters and stores cluster connection settings locally. Treat its database, backups and diagnostic exports as sensitive. Cluster credentials are not encrypted at rest by the application. The web UI does not provide application-level user authentication; keep the default localhost binding or place remote deployments behind a trusted authentication and network boundary.

Please include only the minimum information needed to reproduce a vulnerability. Coordinate disclosure with maintainers before public disclosure.

## Response and disclosure process

1. Maintainers review the report privately, confirm the affected versions and assess impact and exploitability.
2. The reporter and maintainers coordinate a practical remediation and disclosure timeline. The project does not promise a fixed response or patch SLA; handling is best-effort.
3. A fix is prepared privately where feasible, tested against the affected code paths, and released with a security advisory and upgrade guidance.
4. Public disclosure should happen after users have a reasonable opportunity to update. The reporter will be credited unless they prefer to remain anonymous.

Please include a suggested severity and affected release range when known. Do not publish proof-of-concept exploit details before coordinated disclosure.
