import tags from "lucide-static/tags.json"
import { expect, test } from "vitest"
import { findIcons, suggestedIcons } from "./icons"

test("every suggested icon exists", () => {
    expect(suggestedIcons.filter(name => !(name in tags))).toEqual([])
})

test("icons are found by name first, and then by what they are for", () => {
    expect(findIcons(tags, " ")).toBe(suggestedIcons)
    expect(findIcons(tags, "Router")[0]).toBe("router")
    expect(findIcons(tags, "washing machine")).toContain("washing-machine")
    expect(findIcons(tags, "fridge")).toContain("refrigerator")
    expect(findIcons(tags, "doorbell")).not.toEqual([]) // the form's example
    expect(findIcons(tags, "zzzz")).toEqual([])
    expect(findIcons(tags, "a").length).toBe(60)
})
