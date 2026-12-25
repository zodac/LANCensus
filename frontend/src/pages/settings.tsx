// The settings. Only those of the notifications can be changed here: the others are environment variables.
import { For, Show, type JSX } from "solid-js"
import { count, exact, interval } from "../format"
import { Ago } from "../parts"
import { state } from "../state"
import { Backup } from "./backup"
import { Notifications } from "./notifications"

function Scanning(): JSX.Element {
    return (
        <section class="panel">
            <h2>Scanning</h2>
            <dl class="details">
                <div><dt>Scan interval</dt><dd>{interval(state.status?.scanInterval ?? "")}</dd></div>
                <div><dt>Last scan</dt><dd><Ago time={state.status?.lastScan ?? null} /></dd></div>
                <div><dt>Environment variable</dt><dd><code>SCAN_INTERVAL</code></dd></div>
            </dl>
            <ul class="labels">
                <For each={state.status?.targets} fallback={<li class="quiet">Nothing has been scanned yet.</li>}>
                    {target => (
                        <li>
                            <b class="mono grow">{target.target}</b>
                            <Show when={target.error === ""} fallback={<span class="problem">Failing since {exact(target.failingSince)}: {target.error}</span>}>
                                <span class="text-online">Working</span><span class="quiet">{count(target.found, "device")} answered</span>
                            </Show>
                        </li>
                    )}
                </For>
            </ul>
        </section>
    )
}

export function Settings(): JSX.Element {
    return (
        <>
            <h1>Settings</h1>
            <p class="quiet">Notifications are set here. The other settings are environment variables, such as in <code>docker-compose.yml</code>, and a change of those needs a restart.</p>
            <Notifications />
            <Scanning />
            <Backup />
        </>
    )
}
