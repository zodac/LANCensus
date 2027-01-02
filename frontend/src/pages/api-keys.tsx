// The keys that scripts use the API with. There is at most one that only reads and one that may do everything, and only administrators see them.
import { createSignal, createUniqueId, Show, type JSX } from "solid-js"
import { change, post } from "../api"
import { Icon } from "../icons"
import { CopyButton, createAction, LoadedPanel } from "../parts"

const path = "/api/api-keys"

// Empty: it wasn't made
interface Keys {
    readOnly: string
    readWrite: string
}

interface KeyProps {
    access: "read-only" | "read-write"
    name: string
    can: string
    initial: string
}

type Question = "Regenerate" | "Delete"

const consequences: Record<Question, string> = {
    Regenerate: "Regenerate this key? The current one stops working at once, and scripts that use it need the new one.",
    Delete: "Delete this key? It stops working at once.",
}

// A button can be where another one was, so the second click of a double click there mustn't count.
function once(action: () => void): (event: MouseEvent) => void {
    return event => {
        if (event.detail < 2) {
            action()
        }
    }
}

interface IconButtonProps {
    label: string
    icon: string
    danger?: boolean
    disabled?: boolean
    ref?(button: HTMLButtonElement): void
    onClick(): void
}

function IconButton(props: IconButtonProps): JSX.Element {
    return (
        <button
            ref={button => props.ref?.(button)} type="button" classList={{ danger: props.danger === true }} aria-label={props.label} data-tip={props.label}
            disabled={props.disabled === true} onClick={event => { once(() => { props.onClick() })(event) }}
        >
            <Icon name={props.icon} />
        </button>
    )
}

function KeyForm(props: KeyProps): JSX.Element {
    const label = createUniqueId()
    const below = createUniqueId()
    const [key, setKey] = createSignal(props.initial)
    const [shown, setShown] = createSignal(false)
    const [asking, setAsking] = createSignal<Question>()
    const { busy, run, Outcome } = createAction()
    const buttons: Partial<Record<Question | "Generate" | "Cancel", HTMLButtonElement>> = {}
    const own = (): string => `${path}/${props.access}`
    const replace = async (): Promise<void> => {
        setKey((await post<{ key: string }>(own(), {})).key)
    }
    const generate = async (): Promise<string> => {
        await replace()
        return `${props.name} key generated`
    }
    // Each button takes the place of another, so the focus has to be moved along
    const ask = (question: Question): void => {
        setAsking(question)
        buttons.Cancel?.focus()
    }
    const cancel = (question: Question): void => {
        setAsking(undefined)
        buttons[question]?.focus()
    }
    // It goes on asking if that fails
    const confirm = async (question: Question): Promise<string> => {
        if (question === "Regenerate") {
            await replace()
            setAsking(undefined)
            return `${props.name} key regenerated`
        }
        await change("DELETE", own())
        setAsking(undefined)
        setShown(false)
        setKey("")
        return `${props.name} key deleted`
    }
    // The buttons are disabled meanwhile, which takes the focus away
    const runAndFocus = async (action: () => Promise<string>): Promise<void> => {
        await run(action)
        const next = key() === "" ? buttons.Generate : buttons.Regenerate
        const focused = asking() ? buttons.Cancel : next
        focused?.focus()
    }
    return (
        <div class="api-key" role="group" aria-labelledby={label} aria-describedby={below}>
            <div class="tool">
                <span id={label} class="key-name">{props.name}</span>
                <Show when={key() !== ""} fallback={<button ref={buttons.Generate} type="button" class="main" disabled={busy()} onClick={() => void runAndFocus(generate)}>Generate</button>}>
                    <div class="key-field">
                        <input
                            class="mono" data-cut={shown() ? "" : undefined} aria-label={`${props.name} key`} size="28" readonly autocomplete="off" spellcheck={false} value={shown() ? key() : "•".repeat(key().length)}
                        />
                        {/* Confirm and Cancel are where the icons were */}
                        <div class="key-buttons">
                            <Show
                                when={asking()} fallback={(
                                    <>
                                        <CopyButton of={`${props.name} key`} text={key()} />
                                        <IconButton label={shown() ? "Hide" : "Show"} icon={shown() ? "eye-off" : "eye"} onClick={() => setShown(now => !now)} />
                                        <IconButton ref={button => { buttons.Regenerate = button }} label="Regenerate" icon="refresh-cw" danger disabled={busy()} onClick={() => { ask("Regenerate") }} />
                                        <IconButton ref={button => { buttons.Delete = button }} label="Delete" icon="trash-2" danger disabled={busy()} onClick={() => { ask("Delete") }} />
                                    </>
                                )}
                            >
                                {question => (
                                    <>
                                        <button
                                            type="button" class="danger" aria-describedby={below} disabled={busy()}
                                            onClick={once(() => { const asked = question(); void runAndFocus(async () => await confirm(asked)) })}
                                        >
                                            Confirm
                                        </button>
                                        <button ref={buttons.Cancel} type="button" disabled={busy()} onClick={once(() => { cancel(question()) })}>Cancel</button>
                                    </>
                                )}
                            </Show>
                        </div>
                    </div>
                </Show>
                <Outcome />
            </div>
            <p id={below} class="quiet"><Show when={asking()} fallback={props.can}>{question => consequences[question()]}</Show></p>
        </div>
    )
}

export function ApiKeys(): JSX.Element {
    return (
        <LoadedPanel<Keys> title="API Keys" path={path}>
            {found => (
                <>
                    <KeyForm access="read-only" name="Viewer" can="Can read device info, and can download backups. Cannot modify devices, start a scan, or open documents." initial={found.readOnly} />
                    <KeyForm access="read-write" name="Administrator" can="Can do anything an administrator can, except modify API keys." initial={found.readWrite} />
                </>
            )}
        </LoadedPanel>
    )
}
