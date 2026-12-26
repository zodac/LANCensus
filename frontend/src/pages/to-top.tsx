// A button that scrolls a long page back to its top.
import { createSignal, onCleanup, Show, type JSX } from "solid-js"
import { Icon } from "../icons"
import { lessMotion } from "../theme"

const SHOWN_FROM = 200 // pixels
const DURATION = 250 // milliseconds. The browser's own smooth scrolling takes longer the further it goes

// Quick at first and gentle at the end. Whoever scrolls meanwhile stops it.
function scrollToTop(): void {
    if (lessMotion.matches) {
        scrollTo(0, 0)
        return
    }
    const from = scrollY
    const start = performance.now()
    const stopped = new AbortController()
    for (const event of ["wheel", "touchstart", "keydown"]) {
        window.addEventListener(event, () => { stopped.abort() }, { signal: stopped.signal, passive: true })
    }
    const step = (now: number): void => {
        if (stopped.signal.aborted) {
            return
        }
        const left = 1 - Math.min(Math.max(now - start, 0) / DURATION, 1)
        scrollTo(scrollX, from * left ** 3)
        if (left > 0) {
            requestAnimationFrame(step)
        } else {
            stopped.abort()
        }
    }
    requestAnimationFrame(step)
}

// onUse: moves the focus, as the button goes away.
export function ToTop(props: { onUse(): void }): JSX.Element {
    const [shown, setShown] = createSignal(false)
    const look = (): void => { setShown(scrollY > SHOWN_FROM) }
    window.addEventListener("scroll", look, { passive: true })
    onCleanup(() => { window.removeEventListener("scroll", look) })
    return (
        <Show when={shown()}>
            <button
                type="button" class="to-top" aria-label="Back to top" data-tip="Back to top"
                onClick={() => {
                    props.onUse()
                    scrollToTop()
                }}
            >
                <Icon name="arrow-up" />
            </button>
        </Show>
    )
}
