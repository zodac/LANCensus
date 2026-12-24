import { createResource, createSignal, For, Show, type JSX } from "solid-js"
import { change, type Category, type Device, type Label } from "../api"
import { count } from "../format"
import { findIcons, Icon, type IconTags } from "../icons"
import { CategoryIcon, CategoryPill, Field, FormDialog } from "../parts"
import { mayEdit, refresh, state } from "../state"

// The names the server accepts, in its order (backend/internal/store/store.go)
const colours = ["sky", "violet", "amber", "green", "pink", "teal", "orange", "indigo", "lime", "red"]

type Plain = "owners" | "rooms" // only a name
type Kind = "categories" | Plain

const titles: Record<Plain, { add: string, rename: string }> = {
    owners: { add: "Add an owner", rename: "Rename owner" },
    rooms: { add: "Add a room", rename: "Rename room" },
}
const idOf: Record<Kind, (device: Device) => number | null> = {
    categories: device => device.categoryId,
    owners: device => device.ownerId,
    rooms: device => device.roomId,
}

interface Editing {
    kind: Kind
    label?: Category | Label // none: a new one
}

async function save(kind: Kind, id: number | undefined, body: object): Promise<void> {
    await (id === undefined ? change("POST", `/api/${kind}`, body) : change("PATCH", `/api/${kind}/${String(id)}`, body))
    await refresh()
}

function NameField(props: { value: string, onInput(name: string): void }): JSX.Element {
    return (
        <Field label="Name">
            {id => <input id={id} required maxlength="200" autocomplete="off" value={props.value} onInput={event => { props.onInput(event.currentTarget.value) }} />}
        </Field>
    )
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

function CategoryDialog(props: { initial?: Category, onClose(): void }): JSX.Element {
    const [name, setName] = createSignal(props.initial?.name ?? "")
    const [icon, setIcon] = createSignal(props.initial?.icon ?? "cpu")
    const [colour, setColour] = createSignal(props.initial?.colour ?? colours[state.categories.length % colours.length] ?? "sky")
    return (
        <FormDialog
            title={props.initial ? "Edit category" : "Add a category"} submit="Save" onClose={props.onClose}
            onSubmit={() => save("categories", props.initial?.id, { name: name(), icon: icon(), colour: colour() })}
        >
            <NameField value={name()} onInput={setName} />
            <IconPicker value={icon()} onChange={setIcon} />
            <fieldset class="picker">
                <legend>Colour</legend>
                <For each={colours}>
                    {one => (
                        <label title={one}>
                            <input type="radio" name="colour" aria-label={one} checked={colour() === one} onChange={() => setColour(one)} /><span class={`swatch colour-${one}`} />
                        </label>
                    )}
                </For>
            </fieldset>
        </FormDialog>
    )
}

function NameDialog(props: { kind: Plain, initial?: Label, onClose(): void }): JSX.Element {
    const [name, setName] = createSignal(props.initial?.name ?? "")
    return (
        <FormDialog
            title={props.initial ? titles[props.kind].rename : titles[props.kind].add} submit="Save" onClose={props.onClose}
            onSubmit={() => save(props.kind, props.initial?.id, { name: name() })}
        >
            <NameField value={name()} onInput={setName} />
        </FormDialog>
    )
}

function DeleteDialog(props: { kind: Kind, label: Category | Label, onClose(): void }): JSX.Element {
    const used = (): number => state.devices.filter(device => idOf[props.kind](device) === props.label.id).length
    const remove = async (): Promise<void> => {
        await change("DELETE", `/api/${props.kind}/${String(props.label.id)}`)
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
    variable: string // the environment variable that some come from
    empty: string
    labels: Array<Category | Label>
    onAdd(): void
    onEdit(label: Category | Label): void
    onDelete(label: Category | Label): void
}

function LabelPanel(props: LabelPanelProps): JSX.Element {
    return (
        <section class="panel">
            <div class="split"><h2>{props.title}</h2><Show when={mayEdit()}><button type="button" onClick={() => { props.onAdd() }}>Add</button></Show></div>
            <ul class="labels">
                <For each={props.labels} fallback={<li class="quiet">{props.empty}</li>}>
                    {label => (
                        <li>
                            <Show when={"icon" in label ? label : undefined} fallback={<span class="grow">{label.name}</span>}>
                                {category => <><CategoryIcon category={category()} /><span class="grow"><CategoryPill category={category()} /></span></>}
                            </Show>
                            <Show when={!label.fromEnvironment} fallback={<span class="quiet small">From the {props.variable} environment variable</span>}>
                                <Show when={mayEdit()}>
                                    <button type="button" aria-label={`Edit ${label.name}`} onClick={() => { props.onEdit(label) }}>Edit</button>
                                    <button type="button" class="danger" aria-label={`Delete ${label.name}`} onClick={() => { props.onDelete(label) }}>Delete</button>
                                </Show>
                            </Show>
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
            title={title} variable={kind.toUpperCase()} empty={empty} labels={state[kind]} onAdd={() => setEditing({ kind })}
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
                {panel("categories", "Categories", "None yet.")}
                {panel("owners", "Owners", "None yet. An owner is a name for whoever a device belongs to.")}
                {panel("rooms", "Rooms", "None yet. A room is where a device is.")}
            </div>
            <Show when={editing()} keyed>
                {({ kind, label }) => kind === "categories"
                    ? <CategoryDialog initial={label as Category | undefined} onClose={close} />
                    : <NameDialog kind={kind} initial={label} onClose={close} />}
            </Show>
            <Show when={deleting()}>{one => <DeleteDialog kind={one().kind} label={one().label} onClose={close} />}</Show>
        </>
    )
}
