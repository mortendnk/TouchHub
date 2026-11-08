# Security

TouchHub runs in a home network and talks to SoundTouch speakers that only speak plain HTTP. Please keep that in mind when you deploy it:

- Do not expose port 8000 to the internet. For access from outside use a VPN, or a reverse proxy with HTTPS and its own authentication (see [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md)).
- The speakers fetch streams, the announcement gong and music files without credentials. Music files are served through signed links, the folder itself is not browsable without an API key or web login.
- Firmware is never offered to a speaker without an explicit approval for that device and file.

## Reporting a vulnerability

Please report security problems privately through GitHub's "Report a vulnerability" (Security tab of this repository) instead of a public issue. Include the version (`touchhub-cli --version` or `/health`) and steps to reproduce. You will get an answer within a week.
