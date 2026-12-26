# Contributing to LANCensus

Report bugs and ask for features in the [issue tracker](https://github.com/zodac/LANCensus/issues). For a bug, the version and the log
(`docker compose logs lancensus`) help most. To report a security problem, see [SECURITY.md](SECURITY.md) instead.

[.claude/spec](.claude/spec) describes how everything works and why.

## Testing

Docker and Git are all you need. From the repository root:

```sh
git submodule update --init
.github/scripts/lint_and_tests.sh          # everything
.github/scripts/lint_and_tests.sh go       # one step: the names are at the top of the script
.github/scripts/lint_and_tests.sh --quiet  # only the results, and the end of the log of what fails
```

## Trying Out a Change

To try your changes, build the image under the name that the example Compose file uses, and copy that file and the template for
`.env` to the root, where git ignores them. Set `POSTGRES_PASSWORD` in `.env` before you start it:

```sh
docker build -t zodac/lancensus .
cp --no-clobber doc/docker-compose-example.yml docker-compose.yml
cp --no-clobber doc/.env.template .env
docker compose up -d
```

To work on the interface with that running, and see each change at once (Node.js 26):

```sh
cd frontend
npm ci
npm run dev
```

## Screenshots

The README's screenshots aren't in this repository, but in its `readme-assets` release. To see what a change makes of them:

```sh
.github/scripts/generate_screenshots.sh zodac/lancensus readme-assets
```

## Performance

To see what a change does to the speed and memory use, compare it with the last commit. This invents a home with 250 devices and a year of history,
and takes a few minutes:

```sh
.github/scripts/benchmark.sh HEAD .
```

## Releases

A push to `main` that changes the app is released on [GitHub](https://github.com/zodac/LANCensus/releases), and as
[`zodac/lancensus`](https://hub.docker.com/r/zodac/lancensus) on Docker Hub. Commit messages are `[Category] message`.
