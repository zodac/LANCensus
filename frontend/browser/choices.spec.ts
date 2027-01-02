// The app's own lists to choose from, the columns' widths, DNS names, and what stays in place, in a real browser.
import { expect, test, type APIRequestContext, type Locator, type Page } from "@playwright/test"
import { devices, opened, pick, problems, watchForProblems, type FoundDevice } from "./app"

watchForProblems()

const made: string[] = []

async function create(request: APIRequestContext, path: string, data: object): Promise<number> {
    const { id } = await (await request.post(path, { data })).json() as FoundDevice
    made.push(`${path}/${String(id)}`)
    return id
}

test.afterEach(async ({ request }) => {
    for (const path of made.splice(0)) {
        await request.delete(path)
    }
})

test("a filter takes several values, and the browser remembers them", async ({ page, request }) => {
    for (const [index, name] of ["Phone", "Laptop", "TV"].entries()) {
        const deviceTypeId = await create(request, "/api/device-types", { name: `My ${name}`, icon: "cpu" })
        const id = await create(request, "/api/devices", { mac: `00:11:22:00:00:E${String(index)}`, name: `A ${name}` })
        await request.patch(`/api/devices/${String(id)}`, { data: { deviceTypeId } })
    }
    await page.goto("/")
    const names = page.locator("tbody:not(.hidden-row) .name")
    await pick(page, "Device type", "My Phone", "My Laptop")
    await expect(names).toHaveText(["A Phone", "A Laptop"])
    await page.reload()
    await expect(names).toHaveText(["A Phone", "A Laptop"])
    await page.getByRole("button", { name: "Device type: My Laptop, My Phone" }).click()
    await expect(page.getByRole("option", { selected: true })).toHaveText(["My Laptop", "My Phone"])
    await page.keyboard.press("Escape")
    // Nothing is left of a choice that is taken back
    await page.getByRole("button", { name: /^Device type: / }).click()
    const phone = page.getByRole("option", { name: "My Phone", exact: true })
    await phone.click()
    await page.mouse.move(0, 0)
    await expect(phone).toHaveAttribute("aria-selected", "false")
    await expect(phone).toHaveCSS("background-color", "rgba(0, 0, 0, 0)")
    await page.keyboard.press("Escape")
    await expect(names).toHaveText(["A Laptop"])
    await pick(page, "Device type", "All device types")
    await expect(names.filter({ hasText: "A TV" })).toHaveCount(1)

    // From before a filter could have several
    await page.evaluate(() => { localStorage.setItem("lancensus.view", JSON.stringify({ filters: { tab: "all", deviceType: "none", owner: "" } })) })
    await page.reload()
    await expect(page.getByRole("button", { name: "Device type: No device type" })).toBeVisible()
})

test("a click on a device's label filters the list by it, and doesn't open the device", async ({ page, request }) => {
    const phone = await create(request, "/api/device-types", { name: "My Phone", icon: "cpu" })
    const laptop = await create(request, "/api/device-types", { name: "My Laptop", icon: "cpu" })
    const [ann, bob] = [await create(request, "/api/owners", { name: "Ann" }), await create(request, "/api/owners", { name: "Bob" })]
    const room = await create(request, "/api/rooms", { name: "Attic" })
    for (const [index, [name, deviceTypeId, ownerId]] of ([["Radio 1", phone, ann], ["Radio 2", phone, bob], ["Radio 3", laptop, ann]] as const).entries()) {
        const id = await create(request, "/api/devices", { mac: `00:11:22:00:00:E${String(index)}`, name })
        await request.patch(`/api/devices/${String(id)}`, { data: { deviceTypeId, ownerId, roomId: room } })
    }
    await page.goto("/")
    const names = page.locator("tbody:not(.hidden-row) .name")
    const label = (device: string, name: string): Locator => page.getByRole("row").filter({ hasText: device }).getByRole("button", { name: `Show only ${name}` })
    await pick(page, "Device type", "My Phone", "My Laptop")
    await expect(names).toHaveText(["Radio 1", "Radio 2", "Radio 3"])
    await label("Radio 1", "My Phone").click()
    await expect(names).toHaveText(["Radio 1", "Radio 2"])
    await expect(page.getByRole("button", { name: "Device type: My Phone" })).toBeVisible()
    await label("Radio 1", "Ann").focus()
    await page.keyboard.press("Enter")
    await expect(names).toHaveText(["Radio 1"])
    await label("Radio 1", "Attic").click()
    await expect(page.getByRole("button", { name: "Room: Attic" })).toBeVisible()
    await expect(page).toHaveURL(/\/\?deviceType=\d+&owner=\d+&room=\d+$/)

    // One button takes the search and every menu back, but not the tab
    const clear = page.getByRole("button", { name: "Clear filters" })
    const tab = page.getByRole("group", { name: "Show" }).getByRole("button", { name: "Offline" })
    await tab.click()
    await page.getByLabel("Search devices").fill("Radio 1")
    await clear.click()
    await expect(clear).toHaveCount(0)
    await expect(page.locator("main")).toBeFocused()
    await expect(page.getByLabel("Search devices")).toHaveValue("")
    await expect(page.getByRole("button", { name: "Device type: All device types" })).toBeVisible()
    await expect(page.getByRole("button", { name: "Room: All rooms" })).toBeVisible()
    await expect(tab).toHaveAttribute("aria-pressed", "true")
    await page.getByLabel("Search devices").fill("Radio 1")
    await expect(clear).toBeVisible()

    // Every device has it, so there is no menu, and nothing is kept for when there is one
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const found = await response.json() as object[]
        await route.fulfill({ response, json: found.map(device => ({ ...device, roomId: room })) })
    })
    await page.evaluate(() => { localStorage.clear() })
    await page.reload()
    await expect(page.getByRole("button", { name: /^Room: / })).toHaveCount(0)
    await label("Radio 1", "Attic").click()
    await expect(page).toHaveURL(/\/\?show=offline&search=Radio\+1$/)
    expect(await page.evaluate(() => localStorage.getItem("lancensus.view"))).toBeNull()
})

test("a label is chosen from a list in its colours, also from the keyboard", async ({ page, request }) => {
    for (let index = 0; index < 20; index++) {
        await create(request, "/api/owners", { name: `Person ${String.fromCharCode(65 + index)}` })
    }
    const id = await create(request, "/api/devices", { mac: "00:11:22:00:00:E4", name: "Lamp" })
    await page.goto(`/devices/${String(id)}`)
    const types = page.getByRole("button", { name: /^Device type: / })
    await types.click()
    await expect(page.getByRole("option", { name: "Phone", exact: true }).locator(".pill .icon")).toBeVisible()
    await expect(page.getByRole("option").first()).toHaveText("No device type")
    await page.keyboard.press("Escape")
    await expect(types).toBeFocused()

    const owners = page.getByRole("button", { name: /^Owner: / })
    await owners.focus()
    await page.keyboard.press("Enter")
    const list = page.getByRole("listbox", { name: "Owner" })
    await expect(list.getByRole("option").first()).toBeFocused()
    expect(await list.evaluate(one => one.scrollHeight > one.clientHeight)).toBe(true)
    await expect(list).toBeInViewport({ ratio: 1 })
    await page.keyboard.press("End")
    await expect(list.getByRole("option").last()).toBeFocused()
    await page.keyboard.type("person c")
    await expect(list.getByRole("option", { name: "Person C" })).toBeFocused()
    await page.keyboard.press("ArrowDown")
    await page.keyboard.press("Enter")
    await expect(list).toBeHidden()
    await expect(owners).toHaveAccessibleName("Owner: Person D")
    await expect(page.locator(".device-header .name-line")).toHaveText(/KnownDevice typePerson DRoom$/)
})

test("a column is resized with the mouse or the keyboard, and stays so until it is reset", async ({ page }) => {
    await page.setViewportSize({ width: 1600, height: 800 })
    await page.goto("/")
    await opened(page)
    const header = page.locator("th.column").filter({ hasText: "Vendor" })
    const width = async (): Promise<number> => Math.round((await header.boundingBox())?.width ?? 0)
    const usual = await width()
    const order = await page.locator("th.column").allTextContents()
    const handle = await header.locator(".resize-handle").boundingBox()
    const [x, y] = [(handle?.x ?? 0) + 4, (handle?.y ?? 0) + 10]
    await page.mouse.move(x, y)
    await page.mouse.down()
    await page.mouse.move(x + 100, y, { steps: 4 })
    await page.mouse.up()
    expect(await width()).toBe(usual + 100)
    expect(await page.locator("th.column").allTextContents()).toEqual(order) // it neither moved nor sorted
    await header.getByRole("button").focus()
    await page.keyboard.press("Shift+ArrowLeft")
    expect(await width()).toBe(usual + 84)
    await page.reload()
    await expect.poll(width).toBe(usual + 84)
    await header.locator(".resize-handle").dblclick()
    await expect.poll(width).toBe(usual)
})

// Instead of what the scan finds
async function nameByDNS(page: Page, dnsName: string): Promise<void> {
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const found = await response.json() as Array<{ ip: string, macs: object[] }>
        await route.fulfill({ response, json: found.map(one => one.ip === process.env["WIFI_IP"] ? { ...one, macs: one.macs.map(mac => ({ ...mac, dnsName })) } : one) })
    })
}

test("the IP column has the DNS name above the IP, and both are links", async ({ page, request }) => {
    const ip = process.env["WIFI_IP"] ?? "?"
    await nameByDNS(page, "laptop.example.lan")
    await page.goto("/")
    await page.getByLabel("Search devices").fill("example.lan")
    const cell = page.locator("tbody:not(.hidden-row) td.ip")
    await expect(cell).toHaveCount(1)
    await expect(cell.getByRole("link")).toHaveText(["laptop.example.lan", ip])
    await expect(cell.getByRole("link").first()).toHaveAttribute("href", "http://laptop.example.lan")
    await expect(cell.getByRole("link").last()).toHaveAttribute("href", `http://${ip}`)
    const id = (await devices(request)).find(device => device.ip === ip)?.id
    await page.goto(`/devices/${String(id)}`)
    await expect(page.locator(".facts").getByRole("link", { name: "laptop.example.lan" })).toBeVisible()

    // Nor is a name that the device gave itself by mDNS there, but it is still the title
    await page.unroute("**/api/devices")
    await nameByDNS(page, "laptop.local")
    await page.reload()
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("laptop.local")
    await expect(page.locator(".address-lines").getByRole("link")).toHaveText([ip])
    await page.goto("/")
    await page.getByLabel("Search devices").fill("laptop.local")
    await expect(cell.getByRole("link")).toHaveText([ip])

    // Not one that is no host
    await page.unroute("**/api/devices")
    await nameByDNS(page, "evil/<b>path")
    await page.goto("/")
    await page.getByLabel("Search devices").fill(ip)
    await expect(cell.getByRole("link")).toHaveText([ip])
})

test("an IP without a name above it isn't cut short because others have one", async ({ page }) => {
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const [model] = await response.json() as object[]
        const json = ["10.213.79.1", "10.213.79.20", "10.213.79.21", "10.213.79.22", "10.213.79.23"]
            .map((ip, index) => ({ ...model, id: index + 1, ip, dnsName: index === 0 ? "" : "tv.lan", macs: [] }))
        await route.fulfill({ response, json })
    })
    await page.setViewportSize({ width: 1280, height: 800 })
    await page.goto("/")
    const links = page.locator("tbody:not(.hidden-row) td.ip .mono")
    await expect(links).toHaveCount(5)
    await page.evaluate(() => document.fonts.ready)
    await expect.poll(() => links.evaluateAll(all => all.filter(link => link.scrollWidth > link.clientWidth).map(link => link.textContent))).toEqual([])
})

test("a device can't break the list with the name it gives itself", async ({ page }) => {
    const ip = process.env["WIFI_IP"] ?? "?"
    await page.setViewportSize({ width: 1920, height: 1000 })
    const row = page.locator("tbody:not(.hidden-row) tr").filter({ hasText: ip })
    for (const name of ["a".repeat(200), "<img src=x onerror=document.title='owned'>"]) {
        await nameByDNS(page, name)
        await page.goto("/")
        await expect(row.locator(".name")).toHaveText(name)
        expect((await row.locator(".name").boundingBox())?.width).toBeLessThanOrEqual(220)
        await expect(row.locator("img")).toHaveCount(0)
        await expect(page).not.toHaveTitle("owned")
        await page.unroute("**/api/devices")
    }
})

test("a DNS name is typed on the device's page, moves nothing there, and clearing it brings the scanned one back", async ({ page, request }) => {
    const ip = process.env["WIFI_IP"] ?? "?"
    const id = (await devices(request)).find(device => device.ip === ip)?.id
    // With a name of its own, as the DNS name would otherwise be the title too, and a long title wraps while editing
    await request.patch(`/api/devices/${String(id)}`, { data: { name: "Laptop" } })
    const box = page.locator(".address-lines")
    const field = page.getByRole("textbox", { name: "DNS name" })
    const places = async (): Promise<unknown> => await Promise.all([box, box.getByRole("link").last(), page.locator(".facts"), page.getByRole("heading", { name: "Uptime" })].map(one => one.boundingBox()))
    const edit = async (name: string): Promise<void> => {
        await opened(page)
        await expect(page.locator(".facts")).toContainText("%")
        const before = await places()
        await page.getByRole("button", { name: "Edit DNS name" }).click()
        expect(await places()).toEqual(before)
        await field.fill(name)
        await page.keyboard.press("Enter")
    }
    // No line is kept free for a name that isn't there, and the boxes are all as high as the one with the most lines
    const heights = async (): Promise<number[]> => await page.locator(".facts > div").evaluateAll(all => [...new Set(all.map(one => one.getBoundingClientRect().height))])
    await nameByDNS(page, "")
    await page.goto(`/devices/${String(id)}`)
    await expect(box.getByRole("link")).toHaveText([ip])
    await opened(page)
    const [low = 0, ...others] = await heights()
    expect(others).toEqual([])
    expect(low).toBeLessThan(65)
    await edit("my-laptop.lan")
    await expect(box.getByRole("link")).toHaveText(["my-laptop.lan", ip])
    expect(await heights()).toHaveLength(1)
    expect((await heights())[0]).toBeGreaterThan(low + 15)
    await page.unroute("**/api/devices")
    const long = "a-very-long-name-for-a-laptop.in-the-living-room.home.arpa"
    const height = (await box.boundingBox())?.height
    await edit(long)
    await expect(box.getByRole("link")).toHaveText([long, ip])
    expect((await box.boundingBox())?.height).toBe(height)
    await box.getByRole("link").first().hover()
    await expect(page.getByRole("tooltip")).toHaveText(long)
    await edit(" other.lan ")
    await expect(box.getByRole("link")).toHaveText(["other.lan", ip])
    await page.getByRole("link", { name: "Devices", exact: true }).click()
    await page.getByLabel("Search devices").fill("other.lan")
    await expect(page.locator("tbody:not(.hidden-row) td.ip").getByRole("link").first()).toHaveAttribute("href", "http://other.lan")

    await nameByDNS(page, "scanned.lan")
    await page.goto(`/devices/${String(id)}`)
    await edit("")
    await expect(box.getByRole("link")).toHaveText(["scanned.lan", ip])

    await page.getByRole("button", { name: "Edit DNS name" }).click()
    await expect(field).toHaveAttribute("placeholder", "scanned.lan")
    await field.fill("http://wrong/")
    await page.keyboard.press("Enter")
    await expect(page.getByRole("alert")).toContainText("DNS name can only have letters")
    problems.length = 0 // the browser itself reports the refusal

    // Without a name, the title is the DNS name, and so is what the empty field shows
    await request.patch(`/api/devices/${String(id)}`, { data: { name: "" } })
    await page.reload()
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("scanned.lan")
    await page.getByRole("button", { name: "Edit name" }).click()
    await expect(page.getByRole("textbox", { name: "Name", exact: true })).toHaveAttribute("placeholder", "scanned.lan")
})

test("a table's header stays while the page scrolls past it, and a button goes back to the top", async ({ page, request }) => {
    for (let index = 0; index < 15; index++) {
        await create(request, "/api/devices", { mac: `00:11:22:00:00:${(0xe0 + index).toString(16)}`, name: `Long ${String(index)}` })
    }
    const top = async (selector: string): Promise<number> => Math.round((await page.locator(selector).boundingBox())?.y ?? -1)
    const button = page.getByRole("button", { name: "Back to top" })
    for (const [width, fits] of [[1280, true], [390, false]] as const) { // a phone scrolls the table sideways
        await page.setViewportSize({ width, height: 500 })
        await page.goto("/")
        await opened(page)
        await expect(page.locator(".table.fits")).toHaveCount(fits ? 1 : 0)
        await expect(button).toBeHidden()
        const usual = await top("thead")
        await page.evaluate(() => { scrollTo(0, 600) })
        await expect.poll(async () => await top("thead"), { message: String(width) }).toBe(0)
        expect(await top(".top-bar")).toBe(-600)
        // Its buttons still work there, and are above the rows
        await page.locator("th").getByRole("button", { name: "Device Name" }).click()
        await expect(page.locator("th[aria-sort]")).toContainText("Device Name")

        // Nor does the button cover the pages' buttons at the end
        await page.evaluate(() => { scrollTo(0, 100_000) })
        await expect(button).toBeInViewport({ ratio: 1 })
        const [end, itself] = [await page.locator("main > :last-child").boundingBox(), await button.boundingBox()]
        expect((end?.y ?? 0) + (end?.height ?? 0)).toBeLessThanOrEqual(itself?.y ?? 0)
        // It passes what is between
        const passed = await button.evaluate(async one => {
            const places: number[] = []
            window.addEventListener("scroll", () => places.push(scrollY))
            ;(one as HTMLElement).click()
            await new Promise(resolve => { setTimeout(resolve, 600) })
            return places
        })
        expect(passed.length).toBeGreaterThan(3)
        expect(passed.at(-1)).toBe(0)
        await expect(button).toBeHidden()
        await expect(page.locator("main")).toBeFocused()
        await expect.poll(async () => await top("thead")).toBe(usual)
    }
})

test("a scrollbar moves nothing, and leaves no gap when there is none", async ({ playwright }) => {
    const browser = await playwright.chromium.launch({ ignoreDefaultArgs: ["--hide-scrollbars"] })
    const page = await browser.newPage({ baseURL: process.env["APP_ADDRESS"] ?? "", viewport: { width: 1280, height: 2000 } })
    await page.goto("/")
    await opened(page)
    const places = async (): Promise<unknown> => await page.evaluate(() => [".top-bar", ".theme-button", ".tiles", ".table"].map(selector => {
        const { left, right } = document.querySelector(selector)?.getBoundingClientRect() ?? { left: 0, right: 0 }
        return [left, right]
    }))
    const scrollbar = async (): Promise<number> => await page.evaluate(() => innerWidth - document.documentElement.clientWidth)
    const before = await places()
    expect(await scrollbar()).toBe(0)
    expect((await page.locator(".top-bar").boundingBox())?.width).toBe(1280 - ((await page.locator("#sidebar").boundingBox())?.width ?? 0))
    await page.setViewportSize({ width: 1280, height: 400 })
    await expect.poll(scrollbar).toBeGreaterThan(0)
    expect(await places()).toEqual(before)
    await page.evaluate(() => { scrollTo(1000, 0) })
    expect(await page.evaluate(() => scrollX)).toBe(0)
    await browser.close()
})

test("the sidebar's width changes gradually, unless the browser asks for no motion", async ({ page }) => {
    await page.goto("/")
    await expect(page.getByRole("button", { name: "Collapse the sidebar" })).toBeVisible()
    const running = async (): Promise<number> => await page.evaluate(() => {
        document.querySelector<HTMLElement>(".collapse-button")?.click()
        return new Promise<number>(resolve => {
            requestAnimationFrame(() => {
                resolve(document.querySelector(".layout")?.getAnimations().length ?? 0)
            })
        })
    })
    expect(await running()).toBe(1)
    await page.emulateMedia({ reducedMotion: "reduce" })
    expect(await running()).toBe(0)
})
