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

To try the app on a Linux machine, build the image and start it with PostgreSQL. Anybody who can reach port 8282 can use it, as there is no
sign-in yet, so first change `HOST` in `docker-compose.yml` to `127.0.0.1`:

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
