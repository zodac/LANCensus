import { defineConfig, devices } from "@playwright/test"

// .github/scripts/generate_screenshots.sh runs this against the real app with the devices of screenshots/demo.sql
export default defineConfig({
    testDir: "screenshots",
    outputDir: "/tmp/screenshots",
    workers: 1,
    reporter: "list",
    use: { ...devices["Desktop Chrome"], baseURL: process.env["APP_ADDRESS"], locale: "en-GB" },
})
