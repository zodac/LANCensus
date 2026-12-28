// The dark or light theme. It is the browser's, until the button in the top bar chooses the other one.
import { createSignal } from "solid-js"
import { remember, remembered } from "./storage"

type Theme = "dark" | "light"

const KEY = "lancensus.theme"

const light = matchMedia("(prefers-color-scheme: light)")
const themeOf = (query: { matches: boolean }): Theme => query.matches ? "light" : "dark"

function rememberedTheme(): Theme | undefined {
    const saved = remembered(KEY)
    return saved === "dark" || saved === "light" ? saved : undefined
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
export const lessMotion = matchMedia("(prefers-reduced-motion: reduce)")

// How a page opens. A device's page has a longer animation of its own (styles/device-page.css)
export function animateOpening(element: HTMLElement | undefined): void {
    if (!lessMotion.matches) {
        element?.animate([{ opacity: 0, transform: "scale(0.98)" }, {}], { duration: 120, easing: "ease-out" })
    }
}

// Fades from the page as it was to how a change makes it, also what is in a frame. At once in a browser that can't, or was asked not to.
function fade(change: () => void): void {
    if (lessMotion.matches || !("startViewTransition" in document)) {
        change()
        return
    }
    // It is rejected if there is no fade, such as in a hidden window. The change is made anyway
    document.startViewTransition(change).ready.catch(() => undefined)
}

light.addEventListener("change", event => setBrowsers(themeOf(event)))

export function isDark(): boolean {
    return (chosen() ?? browsers()) === "dark"
}

// Back at the browser's own theme there is no choice to remember, and it is followed again.
export function switchTheme(): void {
    fade(chooseOther)
}

function chooseOther(): void {
    const other = isDark() ? "light" : "dark"
    const choice = other === browsers() ? undefined : other
    setChosen(choice)
    apply(choice)
    remember(KEY, choice)
}
