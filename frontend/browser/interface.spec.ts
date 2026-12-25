// The whole app in a real browser. It scans a network with two other containers, "laptop-wifi" and "laptop-cable".
import { expect, test, type APIRequestContext, type Page } from "@playwright/test"
import { devices, problems, sidewaysScroll, watchForProblems, type FoundDevice } from "./app"

watchForProblems()

// The two containers that are one laptop
async function laptop(request: APIRequestContext): Promise<FoundDevice[]> {
    const ips = [process.env["WIFI_IP"], process.env["CABLE_IP"]]
    return (await devices(request)).filter(device => ips.includes(device.ip))
}

test("a laptop's Wi-Fi and Ethernet become one device, and can be split again", async ({ page, request }) => {
    await expect.poll(async () => (await laptop(request)).length).toBe(2)
    const [wifi, cable] = await laptop(request)
    await page.goto("/")
    for (const device of [wifi, cable]) {
        await page.getByRole("row").filter({ hasText: device?.macs[0]?.mac }).getByRole("checkbox").check()
    }
    await page.getByRole("button", { name: "Merge" }).click()
    await page.getByRole("dialog").getByRole("radio").first().check()
    await page.getByRole("dialog").getByRole("button", { name: "Merge" }).click()
    await expect(page.getByRole("dialog")).toBeHidden()
    const row = page.getByRole("row").filter({ hasText: "+1" })
    await expect(row).toHaveCount(1)
    await expect(row).toContainText("Online")
    expect(await laptop(request)).toHaveLength(1)

    await row.getByRole("link").first().click()
    for (const device of [wifi, cable]) {
        await expect(page.getByRole("button", { name: `Split off ${device?.macs[0]?.mac ?? "?"}` })).toBeVisible()
    }
    await page.getByRole("button", { name: /^Split off/ }).first().click()
    await page.getByRole("dialog").getByRole("button", { name: "Split" }).click()
    await expect(page.getByRole("button", { name: /^Split off/ })).toHaveCount(0)
    expect(await laptop(request)).toHaveLength(2)
})

test("a refresh loses neither an edit in progress nor the filters", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:01", name: "Before" } })).json() as FoundDevice
    await page.clock.install()
    await page.goto(`/devices/${String(added.id)}`)
    await page.getByRole("button", { name: "Edit" }).click()
    await page.getByLabel("Name").fill("AC/DC <b>speaker</b>")
    await page.getByLabel("Category").selectOption("Phone")
    await request.patch(`/api/devices/${String(added.id)}`, { data: { name: "Changed elsewhere" } })
    const refreshed = page.waitForResponse("**/api/status")
    await page.clock.fastForward(61_000)
    await refreshed
    await expect(page.locator("h1")).toHaveText("Changed elsewhere")
    await expect(page.getByLabel("Name")).toHaveValue("AC/DC <b>speaker</b>")
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.locator("h1")).toHaveText("AC/DC <b>speaker</b>")

    await page.getByRole("link", { name: "Back to the devices" }).click()
    await page.getByLabel("Category").selectOption("Phone")
    await page.getByLabel("Search devices").fill("ac/dc")
    await page.getByRole("button", { name: "Offline" }).click()
    await expect(page.locator("tbody tr:visible")).toHaveCount(1)
    await page.reload()
    await expect(page.getByLabel("Category")).toHaveValue(/\d+/)
    await expect(page.getByRole("button", { name: "Offline" })).toHaveAttribute("aria-pressed", "true")
    await expect(page.locator("tbody tr:visible")).toHaveCount(1)
})

test("new devices are marked as known, and ticked ones deleted", async ({ page, request }) => {
    await page.goto("/")
    const row = page.getByRole("row").filter({ has: page.getByRole("button", { name: /^New/ }) }).first()
    const mac = /([0-9A-F]{2}:){5}[0-9A-F]{2}/.exec(await row.innerText())?.[0] ?? "?"
    const sameRow = page.getByRole("row").filter({ hasText: mac })
    await row.getByRole("button", { name: /^New/ }).click()
    await expect(sameRow.getByRole("button", { name: /^New/ })).toHaveCount(0)
    await expect(page).toHaveURL("/")

    await request.post("/api/devices", { data: { mac: "00:11:22:00:00:02", name: "Old thing" } })
    await page.reload()
    await page.getByLabel("Select Old thing").check()
    await page.getByRole("button", { name: "Delete" }).click()
    await expect(page.getByRole("dialog")).toContainText("Old thing")
    await page.getByRole("dialog").getByRole("button", { name: "Delete" }).click()
    await expect(page.getByRole("dialog")).toBeHidden()
    await expect(page.getByLabel("Select Old thing")).toHaveCount(0)
})

test("a device is deleted from its page, after a confirmation", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:05", name: "Broken lamp" } })).json() as FoundDevice
    await page.goto(`/devices/${String(added.id)}`)
    await page.getByRole("button", { name: "Delete" }).click()
    await page.getByRole("dialog").getByRole("button", { name: "Cancel" }).click()
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await expect(page.locator("h1")).toHaveText("Broken lamp")
    await page.getByRole("button", { name: "Delete" }).click()
    await expect(page.getByRole("dialog")).toContainText("Broken lamp")
    await page.getByRole("dialog").getByRole("button", { name: "Delete" }).click()
    await expect(page).toHaveURL("/")
    await expect(page.getByLabel("Select Broken lamp")).toHaveCount(0)
    expect((await devices(request)).some(device => device.id === added.id)).toBe(false)
})

test("a backup brings a deleted device back", async ({ page, request }) => {
    const details = { name: "Kept / <i>safe</i>", notes: "In the attic" }
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:04" } })).json() as FoundDevice
    await request.patch(`/api/devices/${String(added.id)}`, { data: details })
    await page.goto("/settings")
    const downloading = page.waitForEvent("download")
    await page.getByRole("link", { name: "Download a backup" }).click()
    const download = await downloading
    expect(download.suggestedFilename()).toMatch(/^lancensus-\d{4}-\d\d-\d\d\.json$/)
    await request.delete(`/api/devices/${String(added.id)}`)

    const picker = page.getByLabel("Backup file")
    await picker.setInputFiles({ name: "photo.json", mimeType: "application/json", buffer: Buffer.from("null") })
    await expect(page.getByRole("alert")).toHaveText("photo.json isn't a LANCensus backup")
    await picker.setInputFiles(await download.path())
    await page.getByRole("dialog").getByRole("button", { name: "Restore" }).click()
    await expect(page.getByText(/^Restored: 1 device added/)).toBeVisible()
    const back = (await devices(request)).find(device => device.macs[0]?.mac === "00:11:22:00:00:04")
    expect(back).toMatchObject({ ...details, known: true })
    const file = await (await request.get("/api/backup")).text()
    expect(file).toContain(`"ip": "${process.env["WIFI_IP"] ?? "?"}"`)
})

test("a device's page shows its uptime, and it can be muted", async ({ page, request }) => {
    const wifi = (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    await page.goto(`/devices/${String(wifi?.id)}`)
    await expect(page.locator(".facts")).toContainText(/Uptime, 30 days\s*100%/)
    await expect(page.getByRole("img", { name: "Online in the last 30 days: 100%" })).toBeVisible()
    await page.getByRole("button", { name: "24 hours" }).click()
    await expect(page.getByRole("img", { name: "Online in the last 24 hours: 100%" })).toBeVisible()
    await page.getByText("Show the times").click()
    await expect(page.locator(".times li").first()).toContainText("Online:")
    await expect(page.locator(".times li").last()).toContainText("Unknown:") // before it was first seen

    await page.getByRole("button", { name: "Edit" }).click()
    await page.getByLabel("Notifications off").check()
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await page.getByRole("button", { name: "Edit" }).click()
    await expect(page.getByLabel("Notifications off")).toBeChecked()

    const never = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:06" } })).json() as FoundDevice
    await page.goto(`/devices/${String(never.id)}`)
    await expect(page.locator(".facts")).toContainText(/Uptime, 30 days\s*No data/)
})

test("a port scan finds an open port", async ({ page, request }) => {
    const wifi = (await devices(request)).find(device => device.ip === process.env["WIFI_IP"])
    await page.goto(`/devices/${String(wifi?.id)}`)
    await page.getByLabel("First port").fill("5400")
    await page.getByLabel("Last port").fill("5500")
    await page.getByRole("button", { name: "Scan ports" }).click()
    await expect(page.getByText("Finished: 1 open port.")).toBeVisible()
    await expect(page.getByRole("link", { name: "5432" })).toBeVisible()
})

test("it scans on request, and shows on every page when a scan fails", async ({ page }) => {
    await page.goto("/settings")
    await expect(page.getByText("5 seconds after each scan")).toBeVisible()
    await expect(page.getByText("Working")).toBeVisible()
    await page.getByRole("button", { name: "Scan now" }).click()
    await expect(page.getByRole("button", { name: "Scanning…" })).toBeDisabled()
    await expect(page.getByRole("button", { name: "Scan now" })).toBeEnabled({ timeout: 20_000 })

    await page.route("**/api/status", async route => {
        const response = await route.fetch()
        const status = await response.json() as { targets: object[] }
        const [target] = status.targets
        await route.fulfill({ json: { ...status, targets: [{ ...target, error: "the interface is down", failingSince: new Date().toISOString() }] } })
    })
    for (const path of ["/", "/labels", "/settings", "/about"]) {
        await page.goto(path)
        await expect(page.locator(".warnings")).toContainText("the interface is down")
    }
})

test("it works from the keyboard", async ({ page }) => {
    await page.goto("/")
    const add = page.getByRole("button", { name: "Add device" })
    await add.focus()
    await page.keyboard.press("Enter")
    await expect(page.getByLabel("MAC address")).toBeFocused()
    await page.keyboard.press("Escape")
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await expect(add).toBeFocused()
    await page.locator("tbody a.name").first().focus()
    await page.keyboard.press("Enter")
    await expect(page).toHaveURL(/\/devices\/\d+/)
    await expect(page.locator("main")).toBeFocused()
})

test("one tab is chosen at a time, and New is one of them", async ({ page, request }) => {
    await request.post("/api/devices", { data: { mac: "00:11:22:00:00:A7", name: "Known and offline" } })
    await page.goto("/")
    const tabs = page.getByRole("group", { name: "Show" })
    const known = page.getByLabel("Select Known and offline")
    await expect(tabs.getByRole("button")).toHaveText(["All", "Online", "Offline", "New"])
    for (const [tab, shown] of [["Offline", true], ["New", false], ["All", true]] as const) {
        await tabs.getByRole("button", { name: tab }).click()
        await expect(tabs.locator("[aria-pressed=true]")).toHaveText([tab])
        await expect(known).toBeVisible({ visible: shown })
    }
    await page.getByRole("button", { name: /^\d+ new$/ }).click()
    await expect(tabs.locator("[aria-pressed=true]")).toHaveText(["New"])
    await expect(known).toBeHidden()
})

test("the columns keep their widths, whatever the filters hide", async ({ page, request }) => {
    const long = { mac: "00:11:22:00:00:A8", name: "The only device with such a very long name, by far" }
    const added = await (await request.post("/api/devices", { data: long })).json() as FoundDevice
    const owner = await (await request.post("/api/owners", { data: { name: "Somebody with a long name" } })).json() as { id: number }
    await request.patch(`/api/devices/${String(added.id)}`, { data: { ownerId: owner.id } })
    await page.goto("/")
    const device = page.getByLabel(`Select ${long.name}`)
    const widths = async (): Promise<number[]> => await page.locator("thead th").evaluateAll(cells => cells.map(cell => cell.getBoundingClientRect().width))
    for (const width of [1280, 1920, 390]) {
        await page.setViewportSize({ width, height: 800 })
        await page.getByRole("button", { name: "All", exact: true }).click()
        await expect(device).toBeVisible()
        const all = await widths()
        for (const tab of ["Online", "New", "Offline"]) {
            await page.getByRole("group", { name: "Show" }).getByRole("button", { name: tab }).click()
            await expect(device).toBeVisible({ visible: tab === "Offline" })
            expect(await widths(), `${tab} at ${String(width)}`).toEqual(all)
        }
    }
    // Also with nothing left, and what is hidden takes no room
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.getByRole("button", { name: "All", exact: true }).click()
    const all = await widths()
    await page.getByLabel("Search devices").fill("no such device")
    await expect(page.getByText("No device matches.")).toBeVisible()
    expect(await widths()).toEqual(all)
    expect((await page.locator(".hidden-rows").boundingBox())?.height).toBe(0)
    await request.delete(`/api/devices/${String(added.id)}`)
    await request.delete(`/api/owners/${String(owner.id)}`)
})

async function pretendToBe(page: Page, user: object | null, ways: object = {}): Promise<void> {
    await page.route("**/api/me", route => route.fulfill({ json: { signIn: true, oidc: true, provider: "Authelia", password: true, ...ways, user } }))
}

test("a stranger sees only the sign-in page", async ({ page }) => {
    const asked: string[] = []
    page.on("request", request => asked.push(new URL(request.url()).pathname))
    await pretendToBe(page, null)
    await page.goto("/devices/1?sign-in=denied")
    await expect(page.getByRole("alert")).toHaveText("Your account isn't in a group that may use Tom & Jerry.")
    await expect(page.getByRole("link", { name: "Log in with Authelia" })).toHaveAttribute("href", "/auth/login?to=%2Fdevices%2F1")
    await expect(page.getByRole("navigation")).toHaveCount(0)
    expect(asked.filter(path => path.startsWith("/api/"))).toEqual(["/api/me"])
})

test("a password logs in without the provider", async ({ page }) => {
    await pretendToBe(page, null, { oidc: false, provider: "" })
    await page.route("**/auth/password", async route => {
        const right = (route.request().postDataJSON() as { password: string }).password === "twelve chars"
        if (right) {
            await pretendToBe(page, { name: "boss", role: "admin" })
        }
        await route.fulfill(right ? { status: 204 } : { status: 403, json: { error: "that username or password is wrong" } })
    })
    await page.goto("/about?sign-in=out")
    await expect(page.getByText("You are logged out.")).toBeVisible()
    await expect(page.getByRole("link")).toHaveCount(0)
    await page.getByLabel("Username").fill("boss")
    await page.getByLabel("Password").fill("wrong")
    await page.keyboard.press("Enter")
    await expect(page.getByRole("alert")).toHaveText("That username or password is wrong")
    problems.length = 0 // the browser itself reports the refusal
    await page.getByLabel("Password").fill("twelve chars")
    await page.keyboard.press("Enter")
    await expect(page.locator("h1")).toHaveText("About")
    await expect(page.getByLabel("Logged in as boss")).toBeVisible()
    await expect(page).toHaveURL("/about")
})

test("both ways in are offered, and a provider alone is gone to directly", async ({ page }) => {
    await page.route("**/auth/login?*", route => route.fulfill({ contentType: "text/html", body: "<title>The provider</title>" }))
    await pretendToBe(page, null)
    await page.goto("/about")
    await expect(page.getByRole("button", { name: "Log in" })).toBeVisible()
    await expect(page.getByRole("link", { name: "Log in with Authelia" })).toBeVisible()
    await pretendToBe(page, null, { password: false })
    await page.goto("/about")
    await expect(page).toHaveURL("/auth/login?to=%2Fabout")
    // Otherwise logging out, or a failure, would lead straight back in
    for (const result of ["out", "denied"]) {
        await page.goto(`/?sign-in=${result}`)
        await expect(page.getByRole("link", { name: "Log in with Authelia" })).toBeVisible()
        await expect(page.getByLabel("Password")).toHaveCount(0)
    }
})

test("a viewer finds nothing that changes anything", async ({ page, request }) => {
    await pretendToBe(page, { name: "Zoë", role: "viewer" })
    const [first] = await devices(request)
    // Every button that is left. The user menu is a <summary>
    const allowed = /^(All|Online|Offline|New|Device.*|Owner|Room|IP address.*|Vendor|Status|Uptime.*|Last seen|Columns|\d+ new|Menu|(24 hours|\d+ days)\s+.+)$/
    for (const path of ["/", `/devices/${String(first?.id)}`, "/about"]) {
        await page.goto(path)
        await expect(page.locator("main .panel").first()).toBeVisible()
        await expect(page.getByRole("navigation").locator(".links a")).toHaveText(["Devices", "About"])
        for (const button of await page.getByRole("button").all()) {
            expect(await button.innerText(), path).toMatch(allowed)
        }
        await expect(page.getByRole("checkbox")).toHaveCount(0)
    }
    for (const path of ["/labels", "/settings"]) {
        await page.goto(path)
        await expect(page.getByText("There is no such page.")).toBeVisible()
    }
    await page.getByLabel("Logged in as Zoë").click()
    await expect(page.getByText("Viewer: may look")).toBeVisible()
    await expect(page.getByRole("button", { name: "Log out" })).toBeVisible()
})

test("an expired session blocks everything until the next login", async ({ page, request }) => {
    const [first] = await devices(request)
    await pretendToBe(page, { name: "Zoë", role: "admin" })
    await page.goto(`/devices/${String(first?.id)}`)
    await page.getByRole("button", { name: "Edit" }).click()
    await page.getByLabel("Notes").fill("Typed for a long time")
    const everything = /\/api\/(devices|status|categories|owners|rooms)/
    await page.route(everything, route => route.fulfill({ status: 401, json: { error: "no" } }))
    await page.getByRole("button", { name: "Save" }).click()
    const expired = page.getByRole("alertdialog", { name: "Your session has expired" })
    await expect(expired).toBeVisible()
    await expect(expired.getByRole("link", { name: "Log in" })).toHaveAttribute("href", `/devices/${String(first?.id)}`)
    await page.keyboard.press("Escape")
    await page.keyboard.press("Escape")
    await expect(expired).toBeVisible()
    await expect(page.getByRole("button", { name: "Save" }).click({ timeout: 500 })).rejects.toThrow()
    problems.length = 0 // the browser itself reports the refusals

    // Logged in again in another tab: the edit is still there
    await page.unroute(everything)
    await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")))
    await expect(expired).toHaveCount(0)
    await expect(page.getByLabel("Notes")).toHaveValue("Typed for a long time")
})

test("the app has the title from its settings, and a logo", async ({ page }) => {
    await page.goto("/")
    await expect(page.locator(".brand")).toHaveText("Tom & Jerry")
    await expect(page).toHaveTitle(/^Tom & Jerry/)
    await expect(page.locator(".version")).toHaveText(/^LANCensus v\d+\.\d+\.\d+$/)
    await expect.poll(() => page.locator(".brand img").evaluate((logo: HTMLImageElement) => logo.naturalWidth)).toBeGreaterThan(0)
})

test("the list shows each device's last day, and fills the window", async ({ page }) => {
    // The app has only just started, and the current hour isn't shown
    const hours = [...Array<string>(22).fill("unknown"), "partial", "online"]
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const devices = await response.json() as object[]
        await route.fulfill({ response, json: devices.map(device => ({ ...device, hours, hoursUntil: new Date(2026, 0, 2, 5).toISOString() })) })
    })
    await page.goto("/")
    const row = page.getByRole("row").filter({ hasText: process.env["WIFI_IP"] })
    const day = row.getByRole("img", { name: /^Online in 2 of the last 24 hours, 1 of them only partly$/ })
    // The last bar, which says its hour under the mouse
    await expect(day.locator("path.online")).toHaveAttribute("d", "M138 0h5v20h-5z")
    await day.hover({ position: { x: ((await day.boundingBox())?.width ?? 0) - 3, y: 5 } })
    await expect(day.locator("title")).toHaveText(/^Online: 4:00.AM to 5:00.AM$/)
    for (const width of [820, 1024, 1280, 1920, 2560]) {
        await page.setViewportSize({ width, height: 800 })
        const panel = await page.locator(".table").boundingBox()
        expect((panel?.x ?? 0) + (panel?.width ?? 0), String(width)).toBeCloseTo(width - 24, 0)
        expect(await sidewaysScroll(page), String(width)).toBe(0)
        const hidden = await page.locator(".table").evaluate(table => table.scrollWidth - table.clientWidth)
        expect(hidden > 0, `${String(width)}: a narrow window scrolls the table`).toBe(width < 1100)
    }
    // A phone keeps a MAC address on one line
    await page.setViewportSize({ width: 390, height: 800 })
    expect((await page.locator("td .mono.small").first().boundingBox())?.height).toBeLessThan(20)
    // To its last column
    await page.setViewportSize({ width: 820, height: 800 })
    await page.getByRole("button", { name: "Last seen" }).click()
    await expect(page.locator("th[aria-sort]")).toContainText("Last seen")
})

test("columns are moved on the table's header, and hidden, and stay so", async ({ page }) => {
    const headers = async (): Promise<string[]> => (await page.locator("th.column").allInnerTexts()).map(text => text.replace(/[▲▼]/, "").trim())
    const usual = ["Device", "Owner", "Room", "IP address", "Vendor", "Status", "Uptime (24h)", "Last seen"]
    const middle = async (name: string): Promise<{ x: number, y: number, width: number }> => {
        const box = await page.locator("th.column").filter({ hasText: name }).boundingBox()
        return box ? { x: box.x + box.width / 2, y: box.y + box.height / 2, width: box.width } : { x: 0, y: 0, width: 0 }
    }
    await page.goto("/")
    await expect.poll(headers).toEqual(usual)
    const sorted = page.locator("th[aria-sort]")
    await expect(sorted).toContainText("IP address")

    // Dragged by its button, and that doesn't sort
    const from = await page.getByRole("button", { name: "Status" }).boundingBox()
    const to = await middle("Owner")
    await page.mouse.move((from?.x ?? 0) + 10, to.y)
    await page.mouse.down()
    await page.mouse.move(to.x - to.width / 4, to.y, { steps: 5 })
    await expect(page.locator(".drop-before")).toContainText("Owner")
    await page.mouse.up()
    const moved = ["Device", "Status", "Owner", "Room", "IP address", "Vendor", "Uptime (24h)", "Last seen"]
    await expect.poll(headers).toEqual(moved)
    await expect(sorted).toContainText("IP address")
    await expect(page.locator("tbody tr").first().locator("td").nth(2)).toHaveText(/Online|Offline|Unknown/)
    await page.getByRole("button", { name: "Vendor" }).click()
    await expect(sorted).toContainText("Vendor")

    // The menu, from the keyboard
    await page.getByRole("button", { name: "Columns" }).focus()
    await page.keyboard.press("Enter")
    const menu = page.getByRole("group", { name: "Columns" })
    await expect(menu.getByLabel("Device", { exact: true })).toBeDisabled()
    await menu.getByLabel("Room", { exact: true }).uncheck()
    const left = menu.getByRole("button", { name: "Move Last seen left" })
    await left.focus()
    await page.keyboard.press("Enter")
    await expect(left).toBeFocused()
    await page.keyboard.press("Escape")
    await expect(menu).toBeHidden()
    const chosen = ["Device", "Status", "Owner", "IP address", "Vendor", "Last seen", "Uptime (24h)"]
    await expect.poll(headers).toEqual(chosen)
    await page.reload()
    await expect.poll(headers).toEqual(chosen)

    await page.getByRole("button", { name: "Columns" }).click()
    await menu.getByRole("button", { name: "Reset" }).click()
    await expect.poll(headers).toEqual(usual)
})

test("the logo leads to the devices", async ({ page }) => {
    await page.goto("/about")
    await page.getByRole("link", { name: "Tom & Jerry" }).click()
    await expect(page).toHaveURL("/")
    await expect(page.locator("tbody tr").first()).toBeVisible()
})

test("the sidebar can be made wider and narrower, and stays so", async ({ page }) => {
    const width = async (): Promise<number | undefined> => (await page.locator("#sidebar").boundingBox())?.width
    const drag = async (from: number, to: number): Promise<void> => {
        await page.mouse.move(from, 300)
        await page.mouse.down()
        await page.mouse.move(to, 320, { steps: 4 })
        await page.mouse.up()
    }
    await page.goto("/")
    await expect.poll(width).toBe(224)
    await drag(224, 300)
    await expect.poll(width).toBe(300)
    await page.reload()
    await expect.poll(width).toBe(300)
    await drag(300, 20)
    await expect.poll(width).toBe(180)
    const splitter = page.getByRole("separator", { name: "Sidebar width" })
    await splitter.focus()
    await page.keyboard.press("ArrowRight")
    await expect.poll(width).toBe(196)
    await splitter.dblclick()
    await expect.poll(width).toBe(224)
    await page.setViewportSize({ width: 390, height: 640 })
    await expect(splitter).toBeHidden()
})

test("a click on a row opens the device with a short animation, unless the browser asks for none", async ({ page }) => {
    const animation = async (): Promise<string> => await page.locator(".device-page").evaluate(opened => getComputedStyle(opened).animationName)
    for (const [reducedMotion, name] of [["no-preference", "open"], ["reduce", "none"]] as const) {
        await page.emulateMedia({ reducedMotion })
        await page.goto("/")
        await page.locator("tbody tr").first().locator("td").last().click()
        await expect(page).toHaveURL(/\/devices\/\d+/)
        expect(await animation()).toBe(name)
    }
})

test("the notification settings can be changed, and tested", async ({ page }) => {
    const tested: unknown[] = []
    await page.route("**/api/notifications/test", async route => {
        tested.push(route.request().postDataJSON())
        await route.fulfill({ status: 204 })
    })
    await page.goto("/")
    await page.getByRole("link", { name: "Settings" }).click()
    await expect(page.locator("h1")).toHaveText("Settings")
    const deleted = page.getByLabel("A device is deleted")
    const moved = page.getByLabel("has a new IP address")
    await expect(deleted).toBeChecked()
    await expect(moved).not.toBeChecked()
    await expect(page.getByText("Off, as there is no address")).toBeVisible()
    await expect(page.getByRole("button", { name: "Send a test" })).toHaveCount(0)

    await deleted.uncheck()
    await moved.check()
    await page.getByLabel("Hours offline").fill("48")
    await page.getByLabel("Apprise tag").fill("network")
    await page.getByLabel("Apprise address").fill("apprise:8000")
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.getByRole("alert")).toHaveText("The address must be a full one starting with http:// or https://")
    expect(problems.splice(0)).toHaveLength(1) // the browser logs the refused request
    await page.getByLabel("Apprise address").fill("http://127.0.0.1:1/notify/secret")
    await page.getByRole("button", { name: "Send a test" }).click() // before it is saved
    await expect(page.getByText("Apprise accepted it.")).toBeVisible()
    await expect(page.getByText("Off, as there is no address")).toBeVisible()
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.getByText("Saved.", { exact: true })).toBeVisible()
    await page.getByRole("button", { name: "Send a test" }).click()
    await expect(page.getByText("Apprise accepted it.")).toBeVisible()
    expect(tested).toEqual([{ tag: "network", url: "http://127.0.0.1:1/notify/secret" }, { tag: "network", url: "http://127.0.0.1:1/notify/secret" }])

    await page.reload()
    await expect(moved).toBeChecked()
    await expect(deleted).not.toBeChecked()
    await expect(page.getByLabel("Hours offline")).toHaveValue("48")
    await expect(page.getByLabel("Apprise tag")).toHaveValue("network")
    await expect(page.getByLabel("Apprise address")).toHaveValue("http://127.0.0.1:1/notify/secret")
    await page.getByLabel("Apprise address").fill("")
    await expect(page.getByRole("button", { name: "Send a test" })).toHaveCount(0)
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.getByText("Off, as there is no address")).toBeVisible()
})

test("its own fonts are used, with a slash through every zero", async ({ page }) => {
    await page.goto("/")
    const address = page.locator(".mono").first()
    await address.waitFor()
    const loaded = await page.evaluate(async () => {
        await document.fonts.ready
        return [...document.fonts].filter(font => font.status === "loaded").map(font => font.family.replaceAll('"', "")).sort()
    })
    expect(loaded).toEqual(["Chivo", "Chivo Mono"])
    for (const text of [address, page.getByRole("button", { name: "Scan now" })]) {
        await expect(text).toHaveCSS("font-variant-numeric", "slashed-zero")
    }
})

test("the theme follows the browser", async ({ page }) => {
    const background = async (scheme: "dark" | "light"): Promise<string> => {
        await page.emulateMedia({ colorScheme: scheme })
        return await page.evaluate(() => getComputedStyle(document.body).backgroundColor)
    }
    await page.goto("/")
    expect(await background("dark")).toBe("rgb(15, 23, 42)")
    expect(await background("light")).toBe("rgb(241, 245, 249)")
})
