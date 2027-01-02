// The settings that can be changed in the app. The others are environment variables.
import { createSignal, For, Show, type JSX } from "solid-js"
import { change } from "../api"
import type { Option } from "../devices"
import { count, exact, lengthOfTime } from "../format"
import { Ago, Choice, PanelTitle } from "../parts"
import { createSaver, type Saver } from "../saving"
import { me, refresh, state } from "../state"
import { ApiKeys } from "./api-keys"
import { Backup } from "./backup"
import { InventorySettings } from "./inventory-settings"
import { Notifications } from "./notifications"
import { PortScanOfAll } from "./port-scan"
import { createField, hasLeft, Pencil, type Source } from "./text-field"

const CRON = "cron"
const units: Option[] = [{ value: "s", label: "seconds" }, { value: "m", label: "minutes" }, { value: "h", label: "hours" }, { value: CRON, label: "cron schedule" }]
const most: Record<string, number> = { s: 9999, m: 1440, h: 24 } // the server takes four digits, and a day

const named: Record<string, string> = { s: "second", m: "minute", h: "hour" }

// The number and its unit are saved together, once somebody leaves both: 5 seconds are never meant on the way from 5 minutes to 30 seconds.
function Interval(props: { saved: string, saver: Saver }): JSX.Element {
    const [amount, setAmount] = createSignal(5)
    const [unit, setUnit] = createSignal(CRON)
    const [cron, setCron] = createSignal("")
    const field = createField((): Source => {
        const length = lengthOfTime(props.saved)
        setAmount(length?.amount ?? 5)
        setUnit(length?.unit ?? CRON)
        setCron(length ? "" : props.saved)
        return {
            text: props.saved,
            save: async interval => await props.saver.save(async () => {
                await change("PATCH", "/api/scanning", { interval })
                await refresh("status")
            }),
        }
    })
    const typed = (): void => { field.type(unit() === CRON ? cron() : `${String(amount())}${unit()}`) }
    const shown = (): string => {
        const length = lengthOfTime(props.saved)
        return length ? count(length.amount, named[length.unit] ?? "") : props.saved
    }
    const press = (event: KeyboardEvent): void => {
        if (event.key === "Escape") {
            field.cancel()
        } else if (event.key === "Enter" && event.target instanceof HTMLInputElement && !event.isComposing) {
            event.preventDefault() // it would press the pencil, which gets the focus
            field.save()
        }
    }
    const leave = (event: FocusEvent & { currentTarget: HTMLElement }): void => {
        if (hasLeft(event)) {
            field.save()
        }
    }
    return (
        <div>
            <dt class="with-pencil">Scan interval<Pencil of="scan interval" field={field} /></dt>
            <dd>
                <Show when={field.editing()} fallback={<span class="editable" classList={{ mono: !lengthOfTime(props.saved) }} onClick={() => { field.clicked() }}>{shown()}</span>}>
                    <span class="several" onKeyDown={press} onFocusOut={leave}>
                        <Show
                            when={unit() === CRON}
                            fallback={(
                                <input
                                    ref={element => { field.input(element) }} aria-label="Scan interval" type="number" min="1" max={most[unit()]} value={amount()} readOnly={field.busy()}
                                    onInput={event => { setAmount(event.currentTarget.valueAsNumber); typed() }}
                                />
                            )}
                        >
                            <input
                                ref={element => { field.input(element) }} class="mono" aria-label="Scan interval" maxlength="200" autocomplete="off" spellcheck={false} placeholder="*/15 * * * *"
                                value={cron()} readOnly={field.busy()} onInput={event => { setCron(event.currentTarget.value); typed() }}
                            />
                        </Show>
                        <Choice label="Unit" value={unit()} options={units} onChange={chosen => { setUnit(chosen); typed() }} />
                    </span>
                </Show>
            </dd>
        </div>
    )
}

function Scanning(): JSX.Element {
    const saver = createSaver()
    return (
        <section class="panel">
            <PanelTitle title="Scanning" outcome={<saver.Outcome />} />
            <dl class="facts scanning">
                <Show when={state.status}>{found => <Interval saved={found().scanInterval} saver={saver} />}</Show>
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
