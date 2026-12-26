import { createResource, createSignal, For, Show, type JSX } from "solid-js"
import { change, type Device, type DeviceType, type Label } from "../api"
import { count } from "../format"
import { findIcons, Icon, type IconTags } from "../icons"
import { presets } from "../colour"
import { DeviceTypeIcon, Field, FormDialog, LabelPill } from "../parts"
import { refresh, state } from "../state"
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

async function save(kind: Kind, id: number | undefined, body: object): Promise<void> {
    await (id === undefined ? change("POST", paths[kind], body) : change("PATCH", `${paths[kind]}/${String(id)}`, body))
    await refresh()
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
                        <label title={one}>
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
    const submit = (): Promise<void> => save(props.kind, props.initial?.id, { name: name(), colour: colour(), ...props.kind === "deviceTypes" ? { icon: icon() } : {} })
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

function DeleteDialog(props: { kind: Kind, label: DeviceType | Label, onClose(): void }): JSX.Element {
    const used = (): number => state.devices.filter(device => idOf[props.kind](device) === props.label.id).length
    const remove = async (): Promise<void> => {
        await change("DELETE", `${paths[props.kind]}/${String(props.label.id)}`)
        await refresh()
    }
    return (
        <FormDialog title={`Delete ${props.label.name}?`} submit="Delete" danger onSubmit={remove} onClose={props.onClose}>
            <p>{used() === 0 ? "No device uses it." : `${count(used(), "device is", "devices are")} left without one.`}</p>
        </FormDialog>
    )
}

interface LabelPanelProps {
    title: string
    empty: string
    labels: Array<DeviceType | Label>
    onAdd(): void
    onEdit(label: DeviceType | Label): void
    onDelete(label: DeviceType | Label): void
}

function LabelPanel(props: LabelPanelProps): JSX.Element {
    return (
        <section class="panel">
            <div class="split"><h2>{props.title}</h2><button type="button" onClick={() => { props.onAdd() }}>Add</button></div>
            <ul class="labels">
                <For each={props.labels} fallback={<li class="quiet">{props.empty}</li>}>
                    {label => (
                        <li>
                            <Show when={"icon" in label ? label : undefined}>{deviceType => <DeviceTypeIcon deviceType={deviceType()} />}</Show>
                            <span class="grow"><LabelPill label={label} /></span>
                            <button type="button" aria-label={`Edit ${label.name}`} onClick={() => { props.onEdit(label) }}>Edit</button>
                            <button type="button" class="danger" aria-label={`Delete ${label.name}`} onClick={() => { props.onDelete(label) }}>Delete</button>
                        </li>
                    )}
                </For>
            </ul>
        </section>
    )
}

export function Labels(): JSX.Element {
    const [editing, setEditing] = createSignal<Editing>()
    const [deleting, setDeleting] = createSignal<Required<Editing>>()
    const panel = (kind: Kind, title: string, empty: string): JSX.Element => (
        <LabelPanel
            title={title} empty={empty} labels={state[kind]} onAdd={() => setEditing({ kind })}
            onEdit={label => setEditing({ kind, label })} onDelete={label => setDeleting({ kind, label })}
        />
    )
    const close = (): void => {
        setEditing(undefined)
        setDeleting(undefined)
    }
    return (
        <>
            <h1>Labels</h1>
            <div class="columns">
                {panel("deviceTypes", "Device Types", "None yet.")}
                {panel("owners", "Owners", "None yet. An owner is a name for whoever a device belongs to.")}
                {panel("rooms", "Rooms", "None yet. A room is where a device is.")}
            </div>
            <Show when={editing()} keyed>
                {({ kind, label }) => <LabelDialog kind={kind} initial={label} initialColour={label?.colour ?? nextPreset(kind)} onClose={close} />}
            </Show>
            <Show when={deleting()}>{one => <DeleteDialog kind={one().kind} label={one().label} onClose={close} />}</Show>
        </>
    )
}
