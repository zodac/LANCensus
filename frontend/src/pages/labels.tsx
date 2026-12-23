import { createSignal, For, Show, type JSX } from "solid-js"
import { change, type Category, type Owner } from "../api"
import { count } from "../format"
import { DeviceIcon, deviceIconNames } from "../icons"
import { CategoryIcon, CategoryPill, Field, FormDialog } from "../parts"
import { mayEdit, refresh, state } from "../state"

// The names the server accepts, in its order (backend/internal/store/store.go)
const colours = ["sky", "violet", "amber", "green", "pink", "teal", "orange", "indigo", "lime", "red"]

type Kind = "categories" | "owners"

interface Editing {
    kind: Kind
    label?: Category | Owner // none: a new one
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

function CategoryDialog(props: { initial?: Category, onClose(): void }): JSX.Element {
    const [name, setName] = createSignal(props.initial?.name ?? "")
    const [icon, setIcon] = createSignal(props.initial?.icon ?? "device")
    const [colour, setColour] = createSignal(props.initial?.colour ?? colours[state.categories.length % colours.length] ?? "sky")
    return (
        <FormDialog
            title={props.initial ? "Edit category" : "Add a category"} submit="Save" onClose={props.onClose}
            onSubmit={() => save("categories", props.initial?.id, { name: name(), icon: icon(), colour: colour() })}
        >
            <NameField value={name()} onInput={setName} />
            <fieldset class="picker">
                <legend>Icon</legend>
                <For each={deviceIconNames}>
                    {one => (
                        <label title={one}>
                            <input type="radio" name="icon" aria-label={one} checked={icon() === one} onChange={() => setIcon(one)} /><DeviceIcon name={one} />
                        </label>
                    )}
                </For>
            </fieldset>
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

function OwnerDialog(props: { initial?: Owner, onClose(): void }): JSX.Element {
    const [name, setName] = createSignal(props.initial?.name ?? "")
    return (
        <FormDialog
            title={props.initial ? "Rename owner" : "Add an owner"} submit="Save" onClose={props.onClose}
            onSubmit={() => save("owners", props.initial?.id, { name: name() })}
        >
            <NameField value={name()} onInput={setName} />
        </FormDialog>
    )
}

function DeleteDialog(props: { kind: Kind, label: Category | Owner, onClose(): void }): JSX.Element {
    const used = (): number => state.devices.filter(device => (props.kind === "categories" ? device.categoryId : device.ownerId) === props.label.id).length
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
    empty: string
    labels: Array<Category | Owner>
    onAdd(): void
    onEdit(label: Category | Owner): void
    onDelete(label: Category | Owner): void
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
                            <Show when={!label.fromEnvironment} fallback={<span class="quiet small">From the app's settings</span>}>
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
            <h1>Categories and owners</h1>
            <div class="columns">
                {panel("categories", "Categories", "None yet.")}
                {panel("owners", "Owners", "None yet. An owner is a name for whoever a device belongs to.")}
            </div>
            <Show when={editing()} keyed>
                {({ kind, label }) => kind === "categories"
                    ? <CategoryDialog initial={label as Category | undefined} onClose={close} />
                    : <OwnerDialog initial={label} onClose={close} />}
            </Show>
            <Show when={deleting()}>{one => <DeleteDialog kind={one().kind} label={one().label} onClose={close} />}</Show>
        </>
    )
}
