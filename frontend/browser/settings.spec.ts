// The Settings page, in a real browser.
import { expect, test, type Locator } from "@playwright/test"
import { pretendToBe, problems, watchForProblems } from "./app"

watchForProblems()

test("the Apprise address is saved where it is typed, and allows the other settings", async ({ page }) => {
    await page.goto("/")
    await page.getByRole("link", { name: "Settings" }).click()
    await expect(page.locator("h1")).toHaveText("Settings")
    const panel = page.locator(".panel", { hasText: "Apprise address" })
    const saved = panel.getByText("Saved", { exact: true })
    const pencil = (of: string): Locator => panel.getByRole("button", { name: `Edit ${of}` })
    const field = (of: string): Locator => panel.getByRole("textbox", { name: of })
    const deleted = page.getByLabel("A device is deleted")
    const moved = page.getByLabel("has a new IP address")
    const events = page.locator("summary", { hasText: "Events" })
    await expect(events).toHaveText("Events5 of 6")
    await expect(deleted).toBeHidden()
    await events.click()
    await expect(deleted).toBeVisible()
    await expect(deleted).toBeChecked()
    await expect(moved).not.toBeChecked()
    await expect(page.getByRole("button", { name: "Send a test" })).toHaveCount(0)
    await expect(panel.getByRole("button", { name: "Save" })).toHaveCount(0)

    // Without an address there is nothing to choose
    const pencils = [pencil("Hours offline"), pencil("Apprise tag")]
    await expect(deleted).toBeDisabled()
    await expect(moved).toBeDisabled()
    for (const one of pencils) {
        await expect(one).toHaveCount(0)
    }
    await panel.getByText("24", { exact: true }).click() // nor does the text open
    await expect(field("Hours offline")).toHaveCount(0)
    await expect(panel.getByText("Add an address")).toBeVisible()
    await pencil("Apprise address").click()
    await expect(field("Apprise address")).toBeFocused()
    await expect(field("Apprise address")).toHaveAttribute("placeholder", "https://apprise.example.com:8000/notify/key")

    // What is wrong stays, to be corrected
    await field("Apprise address").fill("apprise:8000")
    await page.locator("h1").click()
    await expect(page.getByRole("alert")).toHaveText("The address must look like https://apprise.example.com:8000/notify/key")
    expect(problems.splice(0)).toHaveLength(1) // the browser logs the refused request
    await expect(field("Apprise address")).toHaveValue("apprise:8000")
    await field("Apprise address").fill("http://127.0.0.1:1/notify/secret")
    await field("Apprise address").press("Enter")
    await expect(saved).toBeVisible()
    await expect(page.getByRole("alert")).toHaveCount(0)
    await expect(pencil("Apprise address")).toBeFocused()
    for (const option of [deleted, moved, ...pencils]) {
        await expect(option).toBeEnabled()
    }

})

test("the other notification settings are saved where they are typed, and tested", async ({ page, request }) => {
    await request.patch("/api/notifications", { data: { url: "http://127.0.0.1:1/notify/secret" } })
    const tested: unknown[] = []
    await page.route("**/api/notifications/test", async route => {
        tested.push(route.request().postDataJSON())
        await route.fulfill({ status: 204 })
    })
    await page.goto("/settings")
    const panel = page.locator(".panel", { hasText: "Apprise address" })
    const pencil = (of: string): Locator => panel.getByRole("button", { name: `Edit ${of}` })
    const field = (of: string): Locator => panel.getByRole("textbox", { name: of })
    const deleted = page.getByLabel("A device is deleted")
    const moved = page.getByLabel("has a new IP address")
    const events = page.locator("summary", { hasText: "Events" })
    await events.click()
    await deleted.uncheck()
    await moved.check()
    await pencil("Hours offline").click()
    await field("Hours offline").fill("two")
    await field("Hours offline").press("Enter")
    await expect(page.getByRole("alert")).toHaveText("The hours must be a whole number from 1 to 8760")
    expect(problems.splice(0)).toHaveLength(1)
    await field("Hours offline").fill("48")
    await pencil("Apprise tag").click() // which leaves the other
    await expect(panel.getByText("48", { exact: true })).toBeVisible()
    await field("Apprise tag").fill("network")
    await page.getByRole("button", { name: "Send a test" }).click() // leaves the field, and tests what is in it
    await expect(page.getByText("Notification successfully sent")).toHaveClass("text-online")
    await expect(panel.getByText("network", { exact: true })).toBeVisible()
    expect(tested).toEqual([{ tag: "network", url: "http://127.0.0.1:1/notify/secret" }])

    await page.reload()
    await events.click()
    await expect(moved).toBeChecked()
    await expect(deleted).not.toBeChecked()
    for (const text of ["48", "network", "http://127.0.0.1:1/notify/secret"]) {
        await expect(panel.getByText(text, { exact: true })).toBeVisible()
    }
    await panel.getByText("http://127.0.0.1:1/notify/secret").click() // the text is as good as its pencil
    await field("Apprise address").fill("")
    await field("Apprise address").press("Enter")
    await expect(panel.getByText("Saved", { exact: true })).toBeVisible()
    await expect(page.getByRole("button", { name: "Send a test" })).toHaveCount(0)
    await expect(deleted).toBeDisabled()
})

test("a setting is only sent if it differs, and Escape leaves it as it was", async ({ page, request }) => {
    await request.patch("/api/notifications", { data: { url: "http://127.0.0.1:1/notify/secret", tag: "network" } })
    const sent: unknown[] = []
    page.on("request", one => {
        if (one.method() === "PATCH") {
            sent.push(one.postDataJSON())
        }
    })
    await page.goto("/settings")
    const field = page.getByRole("textbox", { name: "Apprise tag" })
    const edit = page.getByRole("button", { name: "Edit Apprise tag" })
    await edit.click()
    await field.press("Enter")
    await expect(field).toHaveCount(0)
    await edit.click()
    await field.fill("other")
    await field.press("Escape")
    await expect(page.getByText("network", { exact: true })).toBeVisible()
    await edit.click()
    await field.fill("home")
    await page.getByRole("button", { name: "Save Apprise tag" }).click()
    await expect(page.getByText("home", { exact: true })).toBeVisible()
    expect(sent).toEqual([{ tag: "home" }])
    await request.patch("/api/notifications", { data: { url: "", tag: "" } })
})

test("events that are chosen quickly are saved in order, and undone if that fails", async ({ page }) => {
    const initial = { url: "http://127.0.0.1:1/notify/secret", tag: "", offlineHours: 24, events: ["new"] }
    const sent: unknown[] = []
    let refuse = false
    await page.route("**/api/notifications", async route => {
        if (route.request().method() !== "PATCH") {
            await route.fulfill({ json: initial })
            return
        }
        const body = route.request().postDataJSON() as object
        sent.push(body)
        await new Promise(resolve => { setTimeout(resolve, sent.length === 1 ? 300 : 0) }) // the first one is the slowest
        await route.fulfill(refuse ? { status: 500, json: { error: "it failed" } } : { json: { ...initial, ...body } })
    })
    await page.goto("/settings")
    await page.locator("summary", { hasText: "Events" }).click()
    await page.getByLabel("A device is deleted").check()
    await page.getByLabel("has a new IP address").check()
    await expect.poll(() => sent).toEqual([{ events: ["new", "deleted"] }, { events: ["new", "deleted", "ip-changed"] }])
    await expect(page.getByText("Saved", { exact: true })).toBeVisible()
    refuse = true
    await page.getByLabel("A new device is found").click()
    await expect(page.getByRole("alert")).toBeVisible()
    await expect(page.getByLabel("A new device is found")).toBeChecked()
    await expect(page.getByLabel("A device is deleted")).toBeChecked()
    expect(problems.splice(0)).toHaveLength(1)
})

test("the scan interval can be changed, also to a cron schedule", async ({ page, request }) => {
    const panel = page.locator(".panel", { hasText: "Last scan" })
    const saved = panel.getByText("Saved", { exact: true })
    const edit = panel.getByRole("button", { name: "Edit scan interval" })
    const interval = panel.getByLabel("Scan interval", { exact: true })
    const unit = panel.getByLabel("Unit")
    const sent: unknown[] = []
    page.on("request", one => {
        if (one.method() === "PATCH") {
            sent.push(one.postDataJSON())
        }
    })
    await page.clock.install()
    await page.goto("/settings")
    await expect(panel.getByText("5 seconds")).toBeVisible()
    const height = async (): Promise<number | undefined> => (await panel.boundingBox())?.height
    const before = await height()
    await edit.click()
    await expect(interval).toBeFocused()
    await expect(interval).toHaveValue("5")
    await expect(unit).toHaveValue("s")
    expect(await height()).toBe(before)
    await unit.selectOption("cron schedule")
    await interval.fill("sometimes")
    await interval.press("Enter")
    await expect(page.getByRole("alert")).toContainText("The scan interval must be a time from 1s to 24h")
    expect(problems.splice(0)).toHaveLength(1) // the browser logs the refused request
    await interval.fill("*/20 * * * *")
    await interval.press("Enter")
    await expect(saved).toBeVisible()
    await page.reload()
    await expect(panel.getByText("*/20 * * * *")).toBeVisible()
    sent.length = 0

    // Only once both are left
    await edit.click()
    await unit.selectOption("minutes")
    await interval.fill("7")
    await unit.focus()
    await expect(unit).toBeFocused()
    expect(sent).toEqual([])
    await page.locator("h1").click()
    await expect(saved).toBeVisible()
    await expect(panel.getByText("7 minutes")).toBeVisible()
    expect(sent).toEqual([{ interval: "7m" }])
    await page.clock.runFor(11_000)
    await expect(saved).toHaveCount(0)

    await edit.click()
    await interval.fill("8")
    await interval.press("Escape")
    await expect(panel.getByText("7 minutes")).toBeVisible()
    await edit.click()
    await unit.selectOption("seconds")
    await interval.fill("120")
    await panel.getByRole("button", { name: "Save scan interval" }).click()
    await expect(panel.getByText("2 minutes")).toBeVisible()
    await request.patch("/api/scanning", { data: { interval: "5s" } }) // as the other tests expect
})

test("without a sign-in there are no API keys", async ({ page }) => {
    await page.goto("/settings")
    await expect(page.getByRole("heading", { name: "Backup" })).toBeVisible()
    await expect(page.getByRole("heading", { name: "API Keys" })).toHaveCount(0)
})

// The app of these tests has no sign-in, and so no keys: the answers are invented.
test("each API key says what it can do", async ({ page }) => {
    await pretendToBe(page, { name: "Zoë", role: "admin" })
    await page.route("**/api/api-keys", async route => { await route.fulfill({ json: { readOnly: "", readWrite: "" } }) })
    await page.goto("/settings")
    await expect(page.getByRole("group", { name: "Viewer" })).toHaveAccessibleDescription(/^Can read device info/)
    await expect(page.getByRole("group", { name: "Administrator" })).toHaveAccessibleDescription(/^Can do anything/)
})

test("an API key is masked, and can be shown, copied, regenerated and deleted", async ({ page }) => {
    const keys = ["FIRSTKEYFIRSTKEYFIRSTKEY22", "SECONDKEYSECONDKEYSECOND33"]
    const asked: string[] = []
    let made = 0
    await page.clock.install()
    await pretendToBe(page, { name: "Zoë", role: "admin" })
    await page.route("**/api/api-keys", async route => { await route.fulfill({ json: { readOnly: "", readWrite: "OTHERKEYOTHERKEYOTHERKEY44" } }) })
    await page.route("**/api/api-keys/*", async route => {
        asked.push(`${route.request().method()} ${new URL(route.request().url()).pathname}`)
        if (route.request().method() === "DELETE") {
            await route.fulfill({ status: 204 })
            return
        }
        made++
        await route.fulfill({ json: { key: keys[made - 1] ?? "" } })
    })
    await page.goto("/settings")
    const panel = page.getByRole("group", { name: "Viewer" })
    const other = page.getByRole("group", { name: "Administrator" }).getByLabel("Administrator key", { exact: true })
    const field = panel.getByLabel("Viewer key", { exact: true })
    await expect(page.getByRole("heading", { name: "API Keys" })).toBeVisible()
    await expect(other).toHaveValue("•".repeat(26))
    const outcome = panel.locator(".tool > [role=status]")
    const copied = async (): Promise<string> => {
        await panel.getByRole("button", { name: "Copy" }).click()
        await expect(panel.getByText("Copied")).toHaveCount(1)
        await page.getByRole("button", { name: "Edit Apprise address" }).click()
        const address = page.getByRole("textbox", { name: "Apprise address" })
        await address.press("Control+v")
        const pasted = await address.inputValue()
        await address.press("Escape")
        return pasted
    }
    await expect(field).toHaveCount(0)
    await panel.getByRole("button", { name: "Generate" }).click()
    await expect(outcome).toHaveText("Viewer key generated")
    await expect(field).toHaveValue("•".repeat(26))
    await expect(field).toHaveAttribute("readonly")
    expect(await copied()).toBe(keys[0])
    await page.clock.runFor(11_000)
    await expect(outcome).toHaveText("")
    const width = async (name: string): Promise<number | undefined> => (await panel.getByRole("button", { name, exact: true }).boundingBox())?.width
    const before = await width("Show")
    await panel.getByRole("button", { name: "Show" }).click()
    await expect(field).toHaveValue(keys[0] ?? "")
    expect(await width("Hide")).toBe(before)
    await panel.getByRole("button", { name: "Hide" }).click()
    await expect(field).toHaveValue("•".repeat(26))

    const regenerate = panel.getByRole("button", { name: "Regenerate" })
    const remove = panel.getByRole("button", { name: "Delete" })
    const confirm = panel.getByRole("button", { name: "Confirm" })
    await regenerate.click()
    await confirm.click()
    await expect(outcome).toHaveText("Viewer key regenerated")
    await expect(regenerate).toBeFocused()
    expect(made).toBe(2)
    expect(await copied()).toBe(keys[1])

    await remove.click()
    await confirm.click()
    await expect(outcome).toHaveText("Viewer key deleted")
    await expect(field).toHaveCount(0)
    await expect(panel.getByRole("button", { name: "Generate" })).toBeVisible()
    await expect(other).toHaveValue("•".repeat(26))
    expect(asked).toEqual(["POST /api/api-keys/read-only", "POST /api/api-keys/read-only", "DELETE /api/api-keys/read-only"])
})

test("regenerating or deleting an API key asks where its buttons are", async ({ page }) => {
    const asked: string[] = []
    let refuse = true
    await pretendToBe(page, { name: "Zoë", role: "admin" })
    await page.route("**/api/api-keys", async route => { await route.fulfill({ json: { readOnly: "FIRSTKEYFIRSTKEYFIRSTKEY22", readWrite: "" } }) })
    await page.route("**/api/api-keys/*", async route => {
        asked.push(route.request().method())
        await route.fulfill(refuse ? { status: 500, json: { error: "it failed" } } : { status: 204 })
    })
    await page.goto("/settings")
    const panel = page.getByRole("group", { name: "Viewer" })
    const regenerate = panel.getByRole("button", { name: "Regenerate" })
    const remove = panel.getByRole("button", { name: "Delete" })
    const confirm = panel.getByRole("button", { name: "Confirm" })
    const cancel = panel.getByRole("button", { name: "Cancel" })
    await expect(regenerate).toBeVisible()
    const size = async (): Promise<unknown> => [(await panel.boundingBox())?.height, (await panel.locator(".key-field").boundingBox())?.width]
    const before = await size()
    await regenerate.click()
    await expect(panel).toHaveAccessibleDescription(/^Regenerate this key\?/)
    await expect(cancel).toBeFocused()
    expect(await size()).toEqual(before)
    await cancel.click()
    await expect(regenerate).toBeFocused()
    await expect(panel).toHaveAccessibleDescription(/^Can read device info/)

    // A double click confirms nothing
    await regenerate.dblclick()
    await expect(confirm).toBeVisible()
    await cancel.click()
    await remove.dblclick()
    await expect(panel).toHaveAccessibleDescription(/^Delete this key\?/)
    await cancel.dblclick() // nor does it ask again
    await expect(remove).toBeFocused()
    expect(asked).toEqual([])

    // It goes on asking if that fails
    await remove.click()
    await confirm.click()
    await expect(panel.getByRole("alert")).toBeVisible()
    expect(problems.splice(0)).toHaveLength(1)
    await expect(cancel).toBeFocused()
    refuse = false
    await confirm.click()
    await expect(panel.getByRole("button", { name: "Generate" })).toBeFocused()
    expect(asked).toEqual(["DELETE", "DELETE"])
})
