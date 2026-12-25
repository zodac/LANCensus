import { defineConfig, devices } from "@playwright/test"

// .github/scripts/benchmark.sh runs this against the real app with the devices of benchmark/history.sql
export default defineConfig({
    testDir: "benchmark",
    outputDir: "/tmp/benchmark",
    workers: 1,
    reporter: "line",
    timeout: 120_000,
    use: { ...devices["Desktop Chrome"], baseURL: process.env["APP_ADDRESS"] },
})
