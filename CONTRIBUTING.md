# Contributing

Bug reports, ideas and pull requests are welcome.

## Issues

Please search the
[existing issues](https://github.com/hornc-greedy/terraform-provider-netcup/issues)
first and test with the latest release. Remove credentials, tokens, IP addresses
and domains you want to keep private from configurations and logs.

Report security problems privately, see [SECURITY.md](SECURITY.md).

## Pull requests

For a larger change, please open an issue first, so we can agree on the approach.
[Developing the Provider](README.md#developing-the-provider) in the README
explains the setup and the tests. Before you open a pull request:

1. Add or update tests. New API calls also need support in the mock under
   `internal/mockapi`.
2. Run `make generate` after changing a schema, an example or a template. Edit
   `templates/` instead of `docs/`, which is generated.
3. Run `make test`, `make testmock` and `make lint`.

Commit messages follow
[Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/), for
example `fix(server): limit page size to 200`.

The live tests are not needed for a pull request. They change real servers, so
read the [warnings in the README](README.md#tests) before you run them.
