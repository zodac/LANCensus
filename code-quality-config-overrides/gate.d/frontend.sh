# shellcheck shell=bash

add_step frontend "Types, ESLint, stylelint and unit tests of the frontend" 'frontend/*'

step_frontend() {
    .github/scripts/lint_frontend.sh
}
