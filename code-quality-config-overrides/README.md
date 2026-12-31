# Code quality config overrides

What LANCensus adds to the shared gate and updater of [code-quality-config](../code-quality-config/scripts/README.md):

- `gate.conf`, `update.conf`: settings of the shared steps.
- `gate.d/`: the project's own steps. The tests with a real database and network, the example Compose files, the frontend, the notices, and
  the image, also in a real browser.
- `update.d/`: the tools that make the fonts, and the list of MAC address vendors.
