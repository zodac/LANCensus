// The whole app in a real browser. It scans a network with two other containers, "laptop-wifi" and "laptop-cable".
import { expect, test, type APIRequestContext, type Page } from "@playwright/test"

interface FoundDevice {
    id: number
    name: string
    ip: string
    macs: Array<{ mac: string }>
}

const problems: string[] = []

async function devices(request: APIRequestContext): Promise<FoundDevice[]> {
    return await (await request.get("/api/devices")).json() as FoundDevice[]
}

// The two containers that are one laptop
async function laptop(request: APIRequestContext): Promise<FoundDevice[]> {
    const ips = [process.env["WIFI_IP"], process.env["CABLE_IP"]]
    return (await devices(request)).filter(device => ips.includes(device.ip))
}

async function sidewaysScroll(page: Page): Promise<number> {
    return await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
}

test.beforeEach(({ page }) => {
    problems.length = 0
    page.on("console", message => {
        if (message.type() === "error") {
            problems.push(message.text())
        }
    })
    page.on("pageerror", error => problems.push(error.message))
    page.on("request", request => {
        if (new URL(request.url()).origin !== new URL(process.env["APP_ADDRESS"] ?? "").origin) {
            problems.push(`A request left the app: ${request.url()}`)
        }
    })
})

test.afterEach(() => {
    expect(problems).toEqual([])
})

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
    await expect(page.locator("tbody tr")).toHaveCount(1)
    await page.reload()
    await expect(page.getByLabel("Category")).toHaveValue(/\d+/)
    await expect(page.getByRole("button", { name: "Offline" })).toHaveAttribute("aria-pressed", "true")
    await expect(page.locator("tbody tr")).toHaveCount(1)
})

test("new devices are marked as known, and ticked ones deleted", async ({ page, request }) => {
    await page.goto("/")
    const row = page.getByRole("row").filter({ has: page.getByRole("button", { name: /^New/ }) }).first()
    const mac = /([0-9a-f]{2}:){5}[0-9a-f]{2}/.exec(await row.innerText())?.[0] ?? "?"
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

test("categories, owners and rooms are added, renamed and deleted, except those from the settings", async ({ page }) => {
    await page.goto("/labels")
    await expect(page.getByRole("button", { name: "Edit Phone" })).toHaveCount(0)
    await expect(page.getByRole("listitem").filter({ hasText: "Phone" })).toContainText("From the CATEGORIES environment variable")
    await page.getByRole("button", { name: "Add" }).first().click()
    await page.getByLabel("Name").fill("Phone")
    await page.getByRole("radio", { name: "camera" }).check()
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.getByRole("alert")).toHaveText("That name is already in use")
    problems.length = 0 // the browser itself reports the refusal
    await page.getByLabel("Name").fill("Camera")
    await page.getByRole("button", { name: "Save" }).click()
    await page.getByRole("button", { name: "Edit Camera" }).click()
    await expect(page.getByRole("radio", { name: "camera" })).toBeChecked()
    await page.getByLabel("Find an icon").fill("fridge")
    await page.getByRole("radio", { name: "refrigerator", exact: true }).check()
    await page.getByLabel("Name").fill("Webcam")
    await page.getByRole("button", { name: "Save" }).click()
    const drawing = page.getByRole("listitem").filter({ hasText: "Webcam" }).locator(".icon")
    await expect(drawing).toHaveCSS("mask-image", /\/icons\/refrigerator\.svg/)
    const [fridge, plain] = await Promise.all(["refrigerator", "nonsense"].map(async name => (await page.request.get(`/icons/${name}.svg`)).text()))
    expect(fridge).toContain("<path")
    expect(fridge).not.toBe(plain)
    await page.getByRole("button", { name: "Delete Webcam" }).click()
    await page.getByRole("dialog").getByRole("button", { name: "Delete" }).click()
    await expect(page.getByText("Webcam")).toHaveCount(0)

    for (const [index, name] of [[1, "Sam"], [2, "Attic"]] as const) { // an owner, then a room
        await page.getByRole("button", { name: "Add" }).nth(index).click()
        await page.getByLabel("Name").fill(name)
        await page.keyboard.press("Enter")
        await expect(page.getByRole("button", { name: `Edit ${name}` })).toBeVisible()
        await page.getByRole("button", { name: `Delete ${name}` }).click()
        await page.getByRole("dialog").getByRole("button", { name: "Delete" }).click()
        await expect(page.getByRole("button", { name: `Edit ${name}` })).toHaveCount(0)
    }
})

test("a device is put in a room, and found by it", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:07", name: "Kettle" } })).json() as FoundDevice
    const room = await (await request.post("/api/rooms", { data: { name: "Kitchen" } })).json() as { id: number }
    await page.goto(`/devices/${String(added.id)}`)
    await page.getByRole("button", { name: "Edit" }).click()
    await page.getByLabel("Room").selectOption("Kitchen")
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.locator(".device-header")).toContainText("Kitchen")
    await page.getByRole("link", { name: "Back to the devices" }).click()
    await page.getByLabel("Room").selectOption("Kitchen")
    await expect(page.locator("tbody tr")).toHaveCount(1)
    await expect(page.locator("tbody tr")).toContainText("Kettle")

    // Without its room it is still there, and the filter for the room lets go
    await request.delete(`/api/rooms/${String(room.id)}`)
    await page.reload()
    await expect(page.getByLabel("Select Kettle")).toBeVisible()
    await request.delete(`/api/devices/${String(added.id)}`)
})

test("a backup brings a deleted device back", async ({ page, request }) => {
    const details = { name: "Kept / <i>safe</i>", notes: "In the attic" }
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:04" } })).json() as FoundDevice
    await request.patch(`/api/devices/${String(added.id)}`, { data: details })
    await page.goto("/about")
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

test("a device's page shows its uptime, and alerts can be switched on", async ({ page, request }) => {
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
    await page.getByLabel("Notify when it goes offline or returns").check()
    await expect(page.getByText("APPRISE_URL isn't set")).toBeVisible()
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await page.getByRole("button", { name: "Edit" }).click()
    await expect(page.getByLabel("Notify when it goes offline or returns")).toBeChecked()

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
    await page.goto("/about")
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
    for (const path of ["/", "/labels", "/about"]) {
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

test("a phone never scrolls sideways, and has a menu", async ({ page, request }) => {
    const long = "A-very-long-name-without-any-space-".repeat(5)
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:03", name: long } })).json() as FoundDevice
    await page.setViewportSize({ width: 320, height: 640 })
    for (const path of ["/", `/devices/${String(added.id)}`, "/labels", "/about"]) {
        await page.goto(path)
        await expect(page.locator("main .panel").first()).toBeVisible()
        expect(await sidewaysScroll(page), path).toBe(0)
    }
    // Nor do the buttons squeeze a device's name
    await page.goto(`/devices/${String(added.id)}`)
    for (const width of [320, 390, 480]) {
        await page.setViewportSize({ width, height: 640 })
        expect((await page.locator(".device-header .grow").boundingBox())?.width, String(width)).toBeGreaterThan(140)
    }
    await page.setViewportSize({ width: 320, height: 640 })

    const link = page.getByRole("link", { name: "Labels" })
    await expect(link).toBeHidden()
    await page.getByRole("button", { name: "Menu" }).click()
    await link.click()
    await expect(page.locator("h1")).toHaveText("Labels")
    await expect(link).toBeHidden()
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
    const allowed = /^(All|Online|Offline|New|Device.*|Owner|Room|IP address.*|Vendor|Status|Last seen|\d+ new|Menu|(24 hours|\d+ days)\s+.+)$/
    for (const path of ["/", `/devices/${String(first?.id)}`, "/labels", "/about"]) {
        await page.goto(path)
        await expect(page.locator("main .panel").first()).toBeVisible()
        for (const button of await page.getByRole("button").all()) {
            expect(await button.innerText(), path).toMatch(allowed)
        }
        await expect(page.getByRole("checkbox")).toHaveCount(0)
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
    await expect.poll(() => page.locator(".brand img").evaluate((logo: HTMLImageElement) => logo.naturalWidth)).toBeGreaterThan(0)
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
