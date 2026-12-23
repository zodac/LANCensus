# LANCensus

A small self-hosted device inventory for a home network. In development, and not ready to use: see [the specification](docs/SPEC.md).

Inspired by [WatchYourLAN](https://github.com/aceberg/WatchYourLAN) by aceberg. LANCensus is a new program and contains none of its code.

## Development

Docker and Git are all you need. From the repository root:

```sh
git submodule update --init
.github/scripts/lint_and_tests.sh        # everything
.github/scripts/lint_and_tests.sh go     # one step: the names are at the top of the script
```

To try the app on a Linux machine, build the image and start it with PostgreSQL. Anybody who can reach port 8282 can use it until
[sign-in](#sign-in) is set up, so first change `HOST` in `docker-compose.yml` to `127.0.0.1`:

```sh
echo "POSTGRES_PASSWORD=$(openssl rand -hex 16)" > .env
docker build -t zodac/lancensus .
docker compose up -d
```

Then open <http://127.0.0.1:8282>.

To work on the interface with that running, and see each change at once (Node.js 26):

```sh
cd frontend
npm ci
npm run dev
```

## Sign-in

There are two ways to log in, and you can enable either or both. With neither, everybody who can reach LANCensus is an administrator. Their settings
are in `docker-compose.yml`, switched off. A login lasts 7 days, unless `SESSION_LENGTH` says otherwise.

### With a password

This gives one administrator. Set `PASSWORD_AUTH_ENABLED: true` and `ADMIN_USERNAME` in `docker-compose.yml`, and the password in `.env`, with at
least 12 characters. The single quotes keep a `$` as it is:

```sh
ADMIN_PASSWORD='a long password'
```

Beside OpenID Connect, this is also the way in when the provider is down. If the reverse proxy is down too, open LANCensus at the machine's own
address, such as `http://192.168.1.5:8282`. With `HOST: 127.0.0.1` that works only on the machine itself.

### With OpenID Connect

Any provider works that sends the groups somebody is in, such as Authelia, Authentik or Keycloak. Register LANCensus there as a confidential client,
with `https://YOUR_ADDRESS/auth/callback` as its redirect address. Then set `OIDC_ENABLED: true`, `APP_URL` and the other `OIDC_` settings in
`docker-compose.yml`, and the client's secret in `.env`:

```sh
OIDC_CLIENT_SECRET='a-long-secret'
```

Members of `OIDC_ADMIN_GROUP` may do everything, and those of `OIDC_USER_GROUP` may only look. Somebody in neither can't get in. A change of groups
counts from the next login. If this is the only way to log in, LANCensus goes straight to the provider.

| If the provider | Set |
| --------------- | --- |
| refuses a scope it doesn't know, often `groups` | `OIDC_SCOPES`, such as `email,profile` |
| sends the groups under another name | `OIDC_GROUPS_CLAIM`, such as `roles`, or `realm_access.roles` for Keycloak's realm roles |

For Authelia, this is the client in its `configuration.yml`. Its secret is the hash that
`authelia crypto hash generate pbkdf2 --variant sha512 --password a-long-secret` prints:

```yaml
identity_providers:
  oidc:
    clients:
      - client_id: lancensus
        client_name: LANCensus
        client_secret: '$pbkdf2-sha512$...'
        authorization_policy: two_factor
        require_pkce: true
        pkce_challenge_method: S256
        redirect_uris: [ 'https://lancensus.example.com/auth/callback' ]
        scopes: [ openid, email, groups, profile ]
        token_endpoint_auth_method: client_secret_basic
```

## Uptime and notifications

A device's page shows how much of the last 24 hours and 7, 30 and 90 days it was online. Time when LANCensus wasn't scanning counts as neither online
nor offline. `PRESENCE_RETENTION_DAYS` sets how long this is kept: 365 days, unless you change it.

With `APPRISE_URL` set to the notify address of your [Apprise API](https://github.com/caronc/apprise-api) server, LANCensus tells you about each new
device. To hear when a device goes offline or returns as well, open it, choose **Edit** and tick **Notify when it goes offline or returns**.

## Backups

**About > Backup** downloads a file with your devices, their names, notes, last IP addresses and other details, and the categories and owners.
Restore it on the same page, also on a new system that has scanned already. It doesn't hold when each device was online. To keep that too, back up
the database:

```sh
docker compose exec -T postgres pg_dump -U lancensus -Fc lancensus > lancensus.dump
```

This puts such a copy back, and **replaces everything** that is in the database:

```sh
docker compose stop lancensus
docker compose exec -T postgres pg_restore -U lancensus -d lancensus --clean --if-exists --single-transaction < lancensus.dump
docker compose start lancensus
```

## Categories

`CATEGORIES` sets the categories at startup, each a name and an icon: `Phone:phone,Laptop:laptop`. More can be added in the app. The icons are
`camera`, `car`, `desktop`, `device`, `game`, `home`, `laptop`, `light`, `network`, `phone`, `plug`, `printer`, `router`, `server`, `speaker`,
`storage`, `tablet`, `tv` and `watch`.

## Releases

A push to `main` that changes the app is released as a GitHub pre-release. Docker images start at 1.0.0.

## Licence

[BSD Zero Clause](LICENSE). The software compiled into the program is listed in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
