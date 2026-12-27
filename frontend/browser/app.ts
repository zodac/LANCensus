// What the browser tests share.
import { expect, test, type APIRequestContext, type Page } from "@playwright/test"

export interface FoundDevice {
    id: number
    name: string
    ip: string
    macs: Array<{ mac: string }>
}

// What went wrong in the page during a test. Empty it after something that should go wrong.
export const problems: string[] = []

export async function devices(request: APIRequestContext): Promise<FoundDevice[]> {
    return await (await request.get("/api/devices")).json() as FoundDevice[]
}

// The requests of the page, from now on, that ask the server to change something, with what they send.
export function changesOf(page: Page): Array<[string, unknown]> {
    const sent: Array<[string, unknown]> = []
    page.on("request", request => {
        if (request.method() !== "GET") {
            sent.push([request.method(), request.postDataJSON()])
        }
    })
    return sent
}

// How far the page itself scrolls sideways.
export async function sidewaysScroll(page: Page): Promise<number> {
    return await page.evaluate(() => {
        const before = scrollX
        scrollTo({ left: 10_000, behavior: "instant" })
        const furthest = scrollX
        scrollTo({ left: before, behavior: "instant" })
        return furthest
    })
}

// Answers as if other devices than the laptop's Wi-Fi had a device type, owner and room, as their columns are hidden otherwise.
export async function fillLabels(page: Page): Promise<void> {
    await page.route("**/api/devices", async route => {
        const response = await route.fetch()
        const found = await response.json() as Array<{ ip: string }>
        const labels = { deviceTypeId: 1, ownerId: 1, roomId: 1 }
        await route.fulfill({ response, json: found.map(device => device.ip === process.env["WIFI_IP"] ? device : { ...device, ...labels }) })
    })
}

// Chooses from one of the app's own lists. The filters' stay open for another choice.
export async function pick(page: Page, menu: string, ...options: string[]): Promise<void> {
    await page.getByRole("button", { name: `${menu}: ` }).click()
    const list = page.getByRole("listbox", { name: menu })
    for (const name of options) {
        await list.getByRole("option", { name, exact: true }).click()
    }
    if (await list.isVisible()) {
        await page.keyboard.press("Escape")
    }
    await expect(list).toBeHidden()
}

// Types a text of a device in its page, and saves it.
export async function retype(page: Page, what: "name" | "DNS name" | "vendor", text: string): Promise<void> {
    await page.getByRole("button", { name: `Edit ${what}`, exact: true }).click()
    await page.locator(".in-place input").fill(text)
    await page.keyboard.press("Enter")
}

// Waits until the page has opened, as it moves until then.
export async function opened(page: Page): Promise<void> {
    await page.locator("main").evaluate(async main => { await Promise.all(main.getAnimations({ subtree: true }).map(one => one.finished)) })
}

// Answers as if this user were signed in, or nobody.
export async function pretendToBe(page: Page, user: object | null, ways: object = {}): Promise<void> {
    await page.route("**/api/me", route => route.fulfill({ json: { signIn: true, oidc: true, provider: "Authelia", password: true, ...ways, user } }))
}

// Fails a test whose page reports an error, or asks for something outside the app.
export function watchForProblems(): void {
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
}
