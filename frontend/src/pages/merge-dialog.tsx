import { createMemo, createSignal, For, Show, type JSX } from "solid-js"
import { change, deviceApi, type Device } from "../api"
import { displayName, pageOf, search, shortMacs, sortDevices } from "../devices"
import { count } from "../format"
import { FormDialog, Pager } from "../parts"
import { devicePage, navigate } from "../router"
import { anyFilters, refresh, state } from "../state"
import { describe } from "./delete-dialog"

const PAGE_SIZE = 25

// Which device stays, unless somebody chooses: one that a person knows already.
function usualOf(devices: Device[]): number | undefined {
    return (devices.find(device => device.known) ?? devices[0])?.id
}

async function merge(devices: Device[], kept: number | undefined): Promise<void> {
    if (kept !== undefined) {
        await change("POST", `${deviceApi(kept)}/merge`, { ids: devices.map(device => device.id).filter(id => id !== kept) })
    }
}

function KeepChoice(props: { devices: Device[], kept: number | undefined, onKeep(id: number): void }): JSX.Element {
    return (
        <>
            <fieldset>
                <legend>Which one's name, device type, owner, room and notes should stay?</legend>
                <For each={props.devices}>
                    {device => (
                        <label class="option">
                            <input type="radio" name="keep" checked={device.id === props.kept} onChange={() => { props.onKeep(device.id) }} />{describe(device)}
                        </label>
                    )}
                </For>
            </fieldset>
            <p class="quiet">It takes the others' MAC addresses, and the others are deleted.</p>
        </>
    )
}

export function MergeDialog(props: { devices: Device[], onDone(): void, onClose(): void }): JSX.Element {
    const [keep, setKeep] = createSignal<number>()
    const kept = (): number | undefined => keep() ?? usualOf(props.devices)
    const submit = async (): Promise<void> => {
        await merge(props.devices, kept())
        props.onDone()
        await refresh("devices")
    }
    return (
        <FormDialog title={`Merge ${count(props.devices.length, "device")} into one`} submit="Merge" onSubmit={submit} onClose={props.onClose}>
            <KeepChoice devices={props.devices} kept={kept()} onKeep={setKeep} />
        </FormDialog>
    )
}

// From a device's page, so the other one is chosen here too.
export function MergeWithDialog(props: { device: Device, onClose(): void }): JSX.Element {
    const [query, setQuery] = createSignal("")
    const [number, setNumber] = createSignal(1)
    const [otherId, setOtherId] = createSignal<number>()
    const [keep, setKeep] = createSignal<number>()
    const other = (): Device | undefined => state.devices.find(device => device.id === otherId())
    const both = (): Device[] => [props.device, other()].filter(device => device !== undefined)
    const kept = (): number | undefined => keep() ?? usualOf(both())
    const found = createMemo(() => sortDevices(
        search(state.devices, query(), anyFilters).filter(device => device.id !== props.device.id),
        { column: "device", descending: false },
        { deviceTypes: state.deviceTypes, owners: state.owners, rooms: state.rooms },
    ))
    const current = createMemo(() => pageOf(found(), number(), PAGE_SIZE))
    let list: HTMLDivElement | undefined
    const turn = (to: number): void => {
        setNumber(to)
        list?.scrollTo(0, 0)
    }
    const choose = (id: number): void => {
        setKeep(undefined)
        setOtherId(id)
    }
    const submit = async (): Promise<void> => {
        const id = kept()
        await merge(both(), id)
        if (id !== undefined && id !== props.device.id) {
            navigate(devicePage(id))
        }
        await refresh("devices")
    }
    // Enter would merge, and not search
    const onKeyDown = (event: KeyboardEvent): void => {
        if (event.key === "Enter") {
            event.preventDefault()
        }
    }
    return (
        <FormDialog
            title={<>Merge <span class="text-randomised">{displayName(props.device)}</span> with…</>}
            submit="Merge" incomplete={other() === undefined} onSubmit={submit} onClose={props.onClose}
        >
            <input
                type="search" aria-label="Search devices to merge with" placeholder="Search devices by name, MAC, IP,…" value={query()} onKeyDown={onKeyDown}
                onInput={event => {
                    setQuery(event.currentTarget.value)
                    turn(1)
                }}
            />
            <div ref={list} class="merge-list" classList={{ paged: current().count > 1 }} role="radiogroup" aria-label="Merge with">
                <For each={current().items} fallback={<p class="quiet">No matches</p>}>
                    {device => (
                        <label class="option">
                            <input type="radio" name="other" checked={device.id === otherId()} onChange={() => { choose(device.id) }} />
                            <span>
                                <b>{displayName(device)}</b>
                                <span class="small quiet">{[device.ip, shortMacs(device)].filter(text => text !== "").join(" · ")}</span>
                            </span>
                        </label>
                    )}
                </For>
            </div>
            <Show when={current().count > 1}><Pager label="Pages of devices" page={current()} total={found().length} onTurn={turn} /></Show>
            <Show when={other()}><KeepChoice devices={both()} kept={kept()} onKeep={setKeep} /></Show>
        </FormDialog>
    )
}
