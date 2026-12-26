import type { JSX } from "solid-js"
import { state } from "../state"

export function About(): JSX.Element {
    return (
        <>
            <h1>About</h1>
            <section class="panel">
                <h2>LANCensus v{state.status?.version}</h2>
                <p>A small self-hosted device inventory for a home network.</p>
                <p>
                    Inspired by <a href="https://github.com/aceberg/WatchYourLAN" target="_blank" rel="noreferrer">WatchYourLAN</a>
                    {" and "}<a href="https://github.com/AlexRosbach/LanLens" target="_blank" rel="noreferrer">LanLens</a>.
                </p>
                <p>Icons by <a href="https://lucide.dev" target="_blank" rel="noreferrer">Lucide</a>.</p>
                <p>Font: <a href="https://github.com/Omnibus-Type/Chivo" target="_blank" rel="noreferrer">Chivo</a> by Omnibus-Type.</p>
                <p>API page: <a href="https://github.com/swagger-api/swagger-ui" target="_blank" rel="noreferrer">Swagger UI</a> by SmartBear.</p>
            </section>
        </>
    )
}
