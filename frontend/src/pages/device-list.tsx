import { batch, createEffect, createMemo, createSignal, createUniqueId, For, Match, on, onCleanup, onMount, Show, Switch, type JSX } from "solid-js"
import { unwrap } from "solid-js/store"
import { change, deviceApi, post, type Device, type Label } from "../api"
import { tracks } from "../columns"
import { countDevices, deviceTypeOf, displayName, linkedDnsName, mainMac, menuChoices, narrow, ownerOf, pageOf, pageSizes, randomisedText, roomOf, search, shortMacs, sortDevices, UNNAMED, usableFilters, usualPageSize, vendorsOf, widest, type Column, type Labels, type Menu, type Option, type Page, type Tab } from "../devices"
import { exact, isWholeMac, typedMac } from "../format"
import { Icon } from "../icons"
import { Ago, Choice, DeviceTypeIcon, Field, FormDialog, LabelPill, NamedAddress, NewBadge, Pager, statusNames, StatusPill } from "../parts"
import { pinHeader } from "../pinned-header"
import { describePage, devicePage, Link, navigate, visits } from "../router"
import { act, anyFilters, changeView, columns, currentAddress, filters, mayEdit, page, pageSize, query, refresh, setPage, setQuery, shownColumns, sort, state } from "../state"
import { forgetWidths, rememberedWidth } from "../text-width"
import { lessMotion } from "../theme"
import { DeleteDialog } from "./delete-dialog"
import { MergeDialog } from "./merge-dialog"
import { Pick } from "./pick"
import { ItemLink } from "./inventory"
import { OpenPorts } from "./port-scan"
import { Hours } from "./uptime"
import { ColumnHeaders, ColumnMenu } from "./table-header"

const tabs: Array<{ tab: Tab, label: string }> = [
    { tab: "all", label: "All" },
    { tab: "online", label: "Online" },
    { tab: "offline", label: "Offline" },
    { tab: "new", label: "New" },
]

const menus: Array<{ menu: Menu, label: string, all: string }> = [
    { menu: "deviceType", label: "Device type", all: "All device types" },
    { menu: "owner", label: "Owner", all: "All owners" },
    { menu: "room", label: "Room", all: "All rooms" },
    { menu: "target", label: "Scan target", all: "All networks" },
]

// Does the same as the tab
function Tile(props: { label: string, tab: Tab, value: number, class?: string, hint?: string }): JSX.Element {
    return (
        <button type="button" class="panel tile" aria-pressed={filters().tab === props.tab} onClick={() => { changeView({ filters: { tab: props.tab } }) }}>
            <span class="quiet">{props.label}</span>
            <span class={`number ${props.class ?? ""}`}>{props.value}</span>
            <Show when={props.hint}><span class="quiet hint">{props.hint}</span></Show>
        </button>
    )
}

function Tiles(props: { devices: Device[] }): JSX.Element {
    const counts = createMemo(() => countDevices(props.devices))
    return (
        <div class="tiles" role="group" aria-label="Totals">
            <Tile label="Total" tab="all" value={counts().total} hint={counts().unknown > 0 ? `${String(counts().unknown)} unknown` : undefined} />
            <Tile label="Online" tab="online" value={counts().online} class="text-online" />
            <Tile label="Offline" tab="offline" value={counts().offline} class="quiet" />
            <Tile label="New" tab="new" value={counts().new} class={counts().new > 0 ? "text-new" : "quiet"} />
        </div>
    )
}

// The chosen one's background slides over from the one before
function Tabs(): JSX.Element {
    let group: HTMLDivElement | undefined
    const buttonOf = (chosen: Tab): HTMLElement | undefined => group?.children[tabs.findIndex(({ tab }) => tab === chosen)] as HTMLElement | undefined
    createEffect(on(() => filters().tab, (chosen, previous) => {
        const [from, to] = [previous && buttonOf(previous), buttonOf(chosen)]
        if (from && to && from !== to && !lessMotion.matches) {
            const start = { translate: `${String(from.offsetLeft - to.offsetLeft)}px`, width: `${String(from.offsetWidth)}px` }
            to.animate([start, { translate: "0px", width: `${String(to.offsetWidth)}px` }], { duration: 180, easing: "ease-out", pseudoElement: "::before" })
        }
    }))
    return (
        <div ref={group} class="tabs" role="group" aria-label="Show">
            <For each={tabs}>
                {({ tab, label }) => (
                    <button type="button" aria-pressed={filters().tab === tab} onClick={() => { changeView({ filters: { tab } }) }}>{label}</button>
                )}
            </For>
        </div>
    )
}

// Devices with any of the values that are chosen in it. The first row chooses all again.
function FilterMenu(props: { menu: Menu, label: string, all: string, choices: Option[] }): JSX.Element {
    const chosen = createMemo(() => props.choices.filter(choice => filters()[props.menu].includes(choice.value)))
    const values = (): string[] => chosen().map(choice => choice.value)
    const text = (): string => chosen().map(choice => choice.label).join(", ") || props.all
    const pick = (value: string): void => {
        const next = values().includes(value) ? values().filter(one => one !== value) : [...values(), value]
        changeView({ filters: { [props.menu]: value === "" ? [] : next } })
    }
    return (
        <Pick label={props.label} text={text()} options={[{ value: "", label: props.all }, ...props.choices]} chosen={values()} several onPick={pick}>
            <span data-cut>{text()}</span><Icon name="chevron-down" />
        </Pick>
    )
}

// active: how many of the search and menus narrow the list. A phone hides those behind a button, which shows it
function Controls(props: { active: number, choices: Record<Menu, Option[]>, onAdd(): void }): JSX.Element {
    const id = createUniqueId()
    const [open, setOpen] = createSignal(false)
    let searchBox: HTMLInputElement | undefined
    // The tab stays, as it isn't one of those that `active` counts
    const clear = (): void => {
        searchBox?.closest("main")?.focus({ preventScroll: true }) // the button goes away
        batch(() => {
            setQuery("")
            changeView({ filters: { ...anyFilters, tab: filters().tab } })
        })
    }
    // Not in a field, where it is a character like any other. On a phone it shows the search first
    const onSlash = (event: KeyboardEvent): void => {
        const typing = (event.target as Element).matches("input:not([type=checkbox]), textarea, select")
        if (event.key !== "/" || event.ctrlKey || event.metaKey || event.altKey || typing || hasOverlay()) {
            return
        }
        event.preventDefault() // or it is typed in the search, and Firefox opens a search of its own
        setOpen(true)
        searchBox?.focus()
        searchBox?.select()
    }
    document.addEventListener("keydown", onSlash)
    onCleanup(() => { document.removeEventListener("keydown", onSlash) })
    // Not every browser does this itself
    const onSearchKey = (event: KeyboardEvent): void => {
        if (event.key === "Escape" && !event.isComposing) {
            event.preventDefault()
            setQuery("")
        }
    }
    // Where they need a line of their own depends on how many there are (styles/device-list.css)
    const every = (): boolean => menus.every(({ menu }) => props.choices[menu].length > 0)
    return (
        <div class="controls-box"><div class="controls" classList={{ "every-menu": every() }}>
            <Tabs />
            <button
                type="button" class="filter-button" aria-expanded={open()} aria-controls={id} classList={{ active: props.active > 0 }}
                aria-label={props.active > 0 ? `Filter, ${String(props.active)} in use` : "Filter"} data-tip="Filter" onClick={() => setOpen(!open())}
            >
                <Icon name="list-filter" /><span class="filter-word">Filter</span><Show when={props.active > 0}><span>{props.active}</span></Show>
            </button>
            <div id={id} class="filters" classList={{ open: open() }}>
                <label class="search">
                    <Icon name="search" />
                    <input
                        ref={searchBox} type="search" data-cut placeholder="Search devices by name, MAC, IP, or Vendor…" aria-label="Search devices" aria-keyshortcuts="/"
                        value={query()} onInput={event => setQuery(event.currentTarget.value)} onKeyDown={onSearchKey}
                    />
                </label>
                <For each={menus}>
                    {({ menu, label, all }) => (
                        <Show when={props.choices[menu].length > 0}>
                            <FilterMenu menu={menu} label={label} all={all} choices={props.choices[menu]} />
                        </Show>
                    )}
                </For>
                <Show when={props.active > 0}>
                    <button type="button" class="clear-button" onClick={clear}><Icon name="x" />Clear filters</button>
                </Show>
            </div>
            <Show when={mayEdit()}>
                <button type="button" class="main add-button" aria-label="Add device" data-tip="Add device" onClick={() => { props.onAdd() }}>
                    <Icon name="plus" /><span class="add-word">Add device</span>
                </button>
            </Show>
        </div></div>
    )
}

// A dialog or menu that is open has the keyboard to itself
function hasOverlay(): boolean {
    return document.querySelector("dialog[open], [popover=auto]:popover-open") !== null
}

type OnFilter = (menu: Menu, id: number) => void

function LabelCell(props: { label: Label | undefined, menu: Menu, onFilter: OnFilter | undefined }): JSX.Element {
    const filterBy = (id: number): void => props.onFilter?.(props.menu, id)
    return <Show when={props.label}>{found => <LabelPill label={found()} onFilter={props.onFilter ? (): void => { filterBy(found().id) } : undefined} />}</Show>
}

// onFilter: for a click on a label. The row that decides the columns' widths has none
function Cell(props: { device: Device, column: Column, labels: Labels, onFilter?: OnFilter }): JSX.Element {
    const deviceType = (): ReturnType<typeof deviceTypeOf> => deviceTypeOf(props.device, props.labels.deviceTypes)
    const markKnown = (): void => {
        const path = deviceApi(props.device.id)
        void act(() => change("PATCH", path, { known: true }), "devices")
    }
    const randomised = (): string => randomisedText(props.device, mayEdit() && !props.device.known)
    const seen = (): string | undefined => props.device.onlineSince === null
        ? undefined
        : `${exact(props.device.lastSeen)}, online since ${exact(props.device.onlineSince)}`
    const cells: Record<Column, () => JSX.Element> = {
        device: () => (
            <>
                {/* Only on a phone, where the status is out of sight */}
                <span class={`status-dot ${props.device.status}`} role="img" aria-label={statusNames[props.device.status]} data-tip={statusNames[props.device.status]} data-tap />
                <DeviceTypeIcon deviceType={deviceType()} />
                <div>
                    <div class="name-line">
                        <Link to={devicePage(props.device.id)} class={displayName(props.device) === UNNAMED ? "name quiet" : "name"}>
                            <span data-cut classList={{ found: props.device.name.trim() === "" }}>{displayName(props.device)}</span>
                        </Link>
                        <Show when={!props.device.known}>
                            <NewBadge label={`New: mark ${displayName(props.device)} as no longer new`} onClick={markKnown} />
                        </Show>
                    </div>
                    <span class="mono small quiet">
                        {shortMacs(props.device)}
                        <Show when={randomised() !== ""}>
                            <span
                                class="randomised-icon" classList={{ "text-randomised": !props.device.known }} role="img" tabindex="0"
                                aria-label={randomised()} data-tip={randomised()} data-tap
                            >
                                <Icon name="shuffle" />
                            </span>
                        </Show>
                    </span>
                </div>
            </>
        ),
        deviceType: () => <LabelCell menu="deviceType" label={deviceType()} onFilter={props.onFilter} />,
        owner: () => <LabelCell menu="owner" label={ownerOf(props.device, props.labels.owners)} onFilter={props.onFilter} />,
        room: () => <LabelCell menu="room" label={roomOf(props.device, props.labels.rooms)} onFilter={props.onFilter} />,
        ip: () => <NamedAddress ip={props.device.ip} name={linkedDnsName(props.device)} />,
        vendor: () => <span data-cut>{vendorsOf(props.device)[0]}</span>,
        openPorts: () => (
            <Show when={props.device.portScan}>
                {scan => <OpenPorts device={props.device} scan={scan()} />}
            </Show>
        ),
        inventory: () => <Show when={props.device.inventoryItem}>{item => <ItemLink item={item()} />}</Show>,
        status: () => <StatusPill status={props.device.status} />,
        uptime: () => <Hours hours={props.device.hours} until={props.device.hoursUntil} />,
        lastSeen: () => <span class="quiet"><Ago time={props.device.lastSeen} title={seen()} /></span>,
    }
    return <>{cells[props.column]()}</>
}

function Row(props: { device: Device, ticked: boolean, onTick(ticked: boolean, range: boolean): void, onFilter: OnFilter }): JSX.Element {
    const onControl = (event: MouseEvent): boolean => (event.target as Element).closest("a, button, input, label") !== null
    const openTab = (): void => { window.open(devicePage(props.device.id), "_blank", "noopener") }
    const open = (event: MouseEvent): void => {
        if (onControl(event)) {
            return
        }
        // As on a link
        if (event.ctrlKey || event.metaKey) {
            openTab()
        } else if (getSelection()?.isCollapsed !== false) {
            navigate(devicePage(props.device.id))
        }
    }
    const openByMiddle = (event: MouseEvent): void => {
        if (event.button === 1 && !onControl(event)) {
            openTab()
        }
    }
    // Windows would start to scroll with the mouse
    const pressMiddle = (event: MouseEvent): void => {
        if (event.button === 1 && !onControl(event)) {
            event.preventDefault()
        }
    }
    let shift = false
    // Before the box changes. Firefox doesn't tick it for a Shift+click on the label around it
    const click = (event: MouseEvent): void => {
        shift = event.shiftKey
        if (shift && !(event.target instanceof HTMLInputElement)) {
            event.preventDefault()
            props.onTick(!props.ticked, true)
        }
    }
    // Shift would select the text between the rows
    const press = (event: MouseEvent): void => {
        if (event.shiftKey) {
            event.preventDefault()
        }
    }
    return (
        <tr
            onClick={open} onAuxClick={openByMiddle} onMouseDown={pressMiddle}
            classList={{ ticked: props.ticked, randomised: !props.device.known && mainMac(props.device)?.randomised === true }}
        >
            <td class="tick">
                <Show when={mayEdit()}>
                    <label onMouseDown={press} onClick={click}>
                        <input
                            type="checkbox" checked={props.ticked} aria-label={`Select ${displayName(props.device)}`}
                            onChange={event => { props.onTick(event.currentTarget.checked, shift) }}
                        />
                    </label>
                </Show>
            </td>
            <For each={shownColumns()}>{column => <td class={column}><Cell device={props.device} column={column} labels={state} onFilter={props.onFilter} /></td>}</For>
            <td />
        </tr>
    )
}

interface Snapshot {
    devices: Device[]
    labels: Labels
}

// Everything as it was when the table opened, or got its first device. A copy, as a refresh changes the devices where they are.
function createSnapshot(): () => Snapshot | undefined {
    return createMemo((before: Snapshot | undefined) => before ?? (state.devices.length === 0
        ? undefined
        : structuredClone({
            devices: unwrap(state.devices),
            labels: { deviceTypes: unwrap(state.deviceTypes), owners: unwrap(state.owners), rooms: unwrap(state.rooms) },
        })))
}

const [fontsLoaded, setFontsLoaded] = createSignal(false)
const fontOf = (column: Column): string => `${column === "device" ? "600" : "500"} 14px Chivo, system-ui, sans-serif`

// One row without any height, which alone decides the columns' widths (styles/device-list.css), so that they are the same on every page and with every filter,
// and only change when the table opens again. Each cell has the widest of all devices. A status or time changes while the table is open, so those
// have the widest that there can be. `visibility: collapse` is meant for this, but Firefox leaves such a row out of the widths.
function SizingRow(): JSX.Element {
    const all = createSnapshot()
    onMount(() => {
        void Promise.allSettled([fontOf("device"), fontOf("vendor")].map(font => document.fonts.load(font))).then(() => {
            if (!fontsLoaded()) {
                forgetWidths()
                setFontsLoaded(true)
            }
        })
    })
    const drawn = (column: Column, { devices, labels }: Snapshot): JSX.Element => {
        const found = createMemo(() => {
            fontsLoaded() // they are measured again then
            return widest(devices, column, labels, text => rememberedWidth(text, fontOf(column)))
        })
        return <For each={found()}>{device => <div><Cell device={device} column={column} labels={labels} /></div>}</For>
    }
    return (
        <tbody class="hidden-row" aria-hidden="true">
            <tr>
                <td />
                <For each={shownColumns()}>
                    {column => (
                        <td class={column}>
                            <Switch fallback={<Show when={all()}>{found => drawn(column, found())}</Show>}>
                                <Match when={column === "status"}><For each={["online", "offline", "unknown"] as const}>{status => <div><StatusPill status={status} /></div>}</For></Match>
                                <Match when={column === "lastSeen"}><div>59 minutes ago</div></Match>
                            </Switch>
                        </td>
                    )}
                </For>
                <td />
            </tr>
        </tbody>
    )
}

// Below the list, only if it doesn't fit on one page. The size stays after a larger one made it fit, to be able to choose a smaller one again
function ListPager(props: { page: Page<Device>, total: number }): JSX.Element {
    return (
        <Show when={props.total > Math.min(pageSize(), usualPageSize)}>
            <Pager
                label="Pages of the list" page={props.page} total={props.total}
                onTurn={to => {
                    setPage(to)
                    scrollTo(0, 0)
                }}
            >
                <label class="quiet">
                    Per page
                    <Choice
                        label="Devices per page" value={String(pageSize())} options={pageSizes.map(size => ({ value: String(size), label: String(size) }))}
                        onChange={size => { changeView({ pageSize: Number(size) }) }}
                    />
                </label>
            </Pager>
        </Show>
    )
}

const EXAMPLE_MAC = "00:11:22:AA:BB:CC"

function AddDialog(props: { onClose(): void }): JSX.Element {
    const [mac, setMac] = createSignal("")
    const [name, setName] = createSignal("")
    const add = async (): Promise<void> => {
        const device = await post<Device>("/api/devices", { mac: mac(), name: name() })
        await refresh("devices")
        navigate(devicePage(device.id))
    }
    const typeMac = (event: InputEvent & { currentTarget: HTMLInputElement }): void => {
        const field = event.currentTarget
        const typed = field.value
        const next = typedMac(typed, field.selectionStart ?? field.value.length)
        // The Delete key before a colon only took that, which is back: go past it, or the key would be stuck there
        const stuck = event.inputType === "deleteContentForward" && next.text === mac()
        setMac(next.text)
        if (typed !== next.text) {
            field.value = next.text // also if it is what it was before, which changes nothing for Solid
            const cursor = next.cursor + (stuck ? 1 : 0)
            field.setSelectionRange(cursor, cursor)
        }
    }
    return (
        <FormDialog title="Add a device" submit="Add" incomplete={!isWholeMac(mac())} onSubmit={add} onClose={props.onClose}>
            <Field label="MAC address">
                {id => (
                    <div class="mac-field mono">
                        <input id={id} class="mono" required placeholder={EXAMPLE_MAC} autocomplete="off" spellcheck={false} value={mac()} onInput={typeMac} />
                        {/* The browser's placeholder goes with the first digit. This is what is left of it, behind what is typed */}
                        <Show when={mac() !== ""}><span aria-hidden="true"><span>{mac()}</span><span class="rest">{EXAMPLE_MAC.slice(mac().length)}</span></span></Show>
                    </div>
                )}
            </Field>
            <Field label="Name (optional)">
                {id => <input id={id} maxlength="200" autocomplete="off" value={name()} onInput={event => setName(event.currentTarget.value)} />}
            </Field>
            <p class="quiet">If a device already has this MAC address, that one opens, unchanged.</p>
        </FormDialog>
    )
}

export function DeviceList(): JSX.Element {
    const [ticked, setTicked] = createSignal<ReadonlySet<number>>(new Set())
    const [dialog, setDialog] = createSignal<"add" | "merge" | "delete">()
    const labels = (): Labels => ({ deviceTypes: state.deviceTypes, owners: state.owners, rooms: state.rooms })
    const choices = createMemo(() => menuChoices(state.devices, labels()))
    const usable = createMemo(() => usableFilters(filters(), choices()))
    const active = (): number => [query().trim(), usable().deviceType, usable().owner, usable().room, usable().target].filter(one => one.length > 0).length
    const found = createMemo(() => search(state.devices, query(), usable()))
    const shown = createMemo(() => sortDevices(narrow(found(), usable()), sort(), labels()))
    const current = createMemo(() => pageOf(shown(), page(), pageSize()))
    // Only those that the filters show, so that nothing they hide is ever deleted. They can be on several pages, to merge two that are far apart
    const selected = createMemo(() => shown().filter(device => ticked().has(device.id)))

    let lastTicked: number | undefined
    // range: also every row from the one before it, if that is still on this page
    const tick = (id: number, on: boolean, range: boolean): void => {
        const here = current().items.map(device => device.id)
        const [from, to] = [here.findIndex(one => one === lastTicked), here.indexOf(id)]
        const ids = range && from >= 0 ? here.slice(Math.min(from, to), Math.max(from, to) + 1) : [id]
        lastTicked = id
        setTicked(on ? new Set([...ticked(), ...ids]) : new Set([...ticked()].filter(one => !ids.includes(one))))
    }
    // Not by the only choice, which has no menu to take it back, and that every device has anyway
    const filterBy = (menu: Menu, id: number): void => {
        if (choices()[menu].length > 0) {
            changeView({ filters: { [menu]: [String(id)] } })
        }
    }
    let tableBox: HTMLDivElement | undefined
    pinHeader(() => tableBox)
    let tickAll: HTMLInputElement | undefined
    const tickedHere = (): number => current().items.filter(device => ticked().has(device.id)).length
    const elsewhere = (): number => selected().length - tickedHere()
    const allTicked = (): boolean => tickedHere() > 0 && tickedHere() === current().items.length
    const tickPage = (on: boolean): void => {
        const here = current().items.map(device => device.id)
        setTicked(on ? new Set([...ticked(), ...here]) : new Set([...ticked()].filter(id => !here.includes(id))))
    }
    createEffect(() => {
        if (tickAll) {
            tickAll.indeterminate = tickedHere() > 0 && !allTicked()
        }
    })
    createEffect(() => {
        visits() // a link to the list has none of it
        describePage(currentAddress())
    })
    const close = (): void => {
        setDialog(undefined)
    }
    const clear = (): void => {
        lastTicked = undefined
        setTicked(new Set<number>())
    }
    // Not the Escape that closes a dialog or menu (the user menu's is prevented), or empties the search
    const onEscape = (event: KeyboardEvent): void => {
        const target = event.target as Element
        if (event.key !== "Escape" || event.defaultPrevented || target.matches("input[type=search]") || hasOverlay()) {
            return
        }
        clear()
        // Or the box that was clicked gets the keyboard's ring, and still looks selected
        if (target instanceof HTMLElement && target.matches(".tick input")) {
            target.blur()
        }
    }
    document.addEventListener("keydown", onEscape)
    onCleanup(() => { document.removeEventListener("keydown", onEscape) })
    return (
        <>
            <h1 class="hidden">Devices</h1>
            <Tiles devices={found()} />
            <Controls active={active()} choices={choices()} onAdd={() => setDialog("add")} />
            <div ref={tableBox} class="panel table">
                <table style={{ "grid-template-columns": tracks(shownColumns(), columns()) }}>
                    <thead>
                        <tr>
                            <th class="tick">
                                <Show when={mayEdit()}>
                                    <label>
                                        <input
                                            ref={tickAll} type="checkbox" aria-label="Select all on this page" checked={allTicked()}
                                            onChange={event => { tickPage(event.currentTarget.checked) }}
                                        />
                                    </label>
                                </Show>
                            </th>
                            <ColumnHeaders />
                            <th class="columns-cell"><ColumnMenu /></th>
                        </tr>
                    </thead>
                    <tbody>
                        <For each={current().items}>
                            {device => <Row device={device} ticked={ticked().has(device.id)} onTick={(on, range) => { tick(device.id, on, range) }} onFilter={filterBy} />}
                        </For>
                    </tbody>
                    <SizingRow />
                </table>
                <Show when={shown().length === 0}>
                    <p class="empty quiet">{state.devices.length === 0 ? "No devices yet. They appear here when a scan finds them." : "No matches"}</p>
                </Show>
            </div>
            <ListPager page={current()} total={shown().length} />
            <Show when={selected().length > 0}>
                <div class="panel selection" role="group" aria-label="Selected devices">
                    <span>{selected().length} selected<Show when={elsewhere() > 0}>, {elsewhere()} on other pages</Show></span>
                    <button type="button" disabled={selected().length < 2} onClick={() => setDialog("merge")}>Merge</button>
                    <button type="button" class="danger" onClick={() => setDialog("delete")}>Delete</button>
                    <button type="button" class="plain" onClick={clear}>Clear</button>
                </div>
            </Show>
            <Show when={dialog() === "add"}><AddDialog onClose={close} /></Show>
            <Show when={dialog() === "merge"}><MergeDialog devices={selected()} onDone={clear} onClose={close} /></Show>
            <Show when={dialog() === "delete"}><DeleteDialog devices={selected()} onDone={clear} onClose={close} /></Show>
        </>
    )
}
