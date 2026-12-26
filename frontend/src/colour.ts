// The colours of device types, owners and rooms: a preset by its name, or any other as #rrggbb.

// The presets the server knows, in its order (backend/internal/store/store.go)
export const presets = ["sky", "violet", "amber", "green", "pink", "teal", "orange", "indigo", "lime", "red"]

export type Rgb = [red: number, green: number, blue: number] // 0 to 255

export interface Hsv {
    hue: number // degrees
    saturation: number // 0 to 1
    value: number // 0 to 1: the brightness
}

export function isCustom(colour: string): boolean {
    return colour.startsWith("#")
}

export function parseHex(text: string): Rgb | undefined {
    const digits = /^#([0-9a-f]{6})$/i.exec(text.trim())?.[1]
    if (digits === undefined) {
        return undefined
    }
    const part = (at: number): number => parseInt(digits.slice(at, at + 2), 16)
    return [part(0), part(2), part(4)]
}

export function toHex(rgb: Rgb): string {
    return `#${rgb.map(part => part.toString(16).padStart(2, "0")).join("")}`
}

export function toHsv([red, green, blue]: Rgb): Hsv {
    const most = Math.max(red, green, blue)
    const range = most - Math.min(red, green, blue)
    let sixths = 0
    if (range > 0) {
        if (most === red) {
            sixths = (green - blue) / range
        } else if (most === green) {
            sixths = 2 + (blue - red) / range
        } else {
            sixths = 4 + (red - green) / range
        }
    }
    return { hue: (sixths * 60 + 360) % 360, saturation: most === 0 ? 0 : range / most, value: most / 255 }
}

export function toRgb({ hue, saturation, value }: Hsv): Rgb {
    const part = (offset: number): number => {
        const at = (offset + hue / 60) % 6
        return Math.round(255 * value * (1 - saturation * Math.max(0, Math.min(at, 4 - at, 1))))
    }
    return [part(5), part(3), part(1)]
}
