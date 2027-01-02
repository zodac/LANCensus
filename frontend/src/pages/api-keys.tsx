// The keys that scripts use the API with. There is at most one that only reads and one that may do everything, and only administrators see them.
import { createSignal, createUniqueId, Show, type JSX } from "solid-js"
import { change, post } from "../api"
import { copyText } from "../clipboard"
import { createAction, FormDialog, LoadedPanel } from "../parts"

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

function KeyForm(props: KeyProps): JSX.Element {
    const label = createUniqueId()
    const can = createUniqueId()
    const [key, setKey] = createSignal(props.initial)
    const [shown, setShown] = createSignal(false)
    const [asking, setAsking] = createSignal<"Regenerate" | "Delete">()
    const { busy, run, Outcome } = createAction()
    const own = (): string => `${path}/${props.access}`
    const replace = async (): Promise<void> => {
        setKey((await post<{ key: string }>(own(), {})).key)
    }
    const generate = async (): Promise<string> => {
        await replace()
        return `${props.name} key generated`
    }
    // A failure shows in the dialog, and the outcome on the page
    const regenerate = async (): Promise<void> => {
        await replace()
        const done = `${props.name} key regenerated`
        await run(() => Promise.resolve(done))
    }
    const remove = async (): Promise<void> => {
        await change("DELETE", own())
        setKey("")
        setShown(false)
        const done = `${props.name} key deleted`
        await run(() => Promise.resolve(done))
    }
    const copy = async (): Promise<string> => {
        await copyText(key())
        return `${props.name} key copied to clipboard`
    }
    return (
        <div role="group" aria-labelledby={label} aria-describedby={can}>
            <div class="tool">
                <span id={label} class="key-name">{props.name}</span>
                <Show when={key() !== ""} fallback={<button type="button" class="main" disabled={busy()} onClick={() => void run(generate)}>Generate</button>}>
                    <input class="mono" aria-label={`${props.name} key`} size="28" readonly autocomplete="off" spellcheck={false} value={shown() ? key() : "•".repeat(key().length)} />
                    <button type="button" class="either" onClick={() => setShown(now => !now)}>
                        <span classList={{ unseen: shown() }}>Show</span><span classList={{ unseen: !shown() }}>Hide</span>
                    </button>
                    <button type="button" disabled={busy()} onClick={() => void run(copy)}>Copy</button>
                    <button type="button" class="danger" disabled={busy()} onClick={() => setAsking("Regenerate")}>Regenerate</button>
                    <button type="button" class="danger" disabled={busy()} onClick={() => setAsking("Delete")}>Delete</button>
                </Show>
                <Outcome />
            </div>
            <p id={can} class="quiet">{props.can}</p>
            <Show when={asking()}>
                {what => (
                    <FormDialog
                        title={`${what()} the ${props.name.toLowerCase()} key?`}
                        submit={what()}
                        danger
                        onSubmit={what() === "Delete" ? remove : regenerate}
                        onClose={() => setAsking(undefined)}
                    >
                        <p>The current key stops working at once.{what() === "Regenerate" ? " Scripts that use it need the new one." : ""}</p>
                    </FormDialog>
                )}
            </Show>
        </div>
    )
}

export function ApiKeys(): JSX.Element {
    return (
        <LoadedPanel<Keys> title="API Keys" path={path}>
            {found => (
                <>
                    <KeyForm access="read-only" name="Viewer" can="Looks at the devices, and downloads backups. Can't change anything, start a scan or open documents." initial={found.readOnly} />
                    <KeyForm access="read-write" name="Administrator" can="Does everything that an administrator can, except manage these keys." initial={found.readWrite} />
                </>
            )}
        </LoadedPanel>
    )
}
