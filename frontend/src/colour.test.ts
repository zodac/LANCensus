import { expect, test } from "vitest"
import { parseHex, toHex, toHsv, toRgb, type Rgb } from "./colour"

test("colours survive the way to the wheel and back", () => {
    for (let red = 0; red < 256; red += 15) {
        for (let green = 0; green < 256; green += 15) {
            for (let blue = 0; blue < 256; blue += 15) {
                const rgb: Rgb = [red, green, blue]
                expect(toRgb(toHsv(rgb))).toEqual(rgb)
                expect(parseHex(toHex(rgb))).toEqual(rgb)
            }
        }
    }
})

test("the wheel has the usual colours in the usual places", () => {
    expect(toHsv([255, 0, 0])).toEqual({ hue: 0, saturation: 1, value: 1 })
    expect(toHsv([0, 255, 0])).toEqual({ hue: 120, saturation: 1, value: 1 })
    expect(toHsv([0, 0, 255])).toEqual({ hue: 240, saturation: 1, value: 1 })
    expect(toHsv([255, 255, 255])).toEqual({ hue: 0, saturation: 0, value: 1 })
})

test("only six digits are a colour", () => {
    expect(parseHex("#1E90ff")).toEqual([30, 144, 255])
    for (const text of ["", "sky", "#fff", "#12345g", "1e90ff"]) {
        expect(parseHex(text)).toBeUndefined()
    }
})
