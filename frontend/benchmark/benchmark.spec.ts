// What .github/scripts/benchmark.sh measures. Each result is a line in RESULTS: what it is, a tab, and the number with its unit.
import { appendFileSync } from "node:fs"
import { expect, test } from "@playwright/test"

const SLOWDOWN = 4 // of the processor, to be like a phone's
const LARGEST_BACKUP = 31_500_000 // bytes. The app takes 32 MiB

function report(what: string, value: number, unit: string): void {
    appendFileSync(process.env["RESULTS"] ?? "", `${what}\t${value.toFixed(value < 10 ? 1 : 0)}${unit === "" ? "" : ` ${unit}`}\n`)
}

function median(values: number[]): number {
    return values.toSorted((a, b) => a - b)[Math.floor(values.length / 2)] ?? NaN
}

// How long each of so many requests took, with some of them at the same time
async function times(url: string, requests: number, together: number): Promise<number[]> {
    const taken: number[] = []
    const worker = async (): Promise<void> => {
        while (requests-- > 0) {
            const start = performance.now()
            const response = await fetch(url)
            await response.arrayBuffer()
            expect(response.status).toBe(200)
            taken.push(performance.now() - start)
        }
    }
    await Promise.all(Array.from({ length: together }, worker))
    return taken
}

test("scans", async ({ request }) => {
    const status = async (): Promise<{ scanning: boolean, lastScan: string }> => await (await request.get("/api/status")).json() as { scanning: boolean, lastScan: string }
    for (let scan = 0; scan < 3; scan++) {
        const before = (await status()).lastScan
        await request.post("/api/scan", { data: {} })
        await expect.poll(async () => (await status()).lastScan, { timeout: 20_000 }).not.toBe(before)
    }
})

test("use", async ({ browser, baseURL }) => {
    const address = baseURL ?? ""
    const list = `${address}/api/devices`
    const devices = await (await fetch(list)).json() as Array<{ id: number }>
    report("List of devices", median(await times(list, 40, 1)), "ms")
    report("List of devices, 20 at once", median(await times(list, 100, 20)), "ms")
    report("One device", median(await times(`${list}/${String(devices[Math.floor(devices.length / 2)]?.id)}`, 40, 1)), "ms")
    report("Export", median(await times(`${address}/api/backup`, 20, 1)), "ms")

    const work: number[] = []
    let elements = 0
    for (let visit = 0; visit < 5; visit++) {
        const context = await browser.newContext()
        const page = await context.newPage()
        const session = await context.newCDPSession(page)
        await session.send("Performance.enable")
        await session.send("Emulation.setCPUThrottlingRate", { rate: SLOWDOWN })
        await page.goto(address)
        await page.locator("tbody:not([aria-hidden]) tr").first().waitFor()
        await page.waitForTimeout(500) // for what it does after the first drawing
        const { metrics } = await session.send("Performance.getMetrics")
        work.push((metrics.find(one => one.name === "TaskDuration")?.value ?? NaN) * 1000)
        elements = await page.locator("*").count()
        await context.close()
    }
    report("Home page, the browser's work", median(work), "ms")
    report("Home page, elements", elements, "")
})

test("import", async ({ request }) => {
    const backup = await (await request.get("/api/backup")).json() as { devices: Array<{ name: string, notes: string, macs: Array<{ mac: string }> }> }
    const model = backup.devices.find(device => device.name.startsWith("Device "))
    const [mac] = model?.macs ?? []
    if (!model || !mac) {
        throw new Error("The backup has none of the devices of history.sql")
    }
    const text = (index: number): string => {
        const digits = index.toString(16).padStart(6, "0").replaceAll(/(..)(?=.)/g, "$1:")
        return JSON.stringify({ ...model, name: `Imported ${String(index)}`, notes: "n".repeat(2000), macs: [{ ...mac, mac: `06:00:00:${digits}` }] })
    }
    const count = Math.floor(LARGEST_BACKUP / (text(100_000).length + 1))
    const devices = Array.from({ length: count }, (_, index) => text(index)).join(",")
    const start = performance.now()
    const response = await fetch(new URL("/api/restore", test.info().project.use.baseURL), {
        method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ...backup, devices: [] }).replace('"devices":[]', `"devices":[${devices}]`),
    })
    expect(await response.json()).toEqual({ added: count, updated: 0 })
    report("Largest import", (performance.now() - start) / 1000, "s")
})
