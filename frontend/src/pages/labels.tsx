import { createMemo, createResource, createSignal, For, Show, untrack, type JSX } from "solid-js"
import { change, changedFields, type Device, type DeviceType, type Label } from "../api"
import { pageOf, searchLabels } from "../devices"
import { count } from "../format"
import { findIcons, Icon, type IconTags } from "../icons"
import { presets } from "../colour"
import { DeviceTypeIcon, Field, FormDialog, LabelPill, Pager } from "../parts"
import { act, refresh, state } from "../state"
import { ColourPicker } from "./colour-picker"

type Kind = "deviceTypes" | "owners" | "rooms"

const paths: Record<Kind, string> = { deviceTypes: "/api/device-types", owners: "/api/owners", rooms: "/api/rooms" }
const titles: Record<Kind, { add: string, edit: string }> = {
    deviceTypes: { add: "Add a device type", edit: "Edit device type" },
    owners: { add: "Add an owner", edit: "Edit owner" },
    rooms: { add: "Add a room", edit: "Edit room" },
}
const idOf: Record<Kind, (device: Device) => number | null> = {
    deviceTypes: device => device.deviceTypeId,
    owners: device => device.ownerId,
    rooms: device => device.roomId,
}

interface Editing {
    kind: Kind
    label?: DeviceType | Label // none: a new one
}

// before: as it was when the dialog opened
async function save(kind: Kind, id: number | undefined, before: object, body: object): Promise<void> {
    if (id === undefined) {
        await change("POST", paths[kind], body)
    } else {
        const changed = changedFields(before, body)
        if (Object.keys(changed).length === 0) {
            return
        }
        await change("PATCH", `${paths[kind]}/${String(id)}`, changed)
    }
    await refresh(kind)
}

// Offers a few icons, and the rest by searching. The heading shows the chosen one, as a search can hide it.
function IconPicker(props: { value: string, onChange(icon: string): void }): JSX.Element {
    const [search, setSearch] = createSignal("")
    const [tags] = createResource<IconTags>(async () => (await import("lucide-static/tags.json")).default)
    const found = (): string[] => findIcons(tags() ?? {}, search())
    return (
        <>
            <Field label="Find an icon">
                {id => (
                    <input
                        id={id} type="search" autocomplete="off" placeholder="Such as fridge or doorbell" value={search()}
                        onInput={event => setSearch(event.currentTarget.value)}
                        onKeyDown={event => { if (event.key === "Enter") { event.preventDefault() } }}
                    />
                )}
            </Field>
            <fieldset class="picker icons">
                <legend class="name-line">Icon: <Icon name={props.value} />{props.value}</legend>
                <For each={found()}>
                    {one => (
                        <label data-tip={one}>
                            <input type="radio" name="icon" aria-label={one} checked={props.value === one} onChange={() => { props.onChange(one) }} /><Icon name={one} />
                        </label>
                    )}
                </For>
            </fieldset>
            <Show when={tags.state === "ready" && found().length === 0}><p class="quiet">No icon matches.</p></Show>
        </>
    )
}

// As the server does for a label without a colour
function nextPreset(kind: Kind): string {
    return presets[state[kind].length % presets.length] ?? "sky"
}

function LabelDialog(props: { kind: Kind, initial?: DeviceType | Label, initialColour: string, onClose(): void }): JSX.Element {
    const [name, setName] = createSignal(props.initial?.name ?? "")
    const [icon, setIcon] = createSignal(props.initial && "icon" in props.initial ? props.initial.icon : "cpu")
    const [colour, setColour] = createSignal(props.initialColour)
    const typed = (): object => ({ name: name().trim(), colour: colour(), ...props.kind === "deviceTypes" ? { icon: icon() } : {} })
    const before = untrack(typed)
    const submit = (): Promise<void> => save(props.kind, props.initial?.id, before, typed())
    return (
        <FormDialog title={props.initial ? titles[props.kind].edit : titles[props.kind].add} submit="Save" onClose={props.onClose} onSubmit={submit}>
            <Field label="Name">
                {id => <input id={id} required maxlength="200" autocomplete="off" value={name()} onInput={event => setName(event.currentTarget.value)} />}
            </Field>
            <Show when={props.kind === "deviceTypes"}><IconPicker value={icon()} onChange={setIcon} /></Show>
            <ColourPicker value={colour()} name={name()} onChange={setColour} />
        </FormDialog>
    )
}

// Edit and Delete, or whether to really delete it. Cancel is exactly where Delete was, so that a double click deletes nothing.
function LabelButtons(props: { kind: Kind, label: DeviceType | Label, onEdit(): void }): JSX.Element {
    const [deleting, setDeleting] = createSignal(false)
    const [busy, setBusy] = createSignal(false)
    let deleteButton: HTMLButtonElement | undefined
    let cancelButton: HTMLButtonElement | undefined
    const used = (): number => state.devices.filter(device => idOf[props.kind](device) === props.label.id).length
    const effect = (): string => used() === 0 ? "No device uses it" : `${count(used(), "device is", "devices are")} left without one`
    const ask = (asking: boolean): void => {
        setDeleting(asking)
        const next = asking ? cancelButton : deleteButton
        next?.focus()
    }
    const remove = async (): Promise<void> => {
        const path = `${paths[props.kind]}/${String(props.label.id)}`
        setBusy(true)
        await act(() => change("DELETE", path), props.kind, "devices")
        setBusy(false)
    }
    return (
        <div class="label-buttons">
            <Show
                when={deleting()} fallback={(
                    <>
                        <button type="button" aria-label={`Edit ${props.label.name}`} onClick={() => { props.onEdit() }}>Edit</button>
                        <button ref={deleteButton} type="button" class="danger" aria-label={`Delete ${props.label.name}`} onClick={() => { ask(true) }}>Delete</button>
                    </>
                )}
            >
                <button type="button" class="danger" data-tip={effect()} aria-label={`Confirm deleting ${props.label.name}`} disabled={busy()} onClick={() => void remove()}>Confirm</button>
                <button ref={cancelButton} type="button" aria-label={`Cancel deleting ${props.label.name}`} disabled={busy()} onClick={() => { ask(false) }}>Cancel</button>
            </Show>
        </div>
    )
}

const PAGE_SIZE = 25

function LabelPanel(props: { kind: Kind, title: string, empty: string, onAdd(): void, onEdit(label: DeviceType | Label): void }): JSX.Element {
    const [query, setQuery] = createSignal("")
    const [number, setNumber] = createSignal(1)
    const labels = (): Array<DeviceType | Label> => state[props.kind]
    const several = (): boolean => labels().length > PAGE_SIZE
    // Without several pages there is no search to see, so it hides nothing
    const found = createMemo(() => several() ? searchLabels(labels(), query()) : labels())
    const current = createMemo(() => pageOf(found(), number(), PAGE_SIZE))
    return (
        <section class="panel" aria-label={props.title}>
            <div class="split"><h2>{props.title}</h2><button type="button" onClick={() => { props.onAdd() }}>Add</button></div>
            <Show when={several()}>
                <label class="search">
                    <Icon name="search" />
                    <input
                        type="search" placeholder={props.kind === "deviceTypes" ? "Search by name or icon…" : "Search by name…"} aria-label={`Search ${props.title}`}
                        value={query()} onInput={event => {
                            setQuery(event.currentTarget.value)
                            setNumber(1)
                        }}
                    />
                </label>
            </Show>
            <ul class="labels">
                <For each={current().items} fallback={<li class="quiet">{several() ? "No matches" : props.empty}</li>}>
                    {label => (
                        <li>
                            <Show when={"icon" in label ? label : undefined}>{deviceType => <DeviceTypeIcon deviceType={deviceType()} />}</Show>
                            <span class="grow"><LabelPill label={label} /></span>
                            <LabelButtons kind={props.kind} label={label} onEdit={() => { props.onEdit(label) }} />
                        </li>
                    )}
                </For>
            </ul>
            <Show when={current().count > 1}><Pager label={`Pages of ${props.title}`} page={current()} total={found().length} onTurn={setNumber} /></Show>
        </section>
    )
}

export function Labels(): JSX.Element {
    const [editing, setEditing] = createSignal<Editing>()
    const panel = (kind: Kind, title: string, empty: string): JSX.Element => (
        <LabelPanel kind={kind} title={title} empty={empty} onAdd={() => setEditing({ kind })} onEdit={label => setEditing({ kind, label })} />
    )
    return (
        <>
            <h1>Labels</h1>
            <div class="columns">
                {panel("deviceTypes", "Device Types", "None yet.")}
                {panel("owners", "Owners", "None yet. An owner is a name for whoever a device belongs to.")}
                {panel("rooms", "Rooms", "None yet. A room is where a device is.")}
            </div>
            <Show when={editing()} keyed>
                {({ kind, label }) => <LabelDialog kind={kind} initial={label} initialColour={label?.colour ?? nextPreset(kind)} onClose={() => setEditing(undefined)} />}
            </Show>
        </>
    )
}
