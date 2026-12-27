// Device types, owners and rooms, in a real browser.
import { expect, test } from "@playwright/test"
import { changesOf, opened, problems, pick, watchForProblems, type FoundDevice } from "./app"

watchForProblems()

test("device types, owners and rooms are added, renamed and deleted, also those from the settings", async ({ page }) => {
    await page.goto("/labels")
    const phone = page.getByRole("listitem").filter({ hasText: "Phone" })
    for (const colour of ["red", "sky"]) {
        await page.getByRole("button", { name: "Edit Phone" }).click()
        await page.getByRole("radio", { name: colour }).check()
        await page.getByRole("button", { name: "Save" }).click()
        await expect(phone.locator(".pill")).toHaveClass(`pill label colour-${colour}`)
    }
    await page.getByRole("button", { name: "Add" }).first().click()
    await page.getByLabel("Name", { exact: true }).fill("Phone")
    await page.getByRole("radio", { name: "camera" }).check()
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.getByRole("alert")).toHaveText("That name is already in use")
    problems.length = 0 // the browser itself reports the refusal
    await page.getByLabel("Name", { exact: true }).fill("Camera")
    await page.getByRole("button", { name: "Save" }).click()
    await page.getByRole("button", { name: "Edit Camera" }).click()
    await expect(page.getByRole("radio", { name: "camera" })).toBeChecked()
    await page.getByLabel("Find an icon").fill("fridge")
    await page.getByRole("radio", { name: "refrigerator", exact: true }).check()
    await page.getByLabel("Name", { exact: true }).fill("Webcam")
    await page.getByRole("button", { name: "Save" }).click()
    const drawing = page.getByRole("listitem").filter({ hasText: "Webcam" }).locator(".icon")
    await expect(drawing).toHaveCSS("mask-image", /\/icons\/refrigerator\.svg/)
    const [fridge, plain] = await Promise.all(["refrigerator", "nonsense"].map(async name => (await page.request.get(`/icons/${name}.svg`)).text()))
    expect(fridge).toContain("<path")
    expect(fridge).not.toBe(plain)
    // Asked in place, where a double click deletes nothing
    const remove = page.getByRole("button", { name: "Delete Webcam" })
    const cancel = page.getByRole("button", { name: "Cancel deleting Webcam" })
    const place = await remove.boundingBox()
    await remove.click()
    await expect(cancel).toBeFocused()
    expect(await cancel.boundingBox()).toEqual(place)
    await expect(page.getByRole("dialog")).toHaveCount(0)
    await expect(page.getByRole("button", { name: "Edit Webcam" })).toHaveCount(0)
    await cancel.click()
    await expect(remove).toBeFocused()
    await remove.dblclick()
    await expect(remove).toBeVisible()
    await remove.click()
    await page.getByRole("button", { name: "Confirm deleting Webcam" }).click()
    await expect(page.getByText("Webcam")).toHaveCount(0)

    for (const [index, name] of [[1, "Sam"], [2, "Attic"]] as const) { // an owner, then a room
        await page.getByRole("button", { name: "Add" }).nth(index).click()
        await page.getByLabel("Name", { exact: true }).fill(name)
        await page.keyboard.press("Enter")
        await expect(page.getByRole("button", { name: `Edit ${name}` })).toBeVisible()
        await page.getByRole("button", { name: `Delete ${name}` }).click()
        await page.getByRole("button", { name: `Confirm deleting ${name}` }).click()
        await expect(page.getByRole("button", { name: `Edit ${name}` })).toHaveCount(0)
    }
})

test("more labels than fit on a page have pages and a search", async ({ page, request }) => {
    const rooms = page.getByRole("region", { name: "Rooms" })
    const pager = page.getByRole("navigation", { name: "Pages of Rooms" })
    const search = page.getByLabel("Search Rooms")
    const added: number[] = []
    const add = async (count: number): Promise<void> => {
        for (let index = 0; index < count; index++) {
            const name = `Paged ${String(added.length + 1).padStart(2, "0")}`
            added.push((await (await request.post("/api/rooms", { data: { name } })).json() as { id: number }).id)
        }
    }
    try {
        await add(25 - (await (await request.get("/api/rooms")).json() as object[]).length)
        await page.goto("/labels")
        await expect(rooms.getByRole("listitem")).toHaveCount(25)
        await expect(pager).toHaveCount(0)
        await expect(search).toHaveCount(0)
        await add(1)
        await page.reload()
        await expect(rooms.getByRole("listitem")).toHaveCount(25)
        await expect(pager).toContainText("1–25 of 26")
        await pager.getByRole("button", { name: "Next page" }).click()
        await expect(rooms.getByRole("listitem")).toHaveCount(1)
        await expect(pager).toContainText("26–26 of 26")
        await search.fill("paged 02")
        await expect(rooms.getByRole("listitem")).toHaveText([/Paged 02/])
        await expect(pager).toHaveCount(0)
        await search.fill("nonsense")
        await expect(rooms.getByRole("listitem")).toHaveText(["No matches"])
        await expect(page.getByLabel("Search Owners")).toHaveCount(0)
    } finally {
        for (const id of added) {
            await request.delete(`/api/rooms/${String(id)}`)
        }
    }
})

test("an owner gets a custom colour, from the wheel or as numbers, that is readable in both themes", async ({ page, request }) => {
    const owner = await (await request.post("/api/owners", { data: { name: "Painter", colour: "sky" } })).json() as { id: number }
    const stored = async (): Promise<string | undefined> => (await (await request.get("/api/owners")).json() as Array<{ id: number, colour: string }>)
        .find(one => one.id === owner.id)?.colour
    await page.emulateMedia({ colorScheme: "dark" })
    await page.goto("/labels")
    const edit = page.getByRole("button", { name: "Edit Painter" })
    await edit.click()
    await page.getByRole("radio", { name: "Custom colour" }).check()
    await expect(page.getByLabel("Red", { exact: true })).toHaveValue("56") // starts at the sky it had
    await page.getByLabel("Brightness").fill("100")
    const wheel = await page.locator(".wheel").boundingBox()
    const middle = { x: (wheel?.x ?? 0) + 75, y: (wheel?.y ?? 0) + 75 }
    await page.mouse.move(middle.x, middle.y)
    await page.mouse.down()
    await page.mouse.move(middle.x, middle.y - 200, { steps: 3 }) // past the edge, where it is red
    await page.mouse.up()
    for (const [channel, value] of [["Red", "255"], ["Green", "0"], ["Blue", "0"]] as const) {
        await expect(page.getByLabel(channel, { exact: true })).toHaveValue(value)
    }
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.getByRole("dialog")).toHaveCount(0)
    expect(await stored()).toBe("#ff0000")

    // The worst for each theme
    for (const [scheme, rgb, hex] of [["dark", ["0", "0", "64"], "#000040"], ["light", ["255", "255", "0"], "#ffff00"]] as const) {
        await page.emulateMedia({ colorScheme: scheme })
        await edit.click()
        for (const [index, channel] of ["Red", "Green", "Blue"].entries()) {
            await page.getByLabel(channel, { exact: true }).fill(rgb[index] ?? "")
        }
        await page.getByRole("button", { name: "Save" }).click()
        await expect(page.getByRole("dialog")).toHaveCount(0)
        expect(await stored()).toBe(hex)
        const contrast = await page.getByRole("listitem").filter({ hasText: "Painter" }).locator(".pill").evaluate(pill => {
            const context = document.createElement("canvas").getContext("2d", { willReadFrequently: true })
            const luminance = (...layers: string[]): number => {
                for (const layer of layers) {
                    if (context) {
                        context.fillStyle = layer
                        context.fillRect(0, 0, 1, 1)
                    }
                }
                const [red = 0, green = 0, blue = 0] = [...context?.getImageData(0, 0, 1, 1).data ?? []]
                    .map(part => part / 255).map(part => part <= 0.04045 ? part / 12.92 : ((part + 0.055) / 1.055) ** 2.4)
                return 0.2126 * red + 0.7152 * green + 0.0722 * blue
            }
            const panel = getComputedStyle(pill.closest(".panel") ?? pill).backgroundColor
            const [low = 0, high = 0] = [luminance(getComputedStyle(pill).color), luminance(panel, getComputedStyle(pill).backgroundColor)].sort((a, b) => a - b)
            return (high + 0.05) / (low + 0.05)
        })
        expect(contrast, scheme).toBeGreaterThan(4.5)
    }
    await request.delete(`/api/owners/${String(owner.id)}`)
})

test("saving a label sends only what was changed, and nothing at all without a change", async ({ page, request }) => {
    const room = await (await request.post("/api/rooms", { data: { name: "Cellar", colour: "sky" } })).json() as { id: number }
    await page.goto("/labels")
    const sent = changesOf(page)
    const dialog = page.getByRole("dialog")
    await page.getByRole("button", { name: "Edit Cellar" }).click()
    await dialog.getByRole("button", { name: "Save" }).click()
    await expect(dialog).toHaveCount(0)
    expect(sent).toEqual([])
    await page.getByRole("button", { name: "Edit Cellar" }).click()
    await dialog.getByRole("radio", { name: "red" }).check()
    await dialog.getByRole("button", { name: "Save" }).click()
    await expect(dialog).toHaveCount(0)
    expect(sent).toEqual([["PATCH", { colour: "red" }]])
    await request.delete(`/api/rooms/${String(room.id)}`)
})

test("a device is put in a room, and found by it", async ({ page, request }) => {
    const added = await (await request.post("/api/devices", { data: { mac: "00:11:22:00:00:07", name: "Kettle" } })).json() as FoundDevice
    const room = await (await request.post("/api/rooms", { data: { name: "Kitchen" } })).json() as { id: number }
    await page.goto(`/devices/${String(added.id)}`)
    await page.getByRole("button", { name: "Edit", exact: true }).click()
    await pick(page, "Room", "Kitchen")
    await page.getByRole("button", { name: "Save" }).click()
    await expect(page.locator(".device-header")).toContainText("Kitchen")
    await page.getByRole("link", { name: "Devices", exact: true }).click()
    await pick(page, "Room", "Kitchen")
    await expect(page.locator("tbody tr:visible")).toHaveCount(1)
    await expect(page.locator("tbody tr:visible")).toContainText("Kettle")

    // Its name stays on one line, however long
    const height = async (): Promise<number | undefined> => (await page.locator("td.room .pill:visible").boundingBox())?.height
    await opened(page)
    const oneLine = await height()
    await request.patch(`/api/rooms/${String(room.id)}`, { data: { name: "The living room at the back of the house, by the garden" } })
    await page.reload()
    await expect(page.locator("td.room .pill:visible")).toContainText("by the garden")
    expect(await height()).toBe(oneLine)

    // Without its room it is still there, and the filter for the room lets go
    await request.delete(`/api/rooms/${String(room.id)}`)
    await page.reload()
    await expect(page.getByLabel("Select Kettle")).toBeVisible()
    await request.delete(`/api/devices/${String(added.id)}`)
})
