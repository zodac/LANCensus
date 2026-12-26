// Describes the API, and tries it out, with Swagger UI in a frame (swagger-ui.ts).
import { createEffect, createSignal, type JSX } from "solid-js"
import { isDark } from "../theme"

export function ApiDocs(): JSX.Element {
    let frame: HTMLIFrameElement | undefined
    const [loaded, setLoaded] = createSignal(false)
    createEffect(() => {
        if (loaded()) {
            frame?.contentDocument?.documentElement.classList.toggle("dark-mode", isDark())
        }
    })
    return (
        <>
            <h1>API</h1>
            {/* Hidden until it has the theme, as it would first be white */}
            <div class="panel api-docs">
                <iframe ref={frame} classList={{ unseen: !loaded() }} src="/swagger-ui" title="API documentation" onLoad={() => setLoaded(true)} />
            </div>
        </>
    )
}
