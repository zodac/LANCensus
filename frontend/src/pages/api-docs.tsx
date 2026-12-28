// Describes the API, and tries it out, with Swagger UI in a frame (swagger-ui.ts).
import { createEffect, createSignal, onCleanup, type JSX } from "solid-js"
import { animateOpening, isDark } from "../theme"

// The requests, or why there are none
const DRAWN = ".opblock, .errors-wrapper, .loading-container .title"

export function ApiDocs(): JSX.Element {
    let frame: HTMLIFrameElement | undefined
    const [loaded, setLoaded] = createSignal(false)
    const [drawn, setDrawn] = createSignal(false)
    const showOnceDrawn = (): void => {
        if (!drawn() && frame?.contentDocument?.querySelector(DRAWN)) {
            watcher.disconnect()
            setDrawn(true)
            animateOpening(frame)
        }
    }
    const watcher = new MutationObserver(showOnceDrawn)
    onCleanup(() => watcher.disconnect())
    const watch = (): void => {
        setLoaded(true)
        if (frame?.contentDocument) {
            watcher.observe(frame.contentDocument, { childList: true, subtree: true })
        }
        showOnceDrawn()
    }
    createEffect(() => {
        if (loaded()) {
            frame?.contentDocument?.documentElement.classList.toggle("dark-mode", isDark())
        }
    })
    return (
        <>
            <h1>API</h1>
            {/* Hidden until it has the theme and the requests, as it would first be white, and then empty */}
            <div class="panel api-docs">
                <iframe ref={frame} classList={{ unseen: !drawn() }} src="/swagger-ui" title="API documentation" onLoad={watch} />
            </div>
        </>
    )
}
