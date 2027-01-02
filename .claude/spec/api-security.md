# API and security

## API

JSON, under `/api`, compressed unless it is short. Errors have a real status code and `{"error": "..."}`. Reads are `GET`; nothing that changes
state is. When something else failed, such as the inventory, Apprise or a Wake-on-LAN packet, the status is 424 and never a 5xx: a reverse proxy can
replace a 5xx with a redirect to its status page, and the browser then reports that LANCensus can't be reached. A misspelt field in a request
is an error. So is a body that takes longer than a minute to arrive. The browser does the searching, filtering, sorting and counting, from the one
list of devices.

`backend/internal/web/openapi.json` describes all of it, by hand, for the [API page](interface.md#api-page). Change it with the API: the tests compare
it with every route, and with the requests and answers of the other tests.

A port scan answers with a line of JSON for each open port as it is found, `{"checked": 12400}` about once a second with how many ports are
done, then `{"done": true, "saved": true}`. `saved` is false if the device isn't online. Closing the request stops it. Viewers can't scan, but see
the saved ports in the list, as they do every other detail.

`/api/port-scan` is the same scan in the background, of one device or of all that are online, as all ports of all devices can take hours. It has the
progress, and the open ports of every device that was scanned so far. Starting one answers at once (Decided), for one device too. Only the request for
the progress can wait for the end, but at most 45 seconds, as reverse proxies and scripts often give up after a minute. One port scan runs at a time
in all of LANCensus (Decided), also with those of the app, and another is refused. Only the last in the background is kept, in memory. Viewers can see
it, and not start or stop it.

There is no list of the routes here. Read the one you need, such as with
`jq '.paths["/api/devices/{id}"]' backend/internal/web/openapi.json`, and never the whole file. What it leaves out:

- `GET /auth/login` and `GET /auth/callback` are the OpenID Connect sign-in.
- `GET /healthz` answers 200 and `{"status":"OK"}` if the database does, and otherwise 503 with no body, without a sign-in or any details.
- `GET /favicon.ico` is `/favicon` again, as browsers look there when an answer isn't a page, such as `/healthz`.
- `GET /manifest.webmanifest` and `GET /apple-touch-icon.png` give a phone's home screen the app's title and icon.
- `GET /api/status` names a newer version only to administrators. It tells everybody whether there is an Apprise address, but never the address.

## MCP server

`POST /mcp`, for AI agents, only with `MCP_ENABLED` (Decided). Off, the route doesn't exist.

- **It only reads**, except that the administrator key can scan the network, and start and stop a port scan (Decided), and has few tools with short
  answers, as a model has to read all of an answer: no raw copy of the API. Filtering is done here and not by the model. Another tool that changes
  something needs the owner's word, as text from the network reaches the same model.
- It needs a session like every other route, and a viewer's is enough, though it is a `POST`. Without a sign-in there would be no keys, and it would
  be open to the whole network, so startup stops. What only administrators see elsewhere needs the administrator key here too.
- **Photos and documents:** either key lists both and opens photos, as viewers see those. Only the administrator key opens documents (Decided), which
  LANCensus then reads with Homebox's key. They must be of the device's own item, at most 5 MB as they are held in memory, and a picture, PDF or plain
  text by what they hold. A photo that doesn't fit this is sent as its thumbnail. The tools tell an agent to list files by title, and to open one only
  when the user asks for what is in it, as files take many tokens (Decided).
- They also tell it to report only what LANCensus answered, without adding what it knows or looking things up, unless the user asks (Decided). The
  server can't enforce either, as it doesn't see what the user asked.
- What a tool does is in the API too, such as the port scan in the background and its progress: nothing is made only for agents (Decided).
- A key that may not do something gets an ordinary answer that says so, as agents show an error as if something had broken.
- An agent that connects is logged, with its name and version. Each use of a tool is logged only for debugging, with what was asked for, as one
  question can take many (Decided).
- There is no state between requests, so nothing is kept for an agent. OAuth is left out: a fixed `Authorization` header is enough for a home.
- The SDK's own check of the `Host` is off, as it refuses a reverse proxy on the same machine. The key does its work.
- It isn't in `openapi.json`, as agents ask the server itself for its tools.

## Security

1. Everything needs a session, or an API key, except `/healthz`, the login routes, `/api/me` (which says only whether the visitor is signed in)
   and the interface's own files. A route that nobody listed as open is protected. A test walks every route and proves it.
2. OIDC uses the authorisation code flow with PKCE, `state` and `nonce`. A user is identified by issuer and subject, never by email.
   Nothing is specific to one provider, and a real Authelia was tried. There is one provider at a time (Decided), and a second would need only its
   own settings, as sessions already name their issuer.
3. Access comes from groups: `OIDC_USER_GROUP` may view the devices, and `OIDC_ADMIN_GROUP` may do everything. Viewers have no Labels, Settings or API
   page (Decided), and the server refuses them the notification settings, the backup, the inventory settings and search, and Swagger UI with the
   description of the API. Neither group means no access, and the login page says so, as it does when the provider itself answers `access_denied`.
   Groups are the only way in (Decided), so a provider without them, such as Google, can't be used. They are read from the ID token or the user info,
   in the claim `OIDC_GROUPS_CLAIM`.
4. **It fails closed.** With OIDC enabled and the provider unreachable, nobody new signs in, and it is tried again at each sign-in. A missing OIDC
   setting stops startup. So does an issuer over http, even on this machine (Decided), as its answers could be forged, and an `APP_URL` over http
   (Decided), as others could read the session cookie. The app serves only http, so OIDC needs a reverse proxy or similar in front of it.
5. **A password** can be used instead of OIDC, or beside it: `PASSWORD_AUTH_ENABLED` lets the one administrator in the settings in. Beside OIDC it
   is also the way in when the provider is down, so it works over plain http at the machine's own address too, as the reverse proxy may be down as
   well. After 10 wrong passwords in a minute, everybody waits. Changing the username or password ends its sessions.
6. The login page offers what is enabled. With only OIDC it goes straight to the provider, except after a failure or logging out. With neither
   enabled, everybody who can reach the port is an administrator, and each startup warns of it. Each startup also warns if there is only a password
   and `APP_URL` isn't `https`.
   When a session ends while the app is open, a dialog that can't be dismissed covers it, with a link to log in again.
7. The session cookie is random, `HttpOnly`, `SameSite=Lax`, and `Secure` when `APP_URL` is `https`. Only its hash is stored.
   A session lasts `SESSION_LENGTH`, and a changed group counts from the next sign-in. The provider can't set it, as OpenID Connect has no field
   for it: the expiry of an ID token is about the token.
8. State-changing requests are refused from other origins (`http.CrossOriginProtection`). Without a sign-in, a request whose `Host` is neither an IP
   address, a name that only a local network can have (`nas`, `nas.lan`), nor `APP_URL`'s is refused too, except for `/healthz`. A website could
   otherwise point its own name at the app (DNS rebinding).
9. Every answer, refusals included, has a content security policy that allows only the app's own files, and `Cross-Origin-Resource-Policy`,
   `Referrer-Policy` and `X-Content-Type-Options`. Names, DNS names and vendors are [untrusted text](#untrusted-text). `X-Forwarded-` headers are
   never read, as anybody can send them, and a request's headers have at most about 32 KB. HSTS is left to the reverse proxy, which has the
   certificate. No page may be in a frame but Swagger UI's, in the app itself. That one's policy also allows the pictures inside its style sheet
   (`data:`).
10. No setting reaches a command line, as the app runs no commands. Every setting is parsed strictly.
11. The image is `FROM scratch`: the program, time zones and certificates. It runs as a non-root user with a read-only filesystem and every capability
    dropped but `NET_RAW`, which the program also needs as a file capability. `no-new-privileges` is on: scanning was tested with it on Docker 29.
12. In `doc/docker-compose-example-full.yml` the database is hardened the same way, runs as its own user, with no capabilities, and keeps its data
    in a named volume. It is on an internal network with a fixed address (Decided), so it has no published port and no internet access. A user whose
    network clashes with the subnet changes it. Both have limits on processors, memory and processes. With 250 devices the app takes about 40 MB.
    The rest of its 256 MB is for the largest backup (32 MB), which takes about 180 MB to restore. The file's format and hardening follow diurnal's.
    `doc/docker-compose-example.yml` is the short version for beginners (Decided): the same volume, without the limits and hardening. Its database
    has a port published on `127.0.0.1` alone instead of the fixed address (Decided), as that needs no network settings.
13. Strangers can't use up the memory or the log: at most 512 connections are open at once and further ones wait, a connection that takes nothing of
    an answer for a minute is closed, 4 codes at once are exchanged with the OIDC provider, and texts from outside are cut short in the log of a
    sign-in. At most 5 failed sign-ins with the provider are logged in a minute (Decided), except those of people who are in neither group. Limits for
    each address are left to the reverse proxy, as the app sees only the proxy's own.
14. **The API keys** let scripts in without signing in, also with only OIDC: `Authorization: Bearer`. There are at most two, made in the app
    (Decided): an **administrator** key with full access, and a **viewer** key (Decided: named as the roles, though the API says `read-write` and
    `read-only`), which may do what a viewer may, and also read the backup, the same as with the other key, the names of an item's documents
    (Decided), and the description of the API. Left out: named keys, an expiry, and permissions for each. Neither can read, replace or delete a key,
    so that regenerating or deleting one always ends a leak. They are stored as they are, not as a hash, as the Settings page shows them again
    (Decided), so a dump of the database has them. A backup file doesn't. They don't exist without a sign-in, as anybody could then read them and
    still use them later. A wrong one is ignored and not refused, as a reverse proxy may use that header itself.
15. Without a sign-in, firewall the port or keep the app behind the sign-in of a reverse proxy.

16. **The inventory's key** can often write too, as Homebox's can, though the app [only reads](inventory.md). It is only in the environment,
    as is the address, so that neither the database, a backup nor an administrator's stolen session gives it away. It is never logged. Redirects
    aren't followed, as an attachment can be a link to any address. A photo is only handed on if it is one of the device's item, so no
    other item can be reached, and a document only to an [AI agent](#mcp-server) with the administrator key.

Accepted risks (Decided), after a review in December 2026:

- Whoever takes over the container has Homebox's key, and so can change what is in Homebox. The README says so. This ends with a read-only key.
- The example Compose files have no sign-in turned on, and no default password. The README and each startup warn of it.
- The release pipeline pins GitHub Actions by tag, and the monthly update takes new versions at once.
- Wrong passwords from one machine make everybody wait.
- A session can't be ended by an administrator, and lasts after a change of `OIDC_ADMIN_GROUP` or `OIDC_USER_GROUP`.

## Untrusted text

There is one way in and one way out, both in `backend/internal/untrusted` (Decided).

- **In:** what reads text from the network (DNS, mDNS, the vendor of a MAC, an inventory) returns an `untrusted.Text`, never a string. It can't be
  stored, logged or shown, as only three functions make a string of it, and they clean it: `Host` for a name, which is nothing unless it is a host's,
  `Line` for any other text, and `Lines` for a long one, such as notes. A new source must do the same. ARP itself brings no text: its addresses are
  parsed as numbers. The scanned names and vendors in a backup go through it again.
- **Out:** `Readable` makes text fit to be seen, in the only function that writes the API's answers (`writeJSON`), for every field without exception,
  in the one that answers an AI agent (`addTool`), and in the one that puts text in a notification (`plain`). It repairs UTF-8 that was read as
  Windows-1252, joins letters with their accents, and removes broken, invisible and private characters, those that turn the direction of text, and
  accents beyond 4 on one letter. Every language, emoji and line breaks stay. So it covers what people type too, which is stored as it was typed.
- A backup file holds what is stored, unchanged, so that a restore loses nothing.
- The interface only ever shows text as text, never as HTML.
