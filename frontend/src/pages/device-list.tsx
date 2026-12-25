import { createEffect, createMemo, createSignal, createUniqueId, For, Show, type JSX } from "solid-js"
import { change, post, type Device } from "../api"
import { categoryOf, countDevices, displayName, mainMac, narrow, ownerOf, roomOf, search, sortDevices, targetsOf, vendorsOf, type Column, type Labels, type Tab } from "../devices"
import { count, exact, macText } from "../format"
import { Icon } from "../icons"
import { AddressLink, Ago, CategoryIcon, Choice, Field, FormDialog, labelOptions, LabelPill, NewBadge, StatusPill } from "../parts"
import { Link, navigate } from "../router"
import { act, changeView, filters, mayEdit, query, refresh, setQuery, shownColumns, sort, state } from "../state"
import { DeleteDialog, describe } from "./delete-dialog"
import { Hours } from "./uptime"
import { ColumnHeaders, ColumnMenu } from "./table-header"

const tabs: Array<{ tab: Tab, label: string }> = [
    { tab: "all", label: "All" },
    { tab: "online", label: "Online" },
    { tab: "offline", label: "Offline" },
    { tab: "new", label: "New" },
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

// active: how many of the search and menus narrow the list. A phone hides those behind a button, which shows it
function Controls(props: { active: number, onAdd(): void }): JSX.Element {
    const id = createUniqueId()
    const [open, setOpen] = createSignal(false)
    const targets = createMemo(() => targetsOf(state.devices))
    return (
        <div class="controls">
            <div class="tabs" role="group" aria-label="Show">
                <For each={tabs}>
                    {({ tab, label }) => (
                        <button type="button" aria-pressed={filters().tab === tab} onClick={() => { changeView({ filters: { tab } }) }}>{label}</button>
                    )}
                </For>
            </div>
            <button
                type="button" class="filter-button" aria-expanded={open()} aria-controls={id} classList={{ active: props.active > 0 }}
                aria-label={props.active > 0 ? `Filter, ${String(props.active)} in use` : "Filter"} title="Filter" onClick={() => setOpen(!open())}
            >
                <Icon name="list-filter" /><span class="filter-word">Filter</span><Show when={props.active > 0}><span>{props.active}</span></Show>
            </button>
            <div id={id} class="filters" classList={{ open: open() }}>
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
            </div>
            <Show when={mayEdit()}>
                <button type="button" class="main add-button" aria-label="Add device" title="Add device" onClick={() => { props.onAdd() }}>
                    <Icon name="plus" /><span class="wide">Add device</span>
                </button>
            </Show>
        </div>
    )
}

const pageOf = (device: Device): string => `/devices/${String(device.id)}`

function Cell(props: { device: Device, column: Column }): JSX.Element {
    const category = (): ReturnType<typeof categoryOf> => categoryOf(props.device, state.categories)
    const markKnown = (): void => {
        const path = `/api/devices/${String(props.device.id)}`
        void act(() => change("PATCH", path, { known: true }))
    }
    const seen = (): string | undefined => props.device.onlineSince === null
        ? undefined
        : `${exact(props.device.lastSeen)}, online since ${exact(props.device.onlineSince)}`
    const cells: Record<Column, () => JSX.Element> = {
        device: () => (
            <>
                <CategoryIcon category={category()} />
                <div>
                    <div class="name-line">
                        <Link to={pageOf(props.device)} class={props.device.name.trim() === "" ? "name quiet" : "name"}>{displayName(props.device)}</Link>
                        <Show when={!props.device.known}>
                            <NewBadge label={`New: mark ${displayName(props.device)} as no longer new`} onClick={markKnown} />
                        </Show>
                    </div>
                    <div class="name-line">
                        <span class="mono small quiet">
                            {macText(mainMac(props.device)?.mac)}<Show when={props.device.macs.length > 1}> +{props.device.macs.length - 1}</Show>
                        </span>
                        <Show when={category()}>{found => <LabelPill label={found()} />}</Show>
                    </div>
                </div>
            </>
        ),
        owner: () => <Show when={ownerOf(props.device, state.owners)}>{found => <LabelPill label={found()} />}</Show>,
        room: () => <Show when={roomOf(props.device, state.rooms)}>{found => <LabelPill label={found()} />}</Show>,
        ip: () => <Show when={props.device.ip !== ""}><AddressLink ip={props.device.ip} /></Show>,
        vendor: () => <>{vendorsOf(props.device)[0]}</>,
        status: () => <StatusPill status={props.device.status} />,
        uptime: () => <Hours hours={props.device.hours} until={props.device.hoursUntil} />,
        lastSeen: () => <span class="quiet"><Ago time={props.device.lastSeen} title={seen()} /></span>,
    }
    return <>{cells[props.column]()}</>
}

function Row(props: { device: Device, ticked: boolean, onTick(ticked: boolean): void }): JSX.Element {
    const open = (event: MouseEvent): void => {
        const onControl = (event.target as Element).closest("a, button, input, label") !== null
        if (!onControl && getSelection()?.isCollapsed !== false) {
            navigate(pageOf(props.device))
        }
    }
    return (
        <tr onClick={open} classList={{ ticked: props.ticked }}>
            <td class="tick">
                <Show when={mayEdit()}>
                    <label><input type="checkbox" checked={props.ticked} aria-label={`Select ${displayName(props.device)}`} onChange={event => { props.onTick(event.currentTarget.checked) }} /></label>
                </Show>
            </td>
            <For each={shownColumns()}>{column => <td class={column}><Cell device={props.device} column={column} /></td>}</For>
            <td />
        </tr>
    )
}

// The devices that the filters hide, as rows without any height. The browser makes the columns wide enough for these too, so that they don't
// change with the filters. `visibility: collapse` is meant for this, but Firefox leaves such rows out of the widths.
function HiddenRows(props: { devices: Device[] }): JSX.Element {
    return (
        <tbody class="hidden-rows" aria-hidden="true">
            <For each={props.devices}>
                {device => (
                    <tr>
                        <td />
                        <For each={shownColumns()}>{column => <td class={column}><div><Cell device={device} column={column} /></div></td>}</For>
                        <td />
                    </tr>
                )}
            </For>
        </tbody>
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
                {id => <input id={id} class="mono capitals" required placeholder="00:11:22:AA:BB:CC" autocomplete="off" value={mac()} onInput={event => setMac(event.currentTarget.value)} />}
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
    const active = (): number => [query().trim(), usable().category, usable().owner, usable().room, usable().target].filter(one => one !== "").length
    const found = createMemo(() => search(state.devices, query(), usable(), labels()))
    const shown = createMemo(() => sortDevices(narrow(found(), usable()), sort(), labels()))
    const hidden = createMemo(() => {
        const visible = new Set(shown())
        return state.devices.filter(device => !visible.has(device))
    })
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
            <Controls active={active()} onAdd={() => setDialog("add")} />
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
                            <ColumnHeaders />
                            <th class="columns-cell"><ColumnMenu /></th>
                        </tr>
                    </thead>
                    <tbody>
                        <For each={shown()}>
                            {device => <Row device={device} ticked={ticked().has(device.id)} onTick={on => { tick(device.id, on) }} />}
                        </For>
                    </tbody>
                    <HiddenRows devices={hidden()} />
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
