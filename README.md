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

A push to `main` that changes the app is released as a GitHub pre-release. Docker images start at 1.0.0.

## Licence

[BSD Zero Clause](LICENSE). The software compiled into the program is listed in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).
