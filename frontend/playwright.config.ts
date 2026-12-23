import { defineConfig, devices } from "@playwright/test"

// The gate's `browser` step (.github/scripts/test_browser.sh) runs these against the real app, with no internet access
export default defineConfig({
    testDir: "browser",
    outputDir: "/tmp/browser-tests",
    workers: 1, // they share one app and its database
    reporter: "list",
    timeout: 30_000,
    use: { baseURL: process.env["APP_ADDRESS"], trace: "off" },
    projects: [{ name: "chromium", use: devices["Desktop Chrome"] }],
})
