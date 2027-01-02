// How wide the open sidebar must be for its longest row, which can be the owner's title. The browser remembers it, so that a reload moves nothing.
import { createEffect, createSignal, onCleanup } from "solid-js"
import { remember, remembered } from "./storage"

const KEY = "lancensus.sidebar"
const desktop = matchMedia("(width > 800px)") // a phone's menu has a width of its own (narrow.css)

// Undefined before the first visit's first measurement
export const [sidebarWidth, setSidebarWidth] = createSignal(Number(remembered(KEY)) || undefined)

// On a copy, as the sidebar itself can be collapsed, or changing its width
function measure(sidebar: HTMLElement): void {
    if (!desktop.matches) {
        return
    }
    const copy = sidebar.cloneNode(true) as HTMLElement
    copy.removeAttribute("id")
    Object.assign(copy.style, { position: "fixed", width: "max-content", height: "auto", visibility: "hidden" })
    document.body.append(copy)
    const width = Math.ceil(copy.getBoundingClientRect().width)
    copy.remove()
    setSidebarWidth(width)
    remember(KEY, String(width))
}

// Measures again whenever what "shown" reads changes, once it is true.
export function fitSidebar(sidebar: () => HTMLElement | undefined, shown: () => boolean): void {
    const fit = (): void => {
        // The app's own font has another width than the one before it
        void document.fonts.ready.then(() => {
            const found = sidebar()
            if (found?.isConnected === true && shown()) {
                measure(found)
            }
        })
    }
    createEffect(() => {
        if (shown()) {
            fit()
        }
    })
    desktop.addEventListener("change", fit)
    onCleanup(() => {
        desktop.removeEventListener("change", fit)
    })
}
