// Lucide's icons (https://lucide.dev/icons). The server has them all, and the browser fetches those that it draws.
import type { JSX } from "solid-js"

// What the category form offers before a search
export const suggestedIcons = [
    "cpu", "smartphone", "tablet", "laptop", "monitor", "server", "hard-drive", "network", "router", "wifi", "tv", "printer", "house", "cctv", "camera",
    "speaker", "headphones", "gamepad-2", "watch", "lightbulb", "plug", "thermometer", "bell", "refrigerator", "washing-machine", "projector", "car",
]

const mostFound = 60

export type IconTags = Record<string, string[]>

// Every word must be in the icon's name or start one of its tags. Matches by name come first.
export function findIcons(tags: IconTags, search: string): string[] {
    const words = search.toLowerCase().split(/[\s-]+/).filter(word => word !== "")
    if (words.length === 0) {
        return suggestedIcons
    }
    const byName: string[] = []
    const byTag: string[] = []
    for (const [name, its] of Object.entries(tags)) {
        if (words.every(word => name.includes(word))) {
            byName.push(name)
        } else if (words.every(word => name.includes(word) || its.some(tag => tag.toLowerCase().startsWith(word)))) {
            byTag.push(name)
        }
    }
    byName.sort((a, b) => a.length - b.length)
    return [...byName, ...byTag].slice(0, mostFound)
}

// CATEGORIES can name any icon: the server draws a plain device for one that doesn't exist.
export function Icon(props: { name: string }): JSX.Element {
    return <span class="icon" aria-hidden="true" style={{ "mask-image": `url("/icons/${props.name}.svg")` }} />
}
