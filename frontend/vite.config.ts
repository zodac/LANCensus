import { defineConfig } from "vitest/config"
import solid from "vite-plugin-solid"

export default defineConfig({
    plugins: [solid()],
    publicDir: "../assets", // the logo
    build: {
        assetsInlineLimit: 0, // the content security policy allows no data: addresses
        modulePreload: { polyfill: false },
    },
    // For `npm run dev`, with the app itself running on its usual port
    server: { proxy: Object.fromEntries(["/api", "/logo", "/favicon"].map(path => [path, "http://127.0.0.1:8282"])) },
    test: { include: ["src/**/*.test.ts"], environment: "node" },
})
