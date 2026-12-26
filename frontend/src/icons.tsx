// Lucide's icons (https://lucide.dev/icons). The server has them all, and the browser fetches those that it draws.
import type { JSX } from "solid-js"

// What the device type form offers before a search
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

// DEVICE_TYPES can name any icon: the server draws a plain device for one that doesn't exist.
export function Icon(props: { name: string }): JSX.Element {
    return <span class="icon" aria-hidden="true" style={{ "mask-image": `url("/icons/${props.name}.svg")` }} />
}

// Lucide has no logos of companies. This one is from Simple Icons (https://simpleicons.org), which is in the public domain (CC0).
export function GitHubLogo(): JSX.Element {
    return (
        <svg class="logo" viewBox="0 0 24 24" aria-hidden="true">
            <path d="M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12" />
        </svg>
    )
}
