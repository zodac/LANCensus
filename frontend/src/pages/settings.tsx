// The settings that can be changed in the app. The others are environment variables.
import { createSignal, For, Show, type JSX } from "solid-js"
import { patch } from "../api"
import type { Option } from "../devices"
import { count, exact, lengthOfTime } from "../format"
import { Ago, Choice, createAction } from "../parts"
import { me, refresh, state } from "../state"
import { ApiKeys } from "./api-keys"
import { Backup } from "./backup"
import { InventorySettings } from "./inventory-settings"
import { Notifications } from "./notifications"
import { PortScanOfAll } from "./port-scan"

const CRON = "cron"
const units: Option[] = [{ value: "s", label: "seconds" }, { value: "m", label: "minutes" }, { value: "h", label: "hours" }, { value: CRON, label: "cron schedule" }]
const most: Record<string, number> = { s: 9999, m: 1440, h: 24 } // the server takes four digits, and a day

// "initial": what is being typed is only replaced by saving it.
function IntervalForm(props: { initial: string }): JSX.Element {
    const initial = lengthOfTime(props.initial)
    const [amount, setAmount] = createSignal(initial?.amount ?? 5)
    const [unit, setUnit] = createSignal(initial?.unit ?? CRON)
    const [cron, setCron] = createSignal(initial ? "" : props.initial)
    const typed = (): string => unit() === CRON ? cron().trim() : `${String(amount())}${unit()}`
    const { busy, run, Outcome } = createAction()
    const save = (event: SubmitEvent): void => {
        event.preventDefault()
        const body = { interval: typed() }
        void run(async () => {
            const { interval } = await patch<{ interval: string }>("/api/scanning", body)
            // As the server writes it: 60 seconds are 1 minute
            const length = lengthOfTime(interval)
            if (length) {
                setAmount(length.amount)
                setUnit(length.unit)
            } else {
                setCron(interval)
            }
            await refresh("status")
            return "Saved"
        })
    }
    return (
        <form class="tool" onSubmit={save}>
            <label for="interval">Scan interval</label>
            <Show
                when={unit() === CRON}
                fallback={<input id="interval" type="number" min="1" max={most[unit()]} required value={amount()} onInput={event => setAmount(event.currentTarget.valueAsNumber)} />}
            >
                <input id="interval" class="mono" maxlength="200" autocomplete="off" spellcheck={false} required placeholder="*/15 * * * *" value={cron()} onInput={event => setCron(event.currentTarget.value)} />
            </Show>
            <Choice label="Unit" value={unit()} options={units} onChange={setUnit} />
            <button type="submit" class="main" disabled={busy() || typed() === props.initial}>Save</button>
            <Outcome />
        </form>
    )
}

function Scanning(): JSX.Element {
    return (
        <section class="panel">
            <h2>Scanning</h2>
            <Show when={state.status}>{found => <IntervalForm initial={found().scanInterval} />}</Show>
            <dl class="details">
                <div><dt>Last scan</dt><dd><Ago time={state.status?.lastScan ?? null} /></dd></div>
            </dl>
            <ul class="labels targets">
                <For each={state.status?.targets} fallback={<li class="quiet">Nothing has been scanned yet.</li>}>
                    {target => (
                        <li>
                            <b class="mono">{target.target}</b>
                            <Show when={target.error === ""} fallback={<span class="problem">Failing since {exact(target.failingSince)}: {target.error}</span>}>
                                <span class="target-state"><span class="text-online">Working</span><span class="quiet">{count(target.found, "device")} answered</span></span>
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
            <Notifications />
            <Scanning />
            <PortScanOfAll />
            <Show when={state.status?.inventory}><InventorySettings /></Show>
            <Backup />
            {/* Without a sign-in the API needs no key */}
            <Show when={me()?.signIn}><ApiKeys /></Show>
        </>
    )
}
