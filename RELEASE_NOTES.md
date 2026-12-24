This release focuses on some security updates:

- `OIDC_ISSUER_URL` must start with `https://`, even if the provider is on the same machine. LANCensus otherwise doesn't start.
- `Cross-Origin-Resource-Policy` set to **same-origin**
- A device on your network could fill the memory and the database with false answers to a scan
- A port scan works only for an address in the scanned subnet
- Deployments with no password/OIDC enabled must have `APP_URL` set
- HTTP request headers are limited to 64 KB
