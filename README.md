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
curl http://127.0.0.1:8282/api/devices
```

A push to `main` that changes the app is released as a GitHub pre-release. Docker images start at 1.0.0.

## Licence

[BSD Zero Clause](LICENSE). The software compiled into the program is listed in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
