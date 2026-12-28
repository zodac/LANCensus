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

To try your changes, build the image under a name of its own, and copy the example Compose file and the template for `.env` to the
root, where git ignores them. The `sed` makes your copy use that image instead of the released one. Set
`POSTGRES_PASSWORD` in `.env` before you start it:

```sh
docker build -t lancensus:dev .
cp --no-clobber doc/docker-compose-example.yml docker-compose.yml
sed -i "s|image: zodac/lancensus.*|image: lancensus:dev|" docker-compose.yml
cp --no-clobber doc/.env.template .env
docker compose up -d
```

To work on the interface with that running, and see each change at once (Node.js 26):

```sh
cd frontend
npm ci
npm run dev
```

## Adding an Inventory Tool

LANCensus can show what an inventory tool has about a device. [Homebox](https://homebox.software) is the only one so far, and one more takes a package
of about 250 lines. The app names the tool that is set up, so the interface, the database and the API stay as they are.

Only the tool's API matters: it needs items with an ID, a search, and a key that is sent in the `Authorization` header.

1. Create `backend/internal/inventory/<tool>`, with a type that implements `inventory.Tool`. The interface in
   [tool.go](backend/internal/inventory/tool.go) describes each method, and [Homebox](backend/internal/inventory/homebox/homebox.go) is an example
2. Ask the server only with `inventory.Client`. It can't send anything but `GET`, doesn't follow redirects, and limits the size of the answers. Read
   texts as `untrusted.Text` and IDs as `inventory.ID`, and hand them on as they are: LANCensus cleans them, chooses the fields and finds out which
   photos are safe to show
3. Return the client's errors unchanged, as they decide what a user is told
4. Add the tool to the list in [tools.go](backend/internal/inventory/tools/tools.go). Its ID is what `INVENTORY_TOOL` is set to, and can't change later
5. Write a test that calls `inventorytest.Check` with answers from the real tool, cut down and without anything personal. It checks that the tool reads
   an item, sends nothing but `GET`, never asks another site, and survives nonsense. Test the tool's own fields as well
6. Add the tool to the README: under **Integrations**, with the version you tried it with and what its key may do, and to `INVENTORY_TOOL`

In the pull request, say who will look after the tool. Nobody else may be able to try it, so one that is broken, and that nobody looks after, can be
removed. Tools that can write, several tools at once, and plugins that are loaded while LANCensus runs are
[left out on purpose](.claude/spec/devices.md#inventory).

## Screenshots

The README's screenshots aren't in this repository, but in its `readme-assets` release. To see what a change makes of them:

```sh
.github/scripts/generate_screenshots.sh lancensus:dev readme-assets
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
