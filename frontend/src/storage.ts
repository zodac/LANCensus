// What the browser remembers between visits. Storage can be blocked: then nothing is found, and a choice only lasts until the page closes.

export function remembered(key: string): string | undefined {
    try {
        return localStorage.getItem(key) ?? undefined
    } catch {
        return undefined
    }
}

// Undefined forgets it.
export function remember(key: string, value: string | undefined): void {
    try {
        if (value === undefined) {
            localStorage.removeItem(key)
        } else {
            localStorage.setItem(key, value)
        }
    } catch {
        // Blocked, or full
    }
}
