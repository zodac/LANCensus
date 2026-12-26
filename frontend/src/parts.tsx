// The small pieces that several pages use.
import { createSignal, createUniqueId, For, onCleanup, onMount, Show, type JSX, type ParentProps } from "solid-js"
import type { DeviceType, Status } from "./api"
import { isCustom } from "./colour"
import type { Option } from "./devices"
import { ago, exact, messageOf } from "./format"
import { Icon } from "./icons"
import { mayEdit, state } from "./state"

export const statusNames: Record<Status, string> = { online: "Online", offline: "Offline", unknown: "Unknown" }

export function StatusPill(props: { status: Status }): JSX.Element {
    return <span class={`pill ${props.status}`}><span class="dot" />{statusNames[props.status]}</span>
}

// A device type, owner or room in its colour. The style sheet keeps a custom one readable.
export function LabelPill(props: { label: { name: string, colour: string }, title?: string }): JSX.Element {
    const custom = (): boolean => isCustom(props.label.colour)
    return (
        <span
            class={`pill label colour-${custom() ? "custom" : props.label.colour}`} title={props.title === undefined ? props.label.name : `${props.title}: ${props.label.name}`}
            style={{ "--custom": custom() ? props.label.colour : undefined }}
        >
            {props.label.name}
        </span>
    )
}

export function NewBadge(props: { label: string, onClick(): void }): JSX.Element {
    return (
        <Show when={mayEdit()} fallback={<span class="pill new">New</span>}>
            <button type="button" class="pill new" title="Mark as no longer new" aria-label={props.label} onClick={() => { props.onClick() }}>New</button>
        </Show>
    )
}

export function DeviceTypeIcon(props: { deviceType: DeviceType | undefined }): JSX.Element {
    return <span class="device-icon"><Icon name={props.deviceType?.icon ?? "cpu"} /></span>
}

export function Ago(props: { time: string | null, title?: string }): JSX.Element {
    return <time datetime={props.time ?? undefined} title={props.title ?? exact(props.time)}>{ago(props.time, state.now)}</time>
}

// A link to a web page on a device, in a new tab.
export function AddressLink(props: { ip: string, port?: number }): JSX.Element {
    const address = (): string => {
        const secure = props.port === 443 || props.port === 8443
        return `${secure ? "https" : "http"}://${props.ip}${props.port === undefined ? "" : `:${String(props.port)}`}`
    }
    return <a class="mono" href={address()} target="_blank" rel="noreferrer">{props.port ?? props.ip}</a>
}

export function Problem(props: { text: string }): JSX.Element {
    return <Show when={props.text !== ""}><p class="problem" role="alert">{props.text}</p></Show>
}

interface Action {
    busy(): boolean
    run(action: () => Promise<string>): Promise<void>
    Outcome(): JSX.Element
}

const FADE_AFTER = 10_000
const FADE_TIME = 500 // as .fading in style.css

// For a form that stays on the page: runs what its buttons do, and shows the text that this returns or why it failed. That
// text goes away after a while, and a failure stays.
export function createAction(): Action {
    const [busy, setBusy] = createSignal(false)
    const [message, setMessage] = createSignal("")
    const [problem, setProblem] = createSignal("")
    const [fading, setFading] = createSignal(false)
    let timer: ReturnType<typeof setTimeout> | undefined
    const clear = (): void => {
        clearTimeout(timer)
        setFading(false)
        setMessage("")
    }
    onCleanup(() => { clearTimeout(timer) })
    const run = async (action: () => Promise<string>): Promise<void> => {
        setBusy(true)
        clear()
        setProblem("")
        try {
            setMessage(await action())
            timer = setTimeout(() => {
                setFading(true)
                timer = setTimeout(clear, FADE_TIME)
            }, FADE_AFTER)
        } catch (error) {
            setProblem(messageOf(error))
        }
        setBusy(false)
    }
    return { busy, run, Outcome: () => <><span class="text-online" classList={{ fading: fading() }} role="status">{message()}</span><Problem text={problem()} /></> }
}

export function Choice(props: { label: string, value: string, options: Option[], onChange(value: string): void, class?: string, id?: string }): JSX.Element {
    return (
        <select id={props.id} class={props.class} aria-label={props.label} onChange={event => { props.onChange(event.currentTarget.value) }}>
            <For each={props.options}>
                {option => <option value={option.value} selected={option.value === props.value}>{option.label}</option>}
            </For>
        </select>
    )
}

type FormDialogProps = ParentProps<{
    title: string
    submit: string
    danger?: boolean
    onSubmit(): Promise<void>
    onClose(): void
}>

// A dialog that does one thing. It stays open, with the reason, if that fails.
export function FormDialog(props: FormDialogProps): JSX.Element {
    let dialog: HTMLDialogElement | undefined
    const title = createUniqueId()
    const [busy, setBusy] = createSignal(false)
    const [problem, setProblem] = createSignal("")

    onMount(() => dialog?.showModal())

    // Closed by the browser, which also puts the focus back where it was
    const close = (): void => dialog?.close()
    const submit = async (event: SubmitEvent): Promise<void> => {
        event.preventDefault()
        if (busy()) {
            return
        }
        setBusy(true)
        setProblem("")
        try {
            await props.onSubmit()
            close()
        } catch (error) {
            setProblem(messageOf(error))
        }
        setBusy(false)
    }
    return (
        <dialog ref={dialog} aria-labelledby={title} onClose={() => { props.onClose() }}>
            <form onSubmit={event => void submit(event)}>
                <h2 id={title}>{props.title}</h2>
                <div class="fields">{props.children}</div>
                <Problem text={problem()} />
                <div class="buttons">
                    <button type="button" onClick={close}>Cancel</button>
                    <button type="submit" class={props.danger === true ? "danger" : "main"} disabled={busy()}>{props.submit}</button>
                </div>
            </form>
        </dialog>
    )
}

export function Field(props: { label: string, children(id: string): JSX.Element }): JSX.Element {
    const id = createUniqueId()
    return <div class="field"><label for={id}>{props.label}</label>{props.children(id)}</div>
}

export function CloseButton(props: { label: string, onClick(): void }): JSX.Element {
    return <button type="button" class="plain" aria-label={props.label} onClick={() => { props.onClick() }}><Icon name="x" /></button>
}
