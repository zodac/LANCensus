import { createEffect, createMemo, createSignal, For, on, onCleanup, Show, untrack, type JSX } from "solid-js"
import { change, changedFields, get, post, scanPorts, type Device, type Label, type Mac, type Uptime } from "../api"
import { deviceTypeOf, displayName, dnsNameOf, hasSeveralAddresses, labelOptions, mainMac, ownerOf, roomOf, scannedDnsName, scannedVendors, unnamedText, vendorsOf } from "../devices"
import { count, exact, lasting, macText, messageOf } from "../format"
import { Icon } from "../icons"
import { AddressLink, Ago, DeviceTypeIcon, FormDialog, LabelPill, NamedAddress, NewBadge, Problem, StatusPill } from "../parts"
import { Link, navigate } from "../router"
import { act, mayEdit, refresh, state } from "../state"
import { percentText } from "../uptime"
import { Pick } from "./pick"
import { UptimePanel } from "./uptime"

// What is being typed. A refresh doesn't touch it.
interface Draft {
    name: string
    deviceType: string
    owner: string
    room: string
    vendorName: string
    dnsName: string
    notes: string
    known: boolean
    muted: boolean
}

function draftOf(device: Device): Draft {
    const { name, vendorName, dnsName, notes, known, muted } = device
    return {
        name, vendorName, dnsName, notes, known, muted,
        deviceType: String(device.deviceTypeId ?? ""), owner: String(device.ownerId ?? ""), room: String(device.roomId ?? ""),
    }
}

function bodyOf(draft: Draft): object {
    const labelId = (value: string): number | null => value === "" ? null : Number(value)
    const { name, vendorName, dnsName, notes, known, muted } = draft
    return {
        name, vendorName, dnsName: dnsName.trim(), notes, known, muted, deviceTypeId: labelId(draft.deviceType), ownerId: labelId(draft.owner), roomId: labelId(draft.room),
    }
}

// before: as it was when the editing began
async function saveDraft(id: number, before: Draft, draft: Draft): Promise<void> {
    const changed = changedFields(bodyOf(before), bodyOf(draft))
    if (Object.keys(changed).length > 0) {
        await change("PATCH", `/api/devices/${String(id)}`, changed)
        await refresh("devices")
    }
}

// The header's form also has the notes, which are in a panel of their own.
const FORM = "device-form"

interface FieldsProps {
    draft: Draft
    onChange(changed: Partial<Draft>): void
}

// Text that is typed where it is shown. The same text, invisible, takes the place that it has without editing, so that nothing around it moves.
function InPlace(props: { label: string, value: string, placeholder: string, small?: boolean, onInput(value: string): void }): JSX.Element {
    return (
        <span class="in-place" classList={{ small: props.small === true }}>
            <span aria-hidden="true">{props.value === "" ? props.placeholder : props.value}</span>
            <input
                data-cut form={FORM} aria-label={props.label} placeholder={props.placeholder} maxlength="200" autocomplete="off"
                value={props.value} onInput={event => { props.onInput(event.currentTarget.value) }}
            />
        </span>
    )
}

// The first is there without editing too, but only as a text or the badge that confirms a new device.
function KnownSwitch(props: FieldsProps): JSX.Element {
    return (
        <button
            type="button" class={`pill ${props.draft.known ? "known" : "new"}`} data-tip={props.draft.known ? "Mark as new again" : "Mark as no longer new"}
            onClick={() => { props.onChange({ known: !props.draft.known }) }}
        >
            {props.draft.known ? "Known" : "New"}
        </button>
    )
}

function NotificationsSwitch(props: FieldsProps): JSX.Element {
    return (
        <Show when={state.status?.notifications}>
            <button
                type="button" class={`pill ${props.draft.muted ? "muted" : "notified"}`} aria-pressed={!props.draft.muted}
                data-tip={props.draft.muted ? "Off for this device" : "On for this device"} onClick={() => { props.onChange({ muted: !props.draft.muted }) }}
            >
                <Icon name={props.draft.muted ? "bell-off" : "bell"} />Notifications
            </button>
        </Show>
    )
}

// A label that opens a list of the others when it is clicked, or a dashed one in its place if there is none.
function LabelChoice(props: { title: string, value: string, labels: Label[], onChange(value: string): void }): JSX.Element {
    const chosen = createMemo(() => props.labels.find(label => String(label.id) === props.value))
    const none = (): string => `No ${props.title.toLowerCase()}`
    return (
        <Pick
            class="label-choice" label={props.title} text={chosen()?.name ?? none()} tip={chosen() ? `${props.title}: ${chosen()?.name ?? ""}` : props.title}
            options={[{ value: "", label: none() }, ...labelOptions(props.labels)]} chosen={props.value === "" ? [] : [props.value]} onPick={props.onChange}
        >
            <Show when={chosen()} fallback={<span class="pill label unset">{props.title}</span>}>{found => <LabelPill label={found()} />}</Show>
        </Pick>
    )
}

// Those that the device has come first, where they were without editing, so that the missing ones move nothing.
function LabelChoices(props: FieldsProps): JSX.Element {
    const all = [
        { key: "deviceType", title: "Device type", labels: (): Label[] => state.deviceTypes },
        { key: "owner", title: "Owner", labels: (): Label[] => state.owners },
        { key: "room", title: "Room", labels: (): Label[] => state.rooms },
    ] as const
    const before = untrack(() => props.draft)
    const ordered = [...all.filter(({ key }) => before[key] !== ""), ...all.filter(({ key }) => before[key] === "")]
    return (
        <For each={ordered}>
            {({ key, title, labels }) => <LabelChoice title={title} value={props.draft[key]} labels={labels()} onChange={value => { props.onChange({ [key]: value }) }} />}
        </For>
    )
}

// The DNS name and the IP. While editing, the DNS name is typed where it was, or beside the label if there was none, so that the box gets no higher.
function AddressFact(props: { device: Device, draft: Draft | undefined, onChange(changed: Partial<Draft>): void }): JSX.Element {
    const ip = (small: boolean): JSX.Element => (
        <Show when={props.device.ip !== ""} fallback={<span>None yet</span>}><AddressLink ip={props.device.ip} class={small ? "small" : ""} /></Show>
    )
    const field = (draft: Draft, small: boolean): JSX.Element => (
        <InPlace
            label="DNS name" value={draft.dnsName} placeholder={scannedDnsName(props.device) || "Add a DNS name"} small={small}
            onInput={dnsName => { props.onChange({ dnsName }) }}
        />
    )
    // Only as it was at first, so that the field stays where it is while somebody types
    const editing = createMemo(() => props.draft !== undefined)
    const named = createMemo(on(editing, () => dnsNameOf(props.device) !== ""))
    return (
        <div>
            <dt class="address-label"><span>IP address</span><Show when={!named() && props.draft}>{draft => field(draft(), true)}</Show></dt>
            <dd class="address-lines">
                <Show when={named() && props.draft} fallback={<Show when={!editing() && dnsNameOf(props.device) !== ""} fallback={ip(false)}><NamedAddress ip={props.device.ip} name={dnsNameOf(props.device)} /></Show>}>
                    {draft => <>{field(draft(), false)}<Show when={props.device.ip !== ""}>{ip(true)}</Show></>}
                </Show>
            </dd>
        </div>
    )
}

// The vendor that somebody typed, with the scanned one small below it. What is below only changes once it is saved, so that typing moves nothing.
function VendorFact(props: { device: Device, draft: Draft | undefined, onChange(changed: Partial<Draft>): void }): JSX.Element {
    const typed = (): string => props.device.vendorName.trim()
    const scanned = createMemo(() => scannedVendors(props.device))
    const below = (): string => typed() === "" ? "" : scanned().filter(vendor => vendor !== typed()).join(", ")
    return (
        <div>
            <dt>Vendor</dt>
            <Show when={props.draft} fallback={<For each={vendorsOf(props.device)} fallback={<dd>Unknown</dd>}>{vendor => <dd>{vendor}</dd>}</For>}>
                {draft => (
                    <>
                        <dd><InPlace label="Vendor" value={draft().vendorName} placeholder={scanned()[0] ?? "Unknown"} onInput={vendorName => { props.onChange({ vendorName }) }} /></dd>
                        <Show when={typed() === ""}><For each={scanned().slice(1)}>{vendor => <dd class="quiet">{vendor}</dd>}</For></Show>
                    </>
                )}
            </Show>
            <Show when={below() !== ""}><dd class="scanned" data-tip="Found by the scan">{below()}</dd></Show>
        </div>
    )
}

interface HeaderProps {
    device: Device
    uptime: Uptime | undefined
    draft: Draft | undefined
    onDraft(draft: Draft | undefined): void
}

function Header(props: HeaderProps): JSX.Element {
    const deviceType = createMemo(() => props.draft
        ? state.deviceTypes.find(one => String(one.id) === props.draft?.deviceType)
        : deviceTypeOf(props.device, state.deviceTypes))
    const [deleting, setDeleting] = createSignal(false)
    const [busy, setBusy] = createSignal(false)
    const [problem, setProblem] = createSignal("")
    const type = (changed: Partial<Draft>): void => {
        if (props.draft) {
            props.onDraft({ ...props.draft, ...changed })
        }
    }
    let before: Draft | undefined
    let form: HTMLFormElement | undefined
    let editButton: HTMLButtonElement | undefined
    let deleteButton: HTMLButtonElement | undefined
    let cancelDelete: HTMLButtonElement | undefined

    const markKnown = (): void => {
        const path = `/api/devices/${String(props.device.id)}`
        void act(() => change("PATCH", path, { known: true }), "devices")
    }
    // Each button takes the place of another, so the focus has to be moved along
    const edit = (): void => {
        before = draftOf(props.device)
        props.onDraft(before)
        form?.focus({ preventScroll: true }) // not a field, which would open a phone's keyboard
    }
    const stopEditing = (): void => {
        setProblem("")
        props.onDraft(undefined)
        editButton?.focus()
    }
    const askToDelete = (asking: boolean): void => {
        setProblem("")
        setDeleting(asking)
        const next = asking ? cancelDelete : deleteButton
        next?.focus()
    }
    const save = async (event: SubmitEvent): Promise<void> => {
        event.preventDefault()
        if (!before || !props.draft || busy()) {
            return
        }
        setBusy(true)
        setProblem("")
        try {
            await saveDraft(props.device.id, before, props.draft)
            stopEditing()
        } catch (error) {
            setProblem(messageOf(error))
        }
        setBusy(false)
    }
    const remove = async (): Promise<void> => {
        setBusy(true)
        setProblem("")
        try {
            await change("DELETE", `/api/devices/${String(props.device.id)}`)
            navigate("/")
        } catch (error) {
            setProblem(messageOf(error))
        }
        setBusy(false)
        await refresh("devices")
    }
    return (
        <section class="panel">
            <form ref={form} id={FORM} tabindex="-1" class="device-header" onSubmit={event => void save(event)}>
                <DeviceTypeIcon deviceType={deviceType()} />
                <div class="grow">
                    <div class="name-line">
                        <h1 classList={{ hidden: props.draft !== undefined }}>{displayName(props.device)}</h1>
                        <Show when={props.draft}>{draft => <InPlace label="Name" value={draft().name} placeholder={unnamedText(props.device)} onInput={name => { type({ name }) }} />}</Show>
                        <StatusPill status={props.device.status} />
                        <Show
                            when={props.draft} fallback={(
                                <>
                                    <Show when={!props.device.known} fallback={<span class="pill known">Known</span>}>
                                        <NewBadge label="New: mark as no longer new" onClick={markKnown} />
                                    </Show>
                                    <Show when={deviceType()}>{found => <LabelPill label={found()} title="Device type" />}</Show>
                                    <Show when={ownerOf(props.device, state.owners)}>{found => <LabelPill label={found()} title="Owner" />}</Show>
                                    <Show when={roomOf(props.device, state.rooms)}>{found => <LabelPill label={found()} title="Room" />}</Show>
                                </>
                            )}
                        >
                            {draft => (
                                <>
                                    <KnownSwitch draft={draft()} onChange={type} />
                                    <LabelChoices draft={draft()} onChange={type} />
                                    <NotificationsSwitch draft={draft()} onChange={type} />
                                </>
                            )}
                        </Show>
                    </div>
                </div>
                <Show when={mayEdit()}>
                    <div class="device-buttons">
                        <Show when={props.draft === undefined && !deleting()}>
                            <button ref={editButton} type="button" onClick={edit}>Edit</button>
                            <button ref={deleteButton} type="button" class="danger" onClick={() => { askToDelete(true) }}>Delete</button>
                        </Show>
                        <Show when={props.draft}>
                            <button type="submit" class="main" disabled={busy()}>Save</button>
                            <button type="button" disabled={busy()} onClick={stopEditing}>Cancel</button>
                        </Show>
                        {/* Cancel is exactly where Delete was, so that a double click deletes nothing */}
                        <Show when={deleting()}>
                            <button type="button" class="danger" data-tip="Its details and history are lost" disabled={busy()} onClick={() => void remove()}>Confirm</button>
                            <button ref={cancelDelete} type="button" disabled={busy()} onClick={() => { askToDelete(false) }}>Cancel</button>
                        </Show>
                    </div>
                </Show>
            </form>
            <Problem text={problem()} />
            <dl class="facts">
                <AddressFact device={props.device} draft={props.draft} onChange={type} />
                <div>
                    <dt>MAC address</dt>
                    <dd class="mono">{macText(mainMac(props.device)?.mac)}<Show when={props.device.macs.length > 1}> +{props.device.macs.length - 1}</Show></dd>
                </div>
                <VendorFact device={props.device} draft={props.draft} onChange={type} />
                <Show when={props.device.onlineSince} fallback={<div><dt>Last seen</dt><dd><Ago time={props.device.lastSeen} /></dd></div>}>
                    {since => <div><dt>Online for</dt><dd class="text-online"><time datetime={since()} data-tip={`Since ${exact(since())}`}>{lasting(since(), state.now)}</time></dd></div>}
                </Show>
                <div>
                    <dt>Uptime, 30 days</dt>
                    <dd>{props.uptime ? percentText(props.uptime.percentages.find(one => one.days === 30)?.percent) : "…"}</dd>
                </div>
            </dl>
        </section>
    )
}

function Addresses(props: { device: Device, editing: boolean, onSplit(mac: Mac): void }): JSX.Element {
    return (
        <section class="panel">
            <h2>Addresses</h2>
            <For each={props.device.macs}>
                {mac => (
                    <div class="address">
                        <div class="split">
                            <span class="name-line"><b class="mono">{macText(mac.mac)}</b><StatusPill status={mac.status} /></span>
                            <Show when={mayEdit() && props.device.macs.length > 1}>
                                <button type="button" disabled={props.editing} aria-label={`Split off ${macText(mac.mac)}`} onClick={() => { props.onSplit(mac) }}>Split</button>
                            </Show>
                        </div>
                        <dl class="details">
                            <For each={mac.addresses} fallback={<div><dt>IP address</dt><dd>None yet</dd></div>}>
                                {address => <div><dt>{address.target}</dt><dd><AddressLink ip={address.ip} /></dd></div>}
                            </For>
                            <Show when={mac.dnsName}><div><dt>DNS name</dt><dd>{mac.dnsName}</dd></div></Show>
                            <div><dt>First seen</dt><dd>{exact(mac.firstSeen)}</dd></div>
                            <div><dt>Last seen</dt><dd>{exact(mac.lastSeen)}</dd></div>
                        </dl>
                    </div>
                )}
            </For>
        </section>
    )
}

function Wake(props: { device: Device }): JSX.Element {
    const [busy, setBusy] = createSignal(false)
    const [sent, setSent] = createSignal(false)
    const [problem, setProblem] = createSignal("")
    const wake = async (): Promise<void> => {
        setBusy(true)
        setSent(false)
        setProblem("")
        try {
            await change("POST", `/api/devices/${String(props.device.id)}/wake`)
            setSent(true)
        } catch (error) {
            setProblem(messageOf(error))
        }
        setBusy(false)
    }
    return (
        <div>
            <h3>Wake on LAN</h3>
            <div class="tool">
                <button type="button" disabled={busy()} onClick={() => void wake()}>Wake up</button>
                <span class="quiet" role="status">{sent() ? "Sent. A device that supports it takes a moment to start." : ""}</span>
                <Problem text={problem()} />
            </div>
        </div>
    )
}

function PortScan(props: { device: Device }): JSX.Element {
    const [from, setFrom] = createSignal(1)
    const [to, setTo] = createSignal(1024)
    const [ports, setPorts] = createSignal<number[]>([])
    const [message, setMessage] = createSignal("")
    const [problem, setProblem] = createSignal("")
    const [running, setRunning] = createSignal<AbortController>()
    onCleanup(() => running()?.abort())

    const scan = async (): Promise<void> => {
        const controller = new AbortController()
        const range = { from: from(), to: to() }
        setRunning(controller)
        setPorts([])
        setProblem("")
        setMessage(`Scanning ports ${String(range.from)} to ${String(range.to)}…`)
        try {
            const finished = await scanPorts(props.device.id, range, controller.signal, port => setPorts(all => [...all, port].sort((a, b) => a - b)))
            setMessage(finished ? `Finished: ${count(ports().length, "open port")}.` : "")
            setProblem(finished ? "" : "The scan was cut off, so ports may be missing")
        } catch (error) {
            setMessage(controller.signal.aborted ? "Stopped." : "")
            setProblem(controller.signal.aborted ? "" : messageOf(error))
        }
        setRunning(undefined)
    }
    const submit = (event: SubmitEvent): void => {
        event.preventDefault()
        if (running()) {
            running()?.abort()
        } else {
            void scan()
        }
    }
    return (
        <div>
            <h3>Port Scan</h3>
            <form class="tool" onSubmit={submit}>
                <label>Ports <input type="number" min="1" max="65535" required value={from()} onInput={event => setFrom(event.currentTarget.valueAsNumber)} aria-label="First port" /></label>
                <label>to <input type="number" min={from() || 1} max="65535" required value={to()} onInput={event => setTo(event.currentTarget.valueAsNumber)} aria-label="Last port" /></label>
                <button type="submit" class="main" disabled={props.device.ip === ""}>{running() ? "Stop" : "Scan ports"}</button>
                <span class="quiet" role="status">{props.device.ip === "" ? "Its address isn't known yet." : message()}</span>
                <Problem text={problem()} />
                <Show when={ports().length > 0}>
                    <ul class="ports"><For each={ports()}>{port => <li><AddressLink ip={props.device.ip} port={port} /></li>}</For></ul>
                </Show>
            </form>
        </div>
    )
}

function SplitDialog(props: { device: Device, mac: Mac, onClose(): void }): JSX.Element {
    const split = async (): Promise<void> => {
        const created = await post<Device>(`/api/devices/${String(props.device.id)}/split`, { mac: props.mac.mac })
        await refresh("devices")
        navigate(`/devices/${String(created.id)}`)
    }
    return (
        <FormDialog title="Split off a MAC address?" submit="Split" onSubmit={split} onClose={props.onClose}>
            <p><b class="mono">{macText(props.mac.mac)}</b> becomes a device of its own, with its own history. The rest of {displayName(props.device)} stays as it is.</p>
        </FormDialog>
    )
}

export function DevicePage(props: { id: number }): JSX.Element {
    const device = createMemo(() => state.devices.find(one => one.id === props.id))
    const [draft, setDraft] = createSignal<Draft>()
    const [splitting, setSplitting] = createSignal<Mac>()
    const [uptime, setUptime] = createSignal<{ id: number, value: Uptime }>()
    const uptimeOf = (id: number): Uptime | undefined => uptime()?.id === id ? uptime()?.value : undefined
    // With each refresh of the list, which has no uptime. That one also reports when the server can't be reached
    const refreshed = (): { id: number | undefined, at: Date } => ({ id: device()?.id, at: state.devicesAt })
    createEffect(on(refreshed, ({ id }) => {
        if (id !== undefined) {
            get<{ uptime: Uptime }>(`/api/devices/${String(id)}`).then(found => setUptime({ id, value: found.uptime }), () => undefined)
        }
    }))
    return (
        <Show when={device()} fallback={<p>This device doesn't exist any more. <Link to="/">Go to the devices</Link></p>}>
            {found => (
                <div class="device-page">
                    <Header device={found()} uptime={uptimeOf(found().id)} draft={draft()} onDraft={setDraft} />
                    <UptimePanel uptime={uptimeOf(found().id)} />
                    <Show when={hasSeveralAddresses(found())}>
                        <Addresses device={found()} editing={draft() !== undefined} onSplit={setSplitting} />
                    </Show>
                    <Show when={mayEdit()}>
                        <section class="panel network-tools">
                            <h2>Network Tools</h2>
                            <div class="tools">
                                <Wake device={found()} />
                                <PortScan device={found()} />
                            </div>
                        </section>
                    </Show>
                    <Show when={draft() !== undefined || found().notes.trim() !== ""}>
                        <section class="panel">
                            <h2>Notes</h2>
                            <Show when={draft()} fallback={<p class="notes">{found().notes}</p>}>
                                {typed => (
                                    <textarea
                                        form={FORM} class="notes" aria-label="Notes" rows="6" maxlength="10000"
                                        value={typed().notes} onInput={event => setDraft({ ...typed(), notes: event.currentTarget.value })}
                                    />
                                )}
                            </Show>
                        </section>
                    </Show>
                    <Show when={splitting()}>{mac => <SplitDialog device={found()} mac={mac()} onClose={() => setSplitting(undefined)} />}</Show>
                </div>
            )}
        </Show>
    )
}
