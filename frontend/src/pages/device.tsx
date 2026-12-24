import { createEffect, createMemo, createSignal, For, on, onCleanup, Show, type JSX } from "solid-js"
import { change, get, post, scanPorts, type Device, type Mac, type Uptime } from "../api"
import { categoryOf, displayName, mainMac, ownerOf, roomOf } from "../devices"
import { count, exact, macText, messageOf } from "../format"
import { Icon } from "../icons"
import { AddressLink, Ago, CategoryIcon, Choice, Field, FormDialog, labelOptions, LabelPill, NewBadge, Problem, StatusPill } from "../parts"
import { Link, navigate } from "../router"
import { act, mayEdit, refresh, state } from "../state"
import { percentText } from "../uptime"
import { DeleteDialog } from "./delete-dialog"
import { UptimePanel } from "./uptime"

function Header(props: { device: Device, uptime: Uptime | undefined, onEdit(): void, onDelete(): void }): JSX.Element {
    const category = createMemo(() => categoryOf(props.device, state.categories))
    const markKnown = (): void => {
        const path = `/api/devices/${String(props.device.id)}`
        void act(() => change("PATCH", path, { known: true }))
    }
    return (
        <section class="panel">
            <div class="device-header">
                <Link to="/" class="back" label="Back to the devices"><Icon name="chevron-left" /></Link>
                <CategoryIcon category={category()} />
                <div class="grow">
                    <div class="name-line">
                        <h1>{displayName(props.device)}</h1>
                        <Show when={category()}>{found => <LabelPill label={found()} title="Category" />}</Show>
                        <Show when={!props.device.known}>
                            <NewBadge label="New: mark as known" onClick={markKnown} />
                        </Show>
                    </div>
                    <div class="name-line quiet">
                        <Show when={ownerOf(props.device, state.owners)}>{found => <LabelPill label={found()} title="Owner" />}</Show>
                        <Show when={roomOf(props.device, state.rooms)}>{found => <LabelPill label={found()} title="Room" />}</Show>
                        <span>{mainMac(props.device)?.vendor}</span>
                    </div>
                </div>
                <StatusPill status={props.device.status} />
                <Show when={mayEdit()}>
                    <button type="button" onClick={() => { props.onEdit() }}>Edit</button>
                    <button type="button" class="danger" onClick={() => { props.onDelete() }}>Delete</button>
                </Show>
            </div>
            <dl class="facts">
                <div><dt>IP address</dt><dd><Show when={props.device.ip !== ""} fallback="None yet"><AddressLink ip={props.device.ip} /></Show></dd></div>
                <div>
                    <dt>MAC address</dt>
                    <dd class="mono">{macText(mainMac(props.device)?.mac)}<Show when={props.device.macs.length > 1}> +{props.device.macs.length - 1}</Show></dd>
                </div>
                <Show when={props.device.onlineSince} fallback={<div><dt>Last seen</dt><dd><Ago time={props.device.lastSeen} /></dd></div>}>
                    {since => <div><dt>Online since</dt><dd class="text-online"><Ago time={since()} /></dd></div>}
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
                            <div><dt>Vendor</dt><dd>{mac.vendor || "Not known"}</dd></div>
                            <div><dt>DNS name</dt><dd>{mac.dnsName || "None"}</dd></div>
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
        <div class="tool">
            <button type="button" disabled={busy()} onClick={() => void wake()}>Wake up</button>
            <span class="quiet" role="status">{sent() ? "Sent. A device that supports it takes a moment to start." : "Sends a Wake-on-LAN packet."}</span>
            <Problem text={problem()} />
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
        <form class="tool" onSubmit={submit}>
            <label>Ports <input type="number" min="1" max="65535" required value={from()} onInput={event => setFrom(event.currentTarget.valueAsNumber)} aria-label="First port" /></label>
            <label>to <input type="number" min={from() || 1} max="65535" required value={to()} onInput={event => setTo(event.currentTarget.valueAsNumber)} aria-label="Last port" /></label>
            <button type="submit" disabled={props.device.ip === ""}>{running() ? "Stop" : "Scan ports"}</button>
            <span class="quiet" role="status">{props.device.ip === "" ? "Its address isn't known yet." : message()}</span>
            <Problem text={problem()} />
            <Show when={ports().length > 0}>
                <ul class="ports"><For each={ports()}>{port => <li><AddressLink ip={props.device.ip} port={port} /></li>}</For></ul>
            </Show>
        </form>
    )
}

// "initial": a refresh while the panel is open must not undo what is being typed.
function EditDialog(props: { initial: Device, onClose(): void }): JSX.Element {
    const [name, setName] = createSignal(props.initial.name)
    const [category, setCategory] = createSignal(String(props.initial.categoryId ?? ""))
    const [owner, setOwner] = createSignal(String(props.initial.ownerId ?? ""))
    const [room, setRoom] = createSignal(String(props.initial.roomId ?? ""))
    const [notes, setNotes] = createSignal(props.initial.notes)
    const [known, setKnown] = createSignal(props.initial.known)
    const [alerts, setAlerts] = createSignal(props.initial.alerts)
    const save = async (): Promise<void> => {
        await change("PATCH", `/api/devices/${String(props.initial.id)}`, {
            name: name(),
            categoryId: category() === "" ? null : Number(category()),
            ownerId: owner() === "" ? null : Number(owner()),
            roomId: room() === "" ? null : Number(room()),
            notes: notes(),
            known: known(),
            alerts: alerts(),
        })
        await refresh()
    }
    return (
        <FormDialog title="Edit device" submit="Save" side onSubmit={save} onClose={props.onClose}>
            <Field label="Name">
                {id => <input id={id} maxlength="200" autocomplete="off" value={name()} onInput={event => setName(event.currentTarget.value)} />}
            </Field>
            <Field label="Category">
                {id => <Choice id={id} label="Category" value={category()} options={[{ value: "", label: "None" }, ...labelOptions(state.categories)]} onChange={setCategory} />}
            </Field>
            <Field label="Owner">
                {id => <Choice id={id} label="Owner" value={owner()} options={[{ value: "", label: "None" }, ...labelOptions(state.owners)]} onChange={setOwner} />}
            </Field>
            <Field label="Room">
                {id => <Choice id={id} label="Room" value={room()} options={[{ value: "", label: "None" }, ...labelOptions(state.rooms)]} onChange={setRoom} />}
            </Field>
            <Field label="Notes">
                {id => <textarea id={id} rows="6" maxlength="10000" value={notes()} onInput={event => setNotes(event.currentTarget.value)} />}
            </Field>
            <label class="option"><input type="checkbox" checked={known()} onChange={event => setKnown(event.currentTarget.checked)} />Known</label>
            <label class="option"><input type="checkbox" checked={alerts()} onChange={event => setAlerts(event.currentTarget.checked)} />Notify when it goes offline or returns</label>
            <Show when={alerts() && state.status?.notifications === false}>
                <p class="quiet">Notifications are off, as APPRISE_URL isn't set.</p>
            </Show>
        </FormDialog>
    )
}

function SplitDialog(props: { device: Device, mac: Mac, onClose(): void }): JSX.Element {
    const split = async (): Promise<void> => {
        const created = await post<Device>(`/api/devices/${String(props.device.id)}/split`, { mac: props.mac.mac })
        await refresh()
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
    const [editing, setEditing] = createSignal(false)
    const [deleting, setDeleting] = createSignal(false)
    const [splitting, setSplitting] = createSignal<Mac>()
    const [uptime, setUptime] = createSignal<{ id: number, value: Uptime }>()
    const uptimeOf = (id: number): Uptime | undefined => uptime()?.id === id ? uptime()?.value : undefined
    // With each refresh of the list, which has no uptime. That one also reports when the server can't be reached
    const refreshed = (): { id: number | undefined, at: Date } => ({ id: device()?.id, at: state.now })
    createEffect(on(refreshed, ({ id }) => {
        if (id !== undefined) {
            get<{ uptime: Uptime }>(`/api/devices/${String(id)}`).then(found => setUptime({ id, value: found.uptime }), () => undefined)
        }
    }))
    return (
        <Show when={device()} fallback={<p>This device doesn't exist any more. <Link to="/">Go to the devices</Link></p>}>
            {found => (
                <div class="device-page">
                    <Header device={found()} uptime={uptimeOf(found().id)} onEdit={() => setEditing(true)} onDelete={() => setDeleting(true)} />
                    <UptimePanel uptime={uptimeOf(found().id)} />
                    <Addresses device={found()} onSplit={setSplitting} />
                    <section class="panel">
                        <h2>Notes</h2>
                        <p class="notes" classList={{ quiet: found().notes === "" }}>{found().notes || "None"}</p>
                    </section>
                    <Show when={mayEdit()}>
                        <section class="panel">
                            <h2>Network tools</h2>
                            <Wake device={found()} />
                            <PortScan device={found()} />
                        </section>
                    </Show>
                    <Show when={editing()}><EditDialog initial={found()} onClose={() => setEditing(false)} /></Show>
                    <Show when={deleting()}>
                        <DeleteDialog devices={[found()]} onDone={() => { navigate("/") }} onClose={() => setDeleting(false)} />
                    </Show>
                    <Show when={splitting()}>{mac => <SplitDialog device={found()} mac={mac()} onClose={() => setSplitting(undefined)} />}</Show>
                </div>
            )}
        </Show>
    )
}
