// The dark or light theme. It is the browser's, until the button in the top bar chooses the other one.
import { createSignal } from "solid-js"

type Theme = "dark" | "light"

const KEY = "lancensus.theme"

const light = matchMedia("(prefers-color-scheme: light)")
const themeOf = (query: { matches: boolean }): Theme => query.matches ? "light" : "dark"

function rememberedTheme(): Theme | undefined {
    try {
        const saved = localStorage.getItem(KEY)
        return saved === "dark" || saved === "light" ? saved : undefined
    } catch {
        return undefined // storage can be blocked
    }
}

const [browsers, setBrowsers] = createSignal(themeOf(light))
const [chosen, setChosen] = createSignal(rememberedTheme())

// For the style sheet
function apply(theme: Theme | undefined): void {
    if (theme) {
        document.documentElement.dataset["theme"] = theme
    } else {
        delete document.documentElement.dataset["theme"]
    }
}

apply(chosen())
light.addEventListener("change", event => setBrowsers(themeOf(event)))

export function isDark(): boolean {
    return (chosen() ?? browsers()) === "dark"
}

// Back at the browser's own theme there is no choice to remember, and it is followed again.
export function switchTheme(): void {
    const other = isDark() ? "light" : "dark"
    const choice = other === browsers() ? undefined : other
    setChosen(choice)
    apply(choice)
    try {
        if (choice) {
            localStorage.setItem(KEY, choice)
        } else {
            localStorage.removeItem(KEY)
        }
    } catch {
        // Then it is only remembered until the page closes
    }
}
