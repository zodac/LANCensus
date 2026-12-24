import { createEffect, createMemo, createSignal, For, Show, type JSX } from "solid-js"
import { change, post, type Device } from "../api"
import { categoryOf, countDevices, displayName, mainMac, narrow, ownerOf, roomOf, search, sortDevices, targetsOf, type Column, type Labels, type Tab } from "../devices"
import { count, exact } from "../format"
import { Icon } from "../icons"
import { AddressLink, Ago, CategoryIcon, CategoryPill, Choice, Field, FormDialog, labelOptions, NewBadge, StatusPill } from "../parts"
import { Link, navigate } from "../router"
import { act, changeView, filters, mayEdit, query, refresh, setQuery, sort, state } from "../state"
import { DeleteDialog, describe } from "./delete-dialog"

const columns: Array<{ column: Column, label: string, class?: string }> = [
    { column: "device", label: "Device" },
    { column: "owner", label: "Owner", class: "wide" },
    { column: "room", label: "Room", class: "wide" },
    { column: "ip", label: "IP address" },
    { column: "vendor", label: "Vendor", class: "wide" },
    { column: "status", label: "Status" },
    { column: "lastSeen", label: "Last seen", class: "wide" },
]
const tabs: Array<{ tab: Tab, label: string }> = [
    { tab: "all", label: "All" },
    { tab: "online", label: "Online" },
    { tab: "offline", label: "Offline" },
]

function Tile(props: { label: string, value: number, class?: string, hint?: string }): JSX.Element {
    return (
        <div class="panel tile">
            <span class="quiet">{props.label}</span>
            <span class={`number ${props.class ?? ""}`}>{props.value}</span>
            <Show when={props.hint}><span class="quiet hint">{props.hint}</span></Show>
        </div>
    )
}

function Tiles(props: { devices: Device[] }): JSX.Element {
    const counts = createMemo(() => countDevices(props.devices))
    return (
        <div class="tiles">
            <Tile label="Total" value={counts().total} hint={counts().unknown > 0 ? `${String(counts().unknown)} unknown` : undefined} />
            <Tile label="Online" value={counts().online} class="text-online" />
            <Tile label="Offline" value={counts().offline} class="quiet" />
            <Tile label="New" value={counts().new} class={counts().new > 0 ? "text-new" : "quiet"} />
        </div>
    )
}

function Controls(props: { onAdd(): void }): JSX.Element {
    const targets = createMemo(() => targetsOf(state.devices))
    return (
        <div class="controls">
            <div class="tabs" role="group" aria-label="Status">
                <For each={tabs}>
                    {({ tab, label }) => (
                        <button type="button" aria-pressed={filters().tab === tab} onClick={() => { changeView({ filters: { tab } }) }}>{label}</button>
                    )}
                </For>
            </div>
            <button type="button" class="toggle" aria-pressed={filters().onlyNew} onClick={() => { changeView({ filters: { onlyNew: !filters().onlyNew } }) }}>New</button>
            <label class="search">
                <Icon name="search" />
                <input type="search" placeholder="Search devices…" aria-label="Search devices" value={query()} onInput={event => setQuery(event.currentTarget.value)} />
            </label>
            <Choice
                label="Category" value={filters().category} onChange={category => { changeView({ filters: { category } }) }}
                options={[{ value: "", label: "All categories" }, ...labelOptions(state.categories), { value: "none", label: "No category" }]}
            />
            <Choice
                label="Owner" value={filters().owner} onChange={owner => { changeView({ filters: { owner } }) }}
                options={[{ value: "", label: "All owners" }, ...labelOptions(state.owners), { value: "none", label: "No owner" }]}
            />
            <Choice
                label="Room" value={filters().room} onChange={room => { changeView({ filters: { room } }) }}
                options={[{ value: "", label: "All rooms" }, ...labelOptions(state.rooms), { value: "none", label: "No room" }]}
            />
            <Choice
                label="Scan target" value={filters().target} onChange={target => { changeView({ filters: { target } }) }}
                options={[{ value: "", label: "All networks" }, ...targets().map(target => ({ value: target, label: target }))]}
            />
            <Show when={mayEdit()}><button type="button" onClick={() => { props.onAdd() }}>Add device</button></Show>
        </div>
    )
}

function SortHeader(props: { column: Column, label: string, class?: string }): JSX.Element {
    const active = (): boolean => sort().column === props.column
    const direction = (): "ascending" | "descending" => sort().descending ? "descending" : "ascending"
    const click = (): void => {
        changeView({ sort: { column: props.column, descending: active() && !sort().descending } })
    }
    return (
        <th class={props.class} aria-sort={active() ? direction() : undefined}>
            <button type="button" onClick={click}>{props.label}<span class="arrow" aria-hidden="true">{active() ? (sort().descending ? "▼" : "▲") : ""}</span></button>
        </th>
    )
}

function Row(props: { device: Device, ticked: boolean, onTick(ticked: boolean): void }): JSX.Element {
    const category = (): ReturnType<typeof categoryOf> => categoryOf(props.device, state.categories)
    const address = (): string => `/devices/${String(props.device.id)}`
    const open = (event: MouseEvent): void => {
        const onControl = (event.target as Element).closest("a, button, input, label") !== null
        if (!onControl && getSelection()?.isCollapsed !== false) {
            navigate(address())
        }
    }
    const markKnown = (): void => {
        const path = `/api/devices/${String(props.device.id)}`
        void act(() => change("PATCH", path, { known: true }))
    }
    const seen = (): string | undefined => props.device.onlineSince === null
        ? undefined
        : `${exact(props.device.lastSeen)}, online since ${exact(props.device.onlineSince)}`
    return (
        <tr onClick={open} classList={{ ticked: props.ticked }}>
            <td class="tick">
                <Show when={mayEdit()}>
                    <label><input type="checkbox" checked={props.ticked} aria-label={`Select ${displayName(props.device)}`} onChange={event => { props.onTick(event.currentTarget.checked) }} /></label>
                </Show>
            </td>
            <td class="device">
                <CategoryIcon category={category()} />
                <div>
                    <div class="name-line">
                        <Link to={address()} class={props.device.name.trim() === "" ? "name quiet" : "name"}>{displayName(props.device)}</Link>
                        <Show when={!props.device.known}>
                            <NewBadge label={`New: mark ${displayName(props.device)} as known`} onClick={markKnown} />
                        </Show>
                    </div>
                    <div class="name-line">
                        <span class="mono small quiet">
                            {mainMac(props.device)?.mac}<Show when={props.device.macs.length > 1}> +{props.device.macs.length - 1}</Show>
                        </span>
                        <Show when={category()}>{found => <CategoryPill category={found()} />}</Show>
                    </div>
                </div>
            </td>
            <td class="wide">{ownerOf(props.device, state.owners)?.name}</td>
            <td class="wide">{roomOf(props.device, state.rooms)?.name}</td>
            <td class="ip"><Show when={props.device.ip !== ""}><AddressLink ip={props.device.ip} /></Show></td>
            <td class="wide">{mainMac(props.device)?.vendor}</td>
            <td><StatusPill status={props.device.status} /></td>
            <td class="wide quiet"><Ago time={props.device.lastSeen} title={seen()} /></td>
        </tr>
    )
}

function AddDialog(props: { onClose(): void }): JSX.Element {
    const [mac, setMac] = createSignal("")
    const [name, setName] = createSignal("")
    const add = async (): Promise<void> => {
        const device = await post<Device>("/api/devices", { mac: mac(), name: name() })
        await refresh()
        navigate(`/devices/${String(device.id)}`)
    }
    return (
        <FormDialog title="Add a device" submit="Add" onSubmit={add} onClose={props.onClose}>
            <Field label="MAC address">
                {id => <input id={id} class="mono" required placeholder="00:11:22:aa:bb:cc" autocomplete="off" value={mac()} onInput={event => setMac(event.currentTarget.value)} />}
            </Field>
            <Field label="Name (optional)">
                {id => <input id={id} maxlength="200" autocomplete="off" value={name()} onInput={event => setName(event.currentTarget.value)} />}
            </Field>
            <p class="quiet">If a device already has this MAC address, that one opens, unchanged.</p>
        </FormDialog>
    )
}

function MergeDialog(props: { devices: Device[], onDone(): void, onClose(): void }): JSX.Element {
    const [keep, setKeep] = createSignal<number>()
    const kept = (): number | undefined => keep() ?? props.devices.find(device => device.known)?.id ?? props.devices[0]?.id
    const merge = async (): Promise<void> => {
        const id = kept()
        const others = props.devices.map(device => device.id).filter(other => other !== id)
        await change("POST", `/api/devices/${String(id)}/merge`, { ids: others })
        props.onDone()
        await refresh()
    }
    return (
        <FormDialog title={`Merge ${count(props.devices.length, "device")} into one`} submit="Merge" onSubmit={merge} onClose={props.onClose}>
            <fieldset>
                <legend>Which one's name, category, owner, room and notes should stay?</legend>
                <For each={props.devices}>
                    {device => (
                        <label class="option">
                            <input type="radio" name="keep" checked={device.id === kept()} onChange={() => setKeep(device.id)} />{describe(device)}
                        </label>
                    )}
                </For>
            </fieldset>
            <p class="quiet">It takes the others' MAC addresses, and the others are deleted.</p>
        </FormDialog>
    )
}

export function DeviceList(): JSX.Element {
    const [ticked, setTicked] = createSignal<ReadonlySet<number>>(new Set())
    const [dialog, setDialog] = createSignal<"add" | "merge" | "delete">()
    const labels = (): Labels => ({ categories: state.categories, owners: state.owners, rooms: state.rooms })
    // A filter for something that has been deleted since would hide every device
    const usable = createMemo(() => {
        const has = (list: Array<{ id: number }>, id: string): boolean => id === "none" || list.some(one => String(one.id) === id)
        const { category, owner, room, target } = filters()
        return {
            ...filters(),
            category: has(state.categories, category) ? category : "",
            owner: has(state.owners, owner) ? owner : "",
            room: has(state.rooms, room) ? room : "",
            target: targetsOf(state.devices).includes(target) ? target : "",
        }
    })
    const found = createMemo(() => search(state.devices, query(), usable(), labels()))
    const shown = createMemo(() => sortDevices(narrow(found(), usable()), sort(), labels()))
    // Only those on the screen, so that nothing hidden is ever deleted
    const selected = createMemo(() => shown().filter(device => ticked().has(device.id)))

    const tick = (id: number, on: boolean): void => {
        const next = new Set(ticked())
        if (on) {
            next.add(id)
        } else {
            next.delete(id)
        }
        setTicked(next)
    }
    let tickAll: HTMLInputElement | undefined
    const allTicked = (): boolean => shown().length > 0 && selected().length === shown().length
    createEffect(() => {
        if (tickAll) {
            tickAll.indeterminate = selected().length > 0 && !allTicked()
        }
    })
    const close = (): void => {
        setDialog(undefined)
    }
    const clear = (): void => {
        setTicked(new Set<number>())
    }
    return (
        <>
            <h1 class="hidden">Devices</h1>
            <Tiles devices={found()} />
            <Controls onAdd={() => setDialog("add")} />
            <Show when={selected().length > 0}>
                <div class="panel selection" role="group" aria-label="Selected devices">
                    <span>{selected().length} selected</span>
                    <button type="button" disabled={selected().length < 2} onClick={() => setDialog("merge")}>Merge</button>
                    <button type="button" class="danger" onClick={() => setDialog("delete")}>Delete</button>
                    <button type="button" class="plain" onClick={clear}>Clear</button>
                </div>
            </Show>
            <div class="panel table">
                <table>
                    <thead>
                        <tr>
                            <th class="tick">
                                <Show when={mayEdit()}>
                                    <label>
                                        <input
                                            ref={tickAll} type="checkbox" aria-label="Select all" checked={allTicked()}
                                            onChange={event => setTicked(new Set(event.currentTarget.checked ? shown().map(device => device.id) : []))}
                                        />
                                    </label>
                                </Show>
                            </th>
                            <For each={columns}>{column => <SortHeader {...column} />}</For>
                        </tr>
                    </thead>
                    <tbody>
                        <For each={shown()}>
                            {device => <Row device={device} ticked={ticked().has(device.id)} onTick={on => { tick(device.id, on) }} />}
                        </For>
                    </tbody>
                </table>
                <Show when={shown().length === 0}>
                    <p class="empty quiet">{state.devices.length === 0 ? "No devices yet. They appear here when a scan finds them." : "No device matches."}</p>
                </Show>
            </div>
            <Show when={dialog() === "add"}><AddDialog onClose={close} /></Show>
            <Show when={dialog() === "merge"}><MergeDialog devices={selected()} onDone={clear} onClose={close} /></Show>
            <Show when={dialog() === "delete"}><DeleteDialog devices={selected()} onDone={clear} onClose={close} /></Show>
        </>
    )
}
