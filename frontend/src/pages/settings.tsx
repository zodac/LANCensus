// Shows the settings. They are environment variables, so nothing here changes them.
import { createSignal, For, Show, type JSX } from "solid-js"
import { change } from "../api"
import { count, exact, interval, messageOf } from "../format"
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
            <Show when={state.status?.notifications} fallback={<p>Off. Set <code>APPRISE_URL</code> to hear about new devices.</p>}>
                <p>On, through your <a href="https://github.com/caronc/apprise-api" target="_blank" rel="noreferrer">Apprise</a> server.</p>
                <dl class="details">
                    <div><dt>Sent to</dt><dd><Show when={state.status?.notificationTag} fallback="Services without a tag">Services tagged <b>{state.status?.notificationTag}</b></Show></dd></div>
                    <div><dt>Environment variables</dt><dd><code>APPRISE_URL</code>, <code>APPRISE_TAG</code></dd></div>
                </dl>
                <Show when={mayEdit()}>
                    <div class="tool">
                        <button type="button" disabled={busy()} onClick={() => void test()}>Send a test</button>
                        <span class="quiet" role="status">{sent() ? "Apprise accepted it." : ""}</span>
                        <Problem text={problem()} />
                    </div>
                </Show>
            </Show>
        </section>
    )
}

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
            <p class="quiet">Settings are environment variables, such as in <code>docker-compose.yml</code>. A change needs a restart.</p>
            <Notifications />
            <Scanning />
            <Backup />
        </>
    )
}
