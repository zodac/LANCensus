import { createSignal, For, Show, type JSX } from "solid-js"
import { change } from "../api"
import { count, exact, messageOf } from "../format"
import { Ago, Problem } from "../parts"
import { mayEdit, state } from "../state"
import { Backup } from "./backup"

function Notifications(): JSX.Element {
    const [busy, setBusy] = createSignal(false)
    const [sent, setSent] = createSignal(false)
    const [problem, setProblem] = createSignal("")
    const test = async (): Promise<void> => {
        setBusy(true)
        setSent(false)
        setProblem("")
        try {
            await change("POST", "/api/notifications/test")
            setSent(true)
        } catch (error) {
            setProblem(messageOf(error))
        }
        setBusy(false)
    }
    return (
        <section class="panel">
            <h2>Notifications</h2>
            <Show when={state.status?.notifications} fallback={<p class="quiet">Off. Set <code>APPRISE_URL</code> to hear about new devices.</p>}>
                <div class="tool">
                    <button type="button" disabled={busy()} onClick={() => void test()}>Send a test</button>
                    <span class="quiet" role="status">{sent() ? "Apprise accepted it." : ""}</span>
                    <Problem text={problem()} />
                </div>
            </Show>
        </section>
    )
}

export function About(): JSX.Element {
    return (
        <>
            <h1>About</h1>
            <section class="panel">
                <h2>LANCensus {state.status?.version}</h2>
                <p>A small self-hosted device inventory for a home network.</p>
                <p>Inspired by <a href="https://github.com/aceberg/WatchYourLAN" target="_blank" rel="noreferrer">WatchYourLAN</a> by aceberg.</p>
                <p>Icons by <a href="https://lucide.dev" target="_blank" rel="noreferrer">Lucide</a>.</p>
            </section>
            <section class="panel">
                <h2>Scanning</h2>
                <p>Last scan: <Ago time={state.status?.lastScan ?? null} /></p>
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
            <Show when={mayEdit()}><Notifications /></Show>
            <Backup />
        </>
    )
}
