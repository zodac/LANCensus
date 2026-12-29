// How wide a text is, without drawing it on the page.

const pen = document.createElement("canvas").getContext("2d")

// font: as in the style sheet, such as "600 14px Chivo"
export function textWidth(text: string, font: string): number {
    if (!pen) {
        return text.length
    }
    pen.font = font
    return pen.measureText(text).width
}

const widths = new Map<string, number>()

// For the many texts of a table, which are the same each time that it opens. Not for what somebody types, as they are all kept.
export function rememberedWidth(text: string, font: string): number {
    const key = `${font} ${text}`
    const width = widths.get(key) ?? textWidth(text, font)
    widths.set(key, width)
    return width
}

// Once a font has loaded, as they are of the one that stood in for it.
export function forgetWidths(): void {
    widths.clear()
}
