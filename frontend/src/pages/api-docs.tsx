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
            <iframe ref={frame} class="panel api-docs" src="/swagger-ui" title="API documentation" onLoad={() => setLoaded(true)} />
        </>
    )
}
