# LANCensus

A small self-hosted device inventory for a home network. In development, and not ready to use: see [the specification](docs/SPEC.md).

LANCensus derives from [WatchYourLAN](https://github.com/aceberg/WatchYourLAN) by aceberg.

## Development

Docker and Git are all you need. From the repository root:

```sh
git submodule update --init
.github/scripts/lint_and_tests.sh        # everything
.github/scripts/lint_and_tests.sh go     # one step: the names are at the top of the script
```

After changing a Go dependency, run `.github/scripts/generate_notices.sh` and commit the result.

## Licence

[MIT](LICENSE). The software compiled into the program is listed in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
