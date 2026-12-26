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
