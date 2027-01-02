// Port scans of one device and of all, and the column with what they found, in a real browser.
import { expect, test, type Page } from "@playwright/test"
import { devices, sidewaysScroll, watchForProblems } from "./app"

watchForProblems()

const SCAN = /\/api\/port-scan(\?|$)/

interface Report { running: boolean, [field: string]: unknown }

const everyPort = { running: true, stopped: false, from: 1, to: 65535, totalDevices: 1, scannedDevices: 0, skippedDevices: 0 }

// Answers as if a port scan were as this tells, for as long as it does. The server takes up to a second too.
async function pretendScan(page: Page, report: (method: string) => Report): Promise<void> {
    await page.route(SCAN, async route => {
        const method = route.request().method()
        if (method === "GET") {
            await new Promise(resolve => setTimeout(resolve, 50))
        }
        await route.fulfill({ status: method === "POST" ? 202 : 200, json: report(method) })
    })
}

async function pretendStatus(page: Page, portScanning: () => boolean): Promise<void> {
    await page.route("**/api/status", async route => {
        const response = await route.fetch()
        await route.fulfill({ response, json: { ...await response.json() as object, portScanning: portScanning() } })
    })
}

// One of a device that ends at once.
async function pretendResult(page: Page, id: number | undefined, openPorts: () => number[], saved: boolean): Promise<void> {
    await pretendScan(page, method => method === "POST"
        ? { ...everyPort, deviceId: id }
        : { ...everyPort, deviceId: id, running: false, scannedDevices: 1, devices: [{ id, name: "", ip: "", openPorts: openPorts(), saved }] })
}

test("a port scan finds an open port", async ({ page, request }) => {
    const wifi = (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    await page.goto(`/devices/${String(wifi?.id)}`)
    await page.getByLabel("First port").fill("5400")
    await page.getByLabel("Last port").fill("5500")
    await page.getByRole("button", { name: "Scan ports" }).click()
    await expect(page.getByText("Finished: 1 open port.")).toBeVisible()
    await expect(page.getByRole("link", { name: "5432" })).toBeVisible()

    // It is saved, and a scan of other ports leaves it
    await page.reload()
    await expect(page.getByRole("link", { name: "5432" })).toBeVisible()
    await expect(page.getByText("Last scan: ports 5400 to 5500, just now")).toBeVisible()
    await page.getByLabel("Last port").fill("1")
    await page.getByRole("button", { name: "Scan ports" }).click()
    await expect(page.getByText("Finished: 0 open ports.")).toBeVisible()
    await expect(page.getByText("Last scan: port 1,")).toBeVisible()
    await expect(page.getByRole("link", { name: "5432" })).toBeVisible()

    // Several are copied as one line, with something between them
    await pretendResult(page, wifi?.id, () => [22, 80, 443], false)
    await page.getByRole("button", { name: "Scan ports" }).click()
    await expect(page.getByText("Finished: 3 open ports. Not saved, as the device isn't online.")).toBeVisible()
    const copied = await page.locator(".ports").evaluate(ports => {
        getSelection()?.selectAllChildren(ports)
        return getSelection()?.toString()
    })
    expect(copied).toBe("22, 80, 443")
})

test("a port scan tells what changed since the last one, and that fades", async ({ page, request }) => {
    const wifi = (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    let open = [22, 8080]
    await page.route(/\/api\/devices(\/\d+)?$/, async route => {
        const response = await route.fetch()
        const found = await response.json() as { id: number } | Array<{ id: number }>
        const portScan = { at: "2026-01-01T00:00:00Z", from: 1, to: 65535, open }
        const change = (device: { id: number }): object => device.id === wifi?.id ? { ...device, portScan } : device
        await route.fulfill({ response, json: Array.isArray(found) ? found.map(change) : change(found) })
    })
    await pretendResult(page, wifi?.id, () => open = [22, 23], true)
    await page.clock.install()
    await page.goto(`/devices/${String(wifi?.id)}`)
    const changes = page.getByText("Since the last scan:")
    await page.getByRole("button", { name: "Scan ports" }).click()
    await expect(changes).toHaveText("Since the last scan: 23 opened; 8080 closed")
    await expect(changes).toHaveClass(/text-online/)
    await page.clock.runFor(11_000)
    await expect(changes).toHaveCount(0)
    await expect(page.getByText("Finished: 2 open ports.")).toBeVisible()

    // Nothing is said if nothing changed
    await page.getByRole("button", { name: "Scan ports" }).click()
    await expect(page.getByRole("button", { name: "Scan ports" })).toBeVisible()
    await expect(page.getByText("Finished: 2 open ports.")).toBeVisible()
    await expect(changes).toHaveCount(0)
})

test("every port is scanned by default, and a wrong range is refused", async ({ page, request }) => {
    const wifi = (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    await page.goto(`/devices/${String(wifi?.id)}`)
    let sent = 0
    let running = true
    await pretendScan(page, method => {
        sent += Number(method === "POST")
        running &&= method !== "DELETE"
        return { ...everyPort, deviceId: wifi?.id, from: 80, to: 80, running, stopped: !running }
    })
    const [first, last] = [page.getByLabel("First port"), page.getByLabel("Last port")]
    const scan = page.getByRole("button", { name: "Scan ports" })
    await expect(first).toHaveValue("1")
    await expect(last).toHaveValue("65535")

    await last.fill("")
    await last.pressSequentially("123456789012345")
    await expect(last).toHaveValue("12345")
    for (const [from, to, wrong] of [["0", "80", first], ["81", "80", last], ["1", "65536", last], ["", "80", first]] as const) {
        await first.fill(from)
        await last.fill(to)
        await scan.click()
        await expect(wrong).toBeFocused()
        expect(await wrong.evaluate((field: HTMLInputElement) => field.validity.valid), `${from} to ${to}`).toBe(false)
    }
    expect(sent).toBe(0)

    // What is typed meanwhile doesn't keep a scan from being stopped
    await first.fill("80")
    await last.fill("80")
    await scan.click()
    await last.fill("1")
    await page.getByRole("button", { name: "Stop" }).click()
    await expect(page.getByText("Stopped. Nothing was saved.")).toBeVisible()
    expect(sent).toBe(1)
})

test("a scan that runs shows how far it is, also in a page that is opened meanwhile", async ({ page, request }) => {
    const wifi = (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    await page.goto(`/devices/${String(wifi?.id)}`)
    await pretendScan(page, () => ({
        ...everyPort, deviceId: wifi?.id, now: { id: wifi?.id, device: "Wi-Fi", checkedPorts: 12400, ofPorts: 65535, openPorts: [22] },
    }))
    await page.getByRole("button", { name: "Scan ports" }).click()
    await expect(page.getByText("12,400 of 65,535 (18%)")).toBeVisible()
    await expect(page.getByRole("status").filter({ hasText: "Scanning" })).toHaveText("Scanning ports 1 to 65535…")
    await expect(page.locator(".ports")).toHaveText("22")
    // It isn't the Settings page's
    await page.getByRole("link", { name: "Settings", exact: true }).click()
    await expect(page.getByRole("button", { name: "Scan all devices" })).toBeVisible()
    await expect(page.locator(".port-progress")).toHaveCount(0)
})

test("a port scan goes on without its page, and is found again and stopped", async ({ page, request }) => {
    const wifi = (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    const address = `/devices/${String(wifi?.id)}`
    let running = true
    const report = (): Report => ({
        ...everyPort, deviceId: wifi?.id, running, stopped: !running, now: { id: wifi?.id, device: "Wi-Fi", checkedPorts: 655, ofPorts: 65535, openPorts: [5432] },
    })
    await pretendStatus(page, () => running)
    await pretendScan(page, method => {
        running &&= method !== "DELETE"
        return report()
    })
    await page.goto(address)
    await expect(page.getByText("655 of 65,535 (0%)")).toBeVisible()
    await expect(page.locator(".ports")).toHaveText("5432")
    await page.reload()
    await expect(page.getByText("655 of 65,535 (0%)")).toBeVisible()
    await page.getByRole("button", { name: "Stop" }).click()
    await expect(page.getByText("Stopped. Nothing was saved.")).toBeVisible()
    await expect(page.locator(".port-progress")).toHaveCount(0)
    await expect(page.getByRole("button", { name: "Scan ports" })).toBeVisible()
})

test("a device with very many open ports is still quick and small", async ({ page, request }) => {
    const wifi = (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    // Every other one, as neighbours are joined to a range
    const portScan = { at: "2026-01-01T00:00:00Z", from: 1, to: 65535, open: Array.from({ length: 32768 }, (_, index) => 2 * index + 1) }
    await page.route(/\/api\/devices(\/\d+)?$/, async route => {
        const response = await route.fetch()
        const found = await response.json() as { id: number } | Array<{ id: number }>
        const change = (device: { id: number }): object => device.id === wifi?.id ? { ...device, portScan } : device
        await route.fulfill({ response, json: Array.isArray(found) ? found.map(change) : change(found) })
    })
    await page.goto("/")
    const cell = page.locator("tbody:not(.hidden-row) td.openPorts").filter({ hasText: "1, 3, 5" })
    await expect(cell.getByRole("link")).toHaveCount(20)
    await cell.locator("span").hover()
    const tooltip = page.getByRole("tooltip")
    await expect(tooltip).toContainText("97, 99 and 32,718 more. Last scan: ports 1 to 65535, ")
    expect((await tooltip.boundingBox())?.height).toBeLessThan(200)

    await page.goto(`/devices/${String(wifi?.id)}`)
    const ports = page.locator(".ports")
    await expect(ports).toContainText("65533, 65535")
    await expect(ports.getByRole("link")).toHaveCount(1000)
    expect((await ports.boundingBox())?.height).toBeLessThanOrEqual(200)
    expect(await ports.evaluate(box => box.scrollHeight)).toBeGreaterThan(10_000)

    // All of the ports are found by one scan
    await pretendResult(page, wifi?.id, () => Array.from({ length: 65535 }, (_, index) => index + 1), false)
    await page.getByRole("button", { name: "Scan ports" }).click()
    await expect(page.getByText("Finished: 65535 open ports.")).toBeVisible()
    await expect(ports).toHaveText("1–65535")
})

test("the ports of all devices are scanned from the settings, and shown in a column that appears once a port is open", async ({ page }) => {
    await page.goto("/settings")
    const panel = page.locator(".panel", { has: page.getByRole("heading", { name: "Port Scan" }) })
    await panel.getByLabel("First port").fill("5432")
    await panel.getByLabel("Last port").fill("5432")
    // It goes on while another page is open, and without the app, and can be stopped
    let running = true
    await pretendScan(page, method => {
        running &&= method !== "DELETE"
        return { ...everyPort, from: 5432, to: 5432, running, stopped: !running, now: { id: 1, device: "TV", checkedPorts: 0, ofPorts: 1, openPorts: [] } }
    })
    await panel.getByRole("button", { name: "Scan all devices" }).click()
    await expect(panel.getByRole("status")).toHaveText("Scanning port 5432 of TV, 1 of 1…")
    await page.getByRole("link", { name: "Labels", exact: true }).click()
    await page.getByRole("link", { name: "Settings", exact: true }).click()
    await expect(panel.getByRole("button", { name: "Stop" })).toBeVisible()
    await pretendStatus(page, () => running)
    await page.reload()
    await expect(panel.getByRole("status")).toHaveText("Scanning port 5432 of TV, 1 of 1…")
    await panel.getByRole("button", { name: "Stop" }).click()
    await expect(panel.getByRole("status")).toHaveText("Stopped: 0 devices scanned.")
    await page.unroute(SCAN)

    await panel.getByLabel("First port").fill("5432")
    await panel.getByLabel("Last port").fill("5432")
    await panel.getByRole("button", { name: "Scan all devices" }).click()
    await expect(panel.getByRole("status")).toContainText(/^Finished: [1-9]\d* devices? scanned\./)
    await expect(panel.getByRole("alert")).toHaveCount(0)

    await page.getByRole("link", { name: "Devices", exact: true }).click()
    const header = page.locator("th.column").filter({ hasText: "Open ports" })
    await expect(header).toHaveCount(1)
    const cell = page.getByRole("row").filter({ hasText: process.env["WIFI_IP"] }).locator("td.openPorts")
    await expect(cell.getByRole("link", { name: "5432" })).toHaveAttribute("href", `http://${process.env["WIFI_IP"] ?? ""}:5432`)
    await cell.locator("span").hover()
    await expect(page.getByRole("tooltip")).toContainText("5432. Last scan: port 5432, ")
})

test("the column of open ports is hidden until a device has one, and can be hidden after that", async ({ page }) => {
    let open: number[] = []
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const found = await response.json() as object[]
        const portScan = { at: "2026-01-01T00:00:00Z", from: 1, to: 65535 }
        await route.fulfill({ response, json: found.map((device, index) => ({ ...device, portScan: { ...portScan, open: index === 0 ? open : [] } })) })
    })
    const header = page.locator("th.column").filter({ hasText: "Open ports" })
    await page.goto("/")
    await expect(page.locator("th.column").first()).toBeVisible()
    await expect(header).toHaveCount(0)
    open = [22]
    await page.reload()
    await expect(header).toHaveCount(1)
    await page.getByRole("button", { name: "Columns" }).click()
    await page.getByRole("group", { name: "Columns" }).getByLabel("Open ports", { exact: true }).uncheck()
    await expect(header).toHaveCount(0)
    await page.reload()
    await expect(page.locator("th.column").first()).toBeVisible()
    await expect(header).toHaveCount(0)
})

test("a device with many open ports keeps them on one line, and takes little room", async ({ page }) => {
    const open = Array.from({ length: 60 }, (_, index) => 8000 + 2 * index)
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const found = await response.json() as object[]
        const portScan = { at: "2026-01-01T00:00:00Z", from: 1, to: 65535, open }
        await route.fulfill({ response, json: found.map((device, index) => ({ ...device, portScan: [portScan, { ...portScan, open: [] }][index] ?? null })) })
    })
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.goto("/")
    const full = page.locator("tbody:not(.hidden-row) td.openPorts").filter({ hasText: "8000, 8002" })
    const box = await full.boundingBox()
    expect(box?.height).toBeLessThan(40)
    expect(box?.width).toBeLessThan(250)
    expect(box?.width).toBeGreaterThan(75)
    await expect(page.locator("tbody:not(.hidden-row) td.openPorts").filter({ hasText: "None" })).toHaveCount(1)
    expect(await sidewaysScroll(page)).toBe(0)
})
