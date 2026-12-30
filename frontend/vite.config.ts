import { readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { gzipSync } from "node:zlib"
import { defineConfig, type Plugin } from "vitest/config"
import solid from "vite-plugin-solid"

// Collects what is inside each of Lucide's icons, for the server to hand out one by one (backend/internal/web/icons.go)
function icons(): Plugin {
    const directory = "node_modules/lucide-static/icons"
    return {
        name: "icons",
        generateBundle(): void {
            const drawings = readdirSync(directory).map(file => {
                const drawing = /<svg[^>]*>(.*)<\/svg>/s.exec(readFileSync(`${directory}/${file}`, "utf8"))?.[1]
                if (drawing === undefined) {
                    throw new Error(`${file} isn't an icon`)
                }
                return [file.replace(/\.svg$/, ""), drawing.replace(/\s+/g, " ").trim()]
            })
            this.emitFile({ type: "asset", fileName: "icons.json.gz", source: gzipSync(JSON.stringify(Object.fromEntries(drawings)), { level: 9 }) })
        },
    }
}

// Keeps the scripts and styles only in their compressed form, which the server sends as it is (backend/internal/web/ui.go)
function compress(): Plugin {
    return {
        name: "compress",
        writeBundle({ dir }, bundle): void {
            for (const name of Object.keys(bundle).filter(one => /^assets\/.*\.(js|css)$/.test(one))) {
                const path = `${dir ?? "dist"}/${name}`
                writeFileSync(`${path}.gz`, gzipSync(readFileSync(path), { level: 9 }))
                rmSync(path)
            }
        },
    }
}

export default defineConfig({
    plugins: [solid(), icons(), compress()],
    publicDir: "../assets", // the logo
    build: {
        chunkSizeWarningLimit: 2000, // Swagger UI, which only its own page loads
        assetsInlineLimit: 0, // the content security policy allows no data: addresses
        modulePreload: { polyfill: false },
        rolldownOptions: { input: ["index.html", "swagger-ui.html"] },
    },
    // For `npm run dev`, with the app itself running on its usual port
    server: { proxy: Object.fromEntries(["/api/", "/icons", "/logo", "/favicon", "/apple-touch-icon.png", "/manifest.webmanifest"].map(path => [path, "http://127.0.0.1:8282"])) },
    test: { include: ["src/**/*.test.ts"], environment: "node" },
})
