import { createEffect, createMemo, createSignal, For, on, onCleanup, Show, type JSX } from "solid-js"
import { change, get, post, scanPorts, type Device, type Label, type Mac, type Uptime } from "../api"
import { deviceTypeOf, displayName, hasSeveralAddresses, labelOptions, linkedDnsName, mainMac, ownerOf, roomOf, scannedDnsName, scannedVendors, unnamedText, vendorsOf } from "../devices"
import { count, exact, lasting, macText, messageOf } from "../format"
import { Icon } from "../icons"
import { AddressLink, Ago, createAction, DeviceTypeIcon, FormDialog, LabelPill, NamedAddress, Problem, StatusPill, type Action } from "../parts"
import { Link, navigate } from "../router"
import { mayEdit, refresh, state } from "../state"
import { percentText } from "../uptime"
import { Pick } from "./pick"
import { createTextField, InPlace, Pencil, type PartProps, type Save } from "./text-field"
import { UptimePanel } from "./uptime"

function KnownSwitch(props: PartProps): JSX.Element {
    const tip = (): string => props.device.known ? "Mark as new again" : "Mark as no longer new"
    return (
        <Show when={mayEdit()} fallback={<span class={`pill ${props.device.known ? "known" : "new"}`}>{props.device.known ? "Known" : "New"}</span>}>
            <button
                type="button" class={`pill ${props.device.known ? "known" : "new"}`} data-tip={tip()} aria-label={`${props.device.known ? "Known" : "New"}: ${tip().toLowerCase()}`}
                onClick={() => void props.save(props.device.id, { known: !props.device.known })}
            >
                {props.device.known ? "Known" : "New"}
            </button>
        </Show>
    )
}

function NotificationsSwitch(props: PartProps): JSX.Element {
    return (
        <Show when={mayEdit() && state.status?.notifications}>
            <button
                type="button" class={`pill ${props.device.muted ? "muted" : "notified"}`} aria-pressed={!props.device.muted}
                data-tip={props.device.muted ? "Off for this device" : "On for this device"} onClick={() => void props.save(props.device.id, { muted: !props.device.muted })}
            >
                <Icon name={props.device.muted ? "bell-off" : "bell"} />Notifications
            </button>
        </Show>
    )
}

// A label that opens a list of the others when it is clicked, or a dashed one in its place if there is none. A viewer only sees a label.
function LabelChoice(props: { title: string, chosen: Label | undefined, labels: Label[], onChange(id: number | null): void }): JSX.Element {
    const none = (): string => `No ${props.title.toLowerCase()}`
    const value = (): string => props.chosen ? String(props.chosen.id) : ""
    const choose = (chosen: string): void => {
        if (chosen !== value()) {
            props.onChange(chosen === "" ? null : Number(chosen))
        }
    }
    return (
        <Show when={mayEdit()} fallback={<Show when={props.chosen}>{found => <LabelPill label={found()} title={props.title} />}</Show>}>
            <Pick
                class="label-choice" label={props.title} text={props.chosen?.name ?? none()} tip={props.chosen ? `${props.title}: ${props.chosen.name}` : props.title}
                options={[{ value: "", label: none() }, ...labelOptions(props.labels)]} chosen={props.chosen ? [value()] : []} onPick={choose}
            >
                <Show when={props.chosen} fallback={<span class="pill label unset">{props.title}</span>}>{found => <LabelPill label={found()} />}</Show>
            </Pick>
        </Show>
    )
}

function LabelChoices(props: PartProps): JSX.Element {
    const choose = (key: string) => (id: number | null): void => void props.save(props.device.id, { [key]: id })
    return (
        <>
            <LabelChoice title="Device type" chosen={deviceTypeOf(props.device, state.deviceTypes)} labels={state.deviceTypes} onChange={choose("deviceTypeId")} />
            <LabelChoice title="Owner" chosen={ownerOf(props.device, state.owners)} labels={state.owners} onChange={choose("ownerId")} />
            <LabelChoice title="Room" chosen={roomOf(props.device, state.rooms)} labels={state.rooms} onChange={choose("roomId")} />
        </>
    )
}

// The DNS name and the IP. The DNS name is typed where it was, or beside the box's label if there was none, so that the box gets no higher.
function AddressFact(props: PartProps): JSX.Element {
    const field = createTextField(props, "dnsName")
    const ip = (small: boolean): JSX.Element => (
        <Show when={props.device.ip !== ""} fallback={<span>None yet</span>}><AddressLink ip={props.device.ip} class={small ? "small" : ""} /></Show>
    )
    const typed = (small: boolean): JSX.Element => <InPlace label="DNS name" field={field} placeholder={scannedDnsName(props.device) || "Add a DNS name"} small={small} />
    // Only as it was at first, so that the field stays where it is while somebody types
    const editing = createMemo(() => field.editing())
    const named = createMemo(on(editing, () => linkedDnsName(props.device) !== ""))
    return (
        <div>
            <dt class="address-label">
                <span>IP address</span>
                <Show when={!editing()} fallback={<Show when={!named()}>{typed(true)}</Show>}><Pencil label="Edit DNS name" field={field} /></Show>
            </dt>
            <dd class="address-lines">
                <Show when={editing()} fallback={<Show when={linkedDnsName(props.device) !== ""} fallback={ip(false)}><NamedAddress ip={props.device.ip} name={linkedDnsName(props.device)} /></Show>}>
                    <Show when={named()} fallback={ip(false)}>{typed(false)}<Show when={props.device.ip !== ""}>{ip(true)}</Show></Show>
                </Show>
            </dd>
        </div>
    )
}

// The vendor that somebody typed, with the scanned one small below it. What is below only changes once it is saved, so that typing moves nothing.
function VendorFact(props: PartProps): JSX.Element {
    const field = createTextField(props, "vendorName")
    const typed = (): string => props.device.vendorName.trim()
    const scanned = createMemo(() => scannedVendors(props.device))
    const below = (): string => typed() === "" ? "" : scanned().filter(vendor => vendor !== typed()).join(", ")
    const line = (text: string): JSX.Element => <dd><span classList={{ editable: mayEdit() }} onClick={() => { field.clicked() }}>{text}</span></dd>
    return (
        <div>
            <dt class="with-pencil">Vendor<Show when={!field.editing()}><Pencil label="Edit vendor" field={field} /></Show></dt>
            <Show when={field.editing()} fallback={<For each={vendorsOf(props.device)} fallback={line("Unknown")}>{line}</For>}>
                <dd><InPlace label="Vendor" field={field} placeholder={scanned()[0] ?? "Unknown"} /></dd>
                <Show when={typed() === ""}><For each={scanned().slice(1)}>{vendor => <dd class="quiet">{vendor}</dd>}</For></Show>
            </Show>
            <Show when={below() !== ""}><dd class="scanned" data-tip="Found by the scan">{below()}</dd></Show>
        </div>
    )
}

function NameTitle(props: PartProps): JSX.Element {
    const field = createTextField(props, "name")
    return (
        <div class="title">
            <h1 classList={{ hidden: field.editing(), editable: mayEdit() }} onClick={() => { field.clicked() }}>{displayName(props.device)}</h1>
            <Show when={field.editing()}><InPlace label="Name" field={field} placeholder={unnamedText(props.device)} /></Show>
            {/* It keeps its place while editing, so that nothing after it moves */}
            <Pencil label="Edit name" field={field} hidden={field.editing()} />
        </div>
    )
}

function Notes(props: PartProps): JSX.Element {
    const field = createTextField(props, "notes")
    const empty = (): boolean => props.device.notes.trim() === ""
    return (
        <Show when={mayEdit() || !empty()}>
            <section class="panel">
                <div class="with-pencil">
                    <h2>Notes</h2>
                    <Show when={!field.editing()}><Pencil label="Edit notes" field={field} /></Show>
                </div>
                <div class="notes">
                    <Show when={field.editing()} fallback={<span classList={{ editable: mayEdit(), quiet: empty() }} onClick={() => { field.clicked() }}>{empty() ? "Add notes" : props.device.notes}</span>}>
                        <InPlace label="Notes" field={field} placeholder="Add notes" lines />
                    </Show>
                </div>
            </section>
        </Show>
    )
}

interface HeaderProps extends PartProps {
    uptime: Uptime | undefined
    saving: Action
}

function Header(props: HeaderProps): JSX.Element {
    const [deleting, setDeleting] = createSignal(false)
    const [busy, setBusy] = createSignal(false)
    const [problem, setProblem] = createSignal("")
    let deleteButton: HTMLButtonElement | undefined
    let cancelDelete: HTMLButtonElement | undefined

    // Its outcome takes the place of Confirm
    const save: Save = async (id, changed) => {
        setDeleting(false)
        setProblem("")
        return await props.save(id, changed)
    }
    // Each button takes the place of another, so the focus has to be moved along
    const askToDelete = (asking: boolean): void => {
        setProblem("")
        setDeleting(asking)
        const next = asking ? cancelDelete : deleteButton
        next?.focus()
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
            <div class="device-header">
                <DeviceTypeIcon deviceType={deviceTypeOf(props.device, state.deviceTypes)} />
                <div class="grow">
                    <div class="name-line">
                        <NameTitle device={props.device} save={save} />
                        <StatusPill status={props.device.status} />
                        <KnownSwitch device={props.device} save={save} />
                        <LabelChoices device={props.device} save={save} />
                        <NotificationsSwitch device={props.device} save={save} />
                    </div>
                </div>
                <Show when={mayEdit()}>
                    <div class="device-buttons">
                        {/* Cancel covers all of Delete, so that a double click deletes nothing */}
                        <Show
                            when={deleting()} fallback={(
                                <>
                                    <span class="saved"><props.saving.Success /></span>
                                    <button ref={deleteButton} type="button" class="danger delete" aria-label="Delete" data-tip="Delete" onClick={() => { askToDelete(true) }}><Icon name="trash-2" /></button>
                                </>
                            )}
                        >
                            <button type="button" class="danger" data-tip="Its details and history are lost" disabled={busy()} onClick={() => void remove()}>Confirm</button>
                            <button ref={cancelDelete} type="button" disabled={busy()} onClick={() => { askToDelete(false) }}>Cancel</button>
                        </Show>
                    </div>
                </Show>
            </div>
            <Problem text={problem()} />
            <props.saving.Failure />
            <dl class="facts">
                <AddressFact device={props.device} save={save} />
                <div>
                    <dt>MAC address</dt>
                    <dd class="mono">{macText(mainMac(props.device)?.mac)}<Show when={props.device.macs.length > 1}> +{props.device.macs.length - 1}</Show></dd>
                </div>
                <VendorFact device={props.device} save={save} />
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

function Addresses(props: { device: Device, onSplit(mac: Mac): void }): JSX.Element {
    return (
        <section class="panel">
            <h2>Addresses</h2>
            <For each={props.device.macs}>
                {mac => (
                    <div class="address">
                        <div class="split">
                            <span class="name-line"><b class="mono">{macText(mac.mac)}</b><StatusPill status={mac.status} /></span>
                            <Show when={mayEdit() && props.device.macs.length > 1}>
                                <button type="button" aria-label={`Split off ${macText(mac.mac)}`} onClick={() => { props.onSplit(mac) }}>Split</button>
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
                    {/* As one line of text, so that it can be copied as such */}
                    <div class="ports"><For each={ports()}>{(port, index) => <>{index() > 0 ? ", " : ""}<AddressLink ip={props.device.ip} port={port} /></>}</For></div>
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
    const saving = createAction()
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
    const save: Save = async (id, changed) => {
        let saved = false
        await saving.run(async () => {
            await change("PATCH", `/api/devices/${String(id)}`, changed)
            await refresh("devices")
            saved = true
            return "Saved"
        })
        return saved
    }
    return (
        <Show when={device()} fallback={<p>This device doesn't exist any more. <Link to="/">Go to the devices</Link></p>}>
            {found => (
                <div class="device-page">
                    <Header device={found()} uptime={uptimeOf(found().id)} saving={saving} save={save} />
                    <UptimePanel uptime={uptimeOf(found().id)} />
                    <Show when={hasSeveralAddresses(found())}>
                        <Addresses device={found()} onSplit={setSplitting} />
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
                    <Notes device={found()} save={save} />
                    <Show when={splitting()}>{mac => <SplitDialog device={found()} mac={mac()} onClose={() => setSplitting(undefined)} />}</Show>
                </div>
            )}
        </Show>
    )
}
