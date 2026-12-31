# Build, test and release

- `VERSION` holds the bare next version. An image built by hand takes its version from there too. `RELEASE_NOTES.md` is optional
  text for the top of the next GitHub release, and is emptied after it.
- **Releases:** a push to `main` that changes the app is a release. The gate runs, `THIRD_PARTY_NOTICES.txt` is regenerated, the image is built for
  `amd64` and `arm64`, the commit is tagged, a GitHub release is created, and `VERSION` moves to the next patch. A minor or major release is a hand
  edit of `VERSION`.
- **The example Compose files name the released version** (Decided), not `latest`. The release moves both with `.github/scripts/pin_example_version.sh`,
  in a commit before the tag, so they never name an image that isn't published. Don't change it by hand with `VERSION`.
- **Images:** `zodac/lancensus:<version>` and `latest` go to Docker Hub.
- **The image has an SBOM and is signed** (Decided). The SBOM lists the Go modules, but not the packages inside the interface, which
  can't be seen in the image. `THIRD_PARTY_NOTICES.txt` has those too. The signature is a GitHub attestation of the image's digest, without a key to
  look after. Its job comes after the tag, so it can be run again.
- The publish workflow can also be started by hand. It is then a dry run unless told otherwise: it releases nothing, but logs in to Docker Hub and
  pushes the image there without a tag. A push whose last commit has `[skip ci]` in its message starts no release, so that this can come first.
- **A failed release keeps its version** (Decided). The tag is the last step of the release job, and each thing after it is a job that can be run
  again.
- **The gate**, `.github/scripts/lint_and_tests.sh`, runs the same locally and on GitHub, with the image in a real browser on a network without
  internet access. Tests that need PostgreSQL start a throwaway container. A failed run says where its full logs are.
- `.github/scripts/benchmark.sh` measures the speed, memory and processor time with a large home, or compares versions: `HEAD .` shows what uncommitted
  changes do. Run it for a change to a query, the device list, the limits or PostgreSQL's settings. It isn't in the gate, as its numbers depend on the
  machine. It uses the limits and settings of `doc/docker-compose-example-full.yml`.
- Scripts remove their containers with `docker rm -fv`, as PostgreSQL's image otherwise leaves a volume behind each time.
- The scanner sits behind an interface so that its rules are tested without a network. Its packets are tested for real between network namespaces
  or containers.
- Linter settings come from the `code-quality-config` submodule, Go's too. Its Go file turns every linter on, except those that valid code breaks.
  The code has no `//nolint`: such a rule is changed in the shared file instead (Decided). A monthly workflow updates dependencies and the vendor list.
- **The gate and the updater are the shared ones** of `code-quality-config` (Decided), with what is LANCensus's own in
  `code-quality-config-overrides`.
- Needed on GitHub: variables `DOCKERHUB_USERNAME` and `GH_INTEGRATION_APP_CLIENT_ID`, secrets `DOCKERHUB_TOKEN` and `APP_PRIVATE_KEY`, and the GitHub
  App installed on the repository.
- The README's header is `assets/banner.svg`: the logo and the name in Chivo, made by `.github/scripts/generate_banner.sh`. It has its own
  background, so that one file suits light and dark pages.
- **The README's screenshots aren't in git** (Decided). As in the owner's other projects they are files of a release, `readme-assets`, that isn't a
  software release. After each release a workflow takes them again, of the real app with invented devices, and replaces them in place. GitHub's
  "Immutable releases" setting must stay off for that.
- **The README** follows diurnal's structure, and building and testing are in `CONTRIBUTING.md`.
- **The Docker Hub overview** is only the README's introduction, its first screenshot and the list of features (Decided). Each release takes them
  from the README with `.github/scripts/generate_docker_hub_overview.sh`, so links in that part must be full addresses. The gate's `overview` step
  checks that.

## Licence

BSD Zero Clause. LANCensus takes ideas and behaviour from WatchYourLAN (MIT) and LanLens (a licence of its own) but none of their code, so no notice
is needed. The README credits them as inspirations, and Lucide (ISC and MIT), Chivo (OFL 1.1) and Swagger UI (Apache 2.0) too.
The image carries the licence texts of everything compiled into the program.
