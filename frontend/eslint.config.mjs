// The shared rules, plus what a browser and Solid need
import solid from "eslint-plugin-solid/configs/typescript"
import globals from "globals"
import shared from "../code-quality-config/typescript/eslint.config.mjs"

export default [
    { ignores: ["dist/", "eslint.config.mjs"] },
    ...shared,
    { files: ["**/*.ts", "**/*.tsx"], languageOptions: { globals: globals.browser } },
    { files: ["src/**/*.tsx"], ...solid },
]
