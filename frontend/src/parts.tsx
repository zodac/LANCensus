// The small pieces that several pages use.
import { createSignal, createUniqueId, For, onCleanup, onMount, Show, type JSX, type ParentProps } from "solid-js"
import { Dynamic } from "solid-js/web"
import { get, type DeviceType, type Status } from "./api"
import { copyText } from "./clipboard"
import { isCustom } from "./colour"
import type { Option, Page } from "./devices"
import { ago, exact, messageOf } from "./format"
import { Icon } from "./icons"
import { mayEdit, setActionProblem, state } from "./state"

export const statusNames: Record<Status, string> = { online: "Online", offline: "Offline", unknown: "Unknown" }

export function StatusPill(props: { status: Status }): JSX.Element {
    return <span class={`pill ${props.status}`}><span class="dot" />{statusNames[props.status]}</span>
}

// Hides a long list until somebody opens it.
export function Collapsible(props: ParentProps<{ title: string, chosen: number, total: number }>): JSX.Element {
    return (
        <details class="collapsible">
            <summary><Icon name="chevron-right" />{props.title}<span class="count quiet">{props.chosen} of {props.total}</span></summary>
            <div>{props.children}</div>
        </details>
    )
}

interface LabelPillProps {
    label: { name: string, colour: string }
    title?: string
    icon?: string | undefined
    onFilter?: (() => void) | undefined // makes it a button, which shows only the devices with this label
}

// A device type, owner or room in its colour. The style sheet keeps a custom one readable.
export function LabelPill(props: LabelPillProps): JSX.Element {
    const custom = (): boolean => isCustom(props.label.colour)
    return (
        <Dynamic
            component={props.onFilter ? "button" : "span"} type={props.onFilter ? "button" : undefined} onClick={() => props.onFilter?.()}
            aria-label={props.onFilter ? `Show only ${props.label.name}` : undefined}
            class={`pill label colour-${custom() ? "custom" : props.label.colour}`}
            data-tip={props.title === undefined ? undefined : `${props.title}: ${props.label.name}`} data-cut
            style={{ "--custom": custom() ? props.label.colour : undefined }}
        >
            <Show when={props.icon}>{icon => <Icon name={icon()} />}</Show>{props.label.name}
        </Dynamic>
    )
}

export function NewBadge(props: { label: string, onClick(): void }): JSX.Element {
    return (
        <Show when={mayEdit()} fallback={<span class="pill new">New</span>}>
            <button type="button" class="pill new" data-tip="Mark as no longer new" aria-label={props.label} onClick={() => { props.onClick() }}>New</button>
        </Show>
    )
}

export function DeviceTypeIcon(props: { deviceType: DeviceType | undefined }): JSX.Element {
    return <span class="device-icon"><Icon name={props.deviceType?.icon ?? "cpu"} /></span>
}

// `within` a sentence it doesn't start with a capital letter.
export function Ago(props: { time: string | null, title?: string, within?: boolean }): JSX.Element {
    const text = (): string => ago(props.time, state.now)
    return <time datetime={props.time ?? undefined} data-tip={props.title ?? exact(props.time)}>{props.within === true ? text().toLowerCase() : text()}</time>
}

// A link to a web page on a device, in a new tab.
export function AddressLink(props: { ip: string, port?: number, class?: string }): JSX.Element {
    const address = (): string => {
        const secure = props.port === 443 || props.port === 8443
        return `${secure ? "https" : "http"}://${props.ip}${props.port === undefined ? "" : `:${String(props.port)}`}`
    }
    return <a class={`mono ${props.class ?? ""}`} data-cut href={address()} target="_blank" rel="noreferrer">{props.port ?? props.ip}</a>
}

// A DNS name is whatever the network's DNS says, so it is only a link if it can be a host.
const HOST = /^[\w-]+(\.[\w-]+)*$/

const COPIED_FOR = 2000

// Its icon is a tick for a moment afterwards.
export function CopyButton(props: { of: string, text: string }): JSX.Element {
    const [copied, setCopied] = createSignal(false)
    let timer: ReturnType<typeof setTimeout> | undefined
    onCleanup(() => { clearTimeout(timer) })
    const copy = async (): Promise<void> => {
        setActionProblem("")
        try {
            await copyText(props.text)
            clearTimeout(timer)
            setCopied(true)
            timer = setTimeout(() => setCopied(false), COPIED_FOR)
        } catch (error) {
            setActionProblem(messageOf(error))
        }
    }
    return (
        <>
            <button type="button" class="plain copy" classList={{ copied: copied() }} aria-label={`Copy ${props.of}`} data-tip={`Copy ${props.of}`} onClick={() => void copy()}>
                <Icon name={copied() ? "check" : "copy"} />
            </button>
            <span class="hidden" role="status">{copied() ? "Copied" : ""}</span>
        </>
    )
}

// A device's DNS name, with its IP small below it, or the one that it has. Both are links. copy: with a button to copy the IP.
export function NamedAddress(props: { ip: string, name: string, copy?: boolean }): JSX.Element {
    const ip = (small: boolean): JSX.Element => (
        <Show when={props.copy} fallback={<AddressLink ip={props.ip} class={small ? "small" : ""} />}>
            <span class="with-copy"><AddressLink ip={props.ip} class={small ? "small" : ""} /><CopyButton of="IP address" text={props.ip} /></span>
        </Show>
    )
    return (
        <Show when={HOST.test(props.name)} fallback={<Show when={props.ip !== ""}>{ip(false)}</Show>}>
            <a class="dns" data-cut href={`http://${props.name}`} target="_blank" rel="noreferrer">{props.name}</a>
            <Show when={props.ip !== ""}>{ip(true)}</Show>
        </Show>
    )
}

export function Problem(props: { text: string }): JSX.Element {
    return <Show when={props.text !== ""}><p class="problem" role="alert">{props.text}</p></Show>
}

// Whether something was saved is beside the title, where it moves nothing that somebody is about to click.
export function PanelTitle(props: { title: string, outcome: JSX.Element }): JSX.Element {
    return <div class="panel-title"><h2>{props.title}</h2>{props.outcome}</div>
}

// A section of the Settings page, whose content waits for the server's answer. "initial" in it: a later answer never replaces what is being typed.
export function LoadedPanel<T extends object>(props: { title: string, path: string, outcome?: JSX.Element, children(found: T): JSX.Element }): JSX.Element {
    const [found, setFound] = createSignal<T>()
    const [problem, setProblem] = createSignal("")
    onMount(() => {
        get<T>(props.path).then(answer => setFound(() => answer), (error: unknown) => setProblem(messageOf(error)))
    })
    return (
        <section class="panel">
            <PanelTitle title={props.title} outcome={props.outcome} />
            <Problem text={problem()} />
            <Show when={found()}>{answer => props.children(answer())}</Show>
        </section>
    )
}

export interface Action {
    busy(): boolean
    run(action: () => Promise<string>): Promise<void>
    Success(): JSX.Element
    Failure(): JSX.Element
    Outcome(): JSX.Element // both
}

const FADE_AFTER = 10_000
const FADE_TIME = 500 // as .fading in styles/text.css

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
            const done = await action()
            clear() // of another one that ended meanwhile
            setMessage(done)
            timer = setTimeout(() => {
                setFading(true)
                timer = setTimeout(clear, FADE_TIME)
            }, FADE_AFTER)
        } catch (error) {
            setProblem(messageOf(error))
        }
        setBusy(false)
    }
    const Success = (): JSX.Element => <span class="text-online" classList={{ fading: fading() }} role="status">{message()}</span>
    const Failure = (): JSX.Element => <Problem text={problem()} />
    return { busy, run, Success, Failure, Outcome: () => <><Success /><Failure /></> }
}

// Which items a page of a list has, and buttons for the pages beside it, if there are any. What is inside comes first.
export function Pager(props: ParentProps<{ label: string, page: Page<unknown>, total: number, onTurn(to: number): void }>): JSX.Element {
    const turn = (by: -1 | 1): void => {
        const to = props.page.number + by
        if (to >= 1 && to <= props.page.count) {
            props.onTurn(to)
        }
    }
    return (
        <nav class="pager" aria-label={props.label}>
            {props.children}
            <Show when={props.page.count > 1}>
                <div class="pager-turn">
                    <span class="quiet" role="status">
                        {props.page.first}–{props.page.first + props.page.items.length - 1} of {props.total}
                    </span>
                    {/* Not disabled at the ends, which would take the focus away */}
                    <button type="button" data-tip="Previous page" aria-label="Previous page" aria-disabled={props.page.number === 1} onClick={() => { turn(-1) }}>
                        <Icon name="chevron-left" />
                    </button>
                    <button type="button" data-tip="Next page" aria-label="Next page" aria-disabled={props.page.number === props.page.count} onClick={() => { turn(1) }}>
                        <Icon name="chevron-right" />
                    </button>
                </div>
            </Show>
        </nav>
    )
}

export function Choice(props: { label: string, value: string, options: Option[], onChange(value: string): void, class?: string, id?: string }): JSX.Element {
    return (
        <select data-cut id={props.id} class={props.class} aria-label={props.label} onChange={event => { props.onChange(event.currentTarget.value) }}>
            <For each={props.options}>
                {option => <option value={option.value} selected={option.value === props.value}>{option.label}</option>}
            </For>
        </select>
    )
}

type FormDialogProps = ParentProps<{
    title: JSX.Element
    submit: string
    incomplete?: boolean // it can't be submitted yet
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
                    <button type="submit" class={props.danger === true ? "danger" : "main"} disabled={busy() || props.incomplete === true}>{props.submit}</button>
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
