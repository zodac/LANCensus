// The key that scripts use the API with. There is one, and only administrators see it.
import { createSignal, onMount, Show, type JSX } from "solid-js"
import { get, post } from "../api"
import { messageOf } from "../format"
import { createAction, FormDialog, Problem } from "../parts"

const path = "/api/api-key"

interface Key {
    key: string // empty: none was made yet
}

// Browsers only have the clipboard of today over https, and the app is often used without.
async function copy(text: string): Promise<void> {
    if (window.isSecureContext) {
        await navigator.clipboard.writeText(text)
        return
    }
    const field = document.createElement("textarea")
    field.value = text
    document.body.append(field)
    field.select()
    const copied = document.execCommand("copy") // deprecated, but there is no other way over http
    field.remove()
    if (!copied) {
        throw new Error("The browser didn't copy it: show the key, and copy it by hand")
    }
}

function RegenerateDialog(props: { onSubmit(): Promise<void>, onClose(): void }): JSX.Element {
    return (
        <FormDialog title="Regenerate the API key?" submit="Regenerate" danger onSubmit={() => props.onSubmit()} onClose={() => { props.onClose() }}>
            <p>The current key stops working at once. Scripts that use it need the new one.</p>
        </FormDialog>
    )
}

function KeyForm(props: { initial: string }): JSX.Element {
    const [key, setKey] = createSignal(props.initial)
    const [shown, setShown] = createSignal(false)
    const [asking, setAsking] = createSignal(false)
    const { busy, run, Outcome } = createAction()
    const replace = async (): Promise<void> => {
        setKey((await post<Key>(path, {})).key)
    }
    const generate = async (): Promise<string> => {
        await replace()
        return "API key generated"
    }
    // A failure shows in the dialog, and the outcome on the page
    const regenerate = async (): Promise<void> => {
        await replace()
        await run(() => Promise.resolve("API key regenerated"))
    }
    return (
        <div class="tool">
            <Show when={key() !== ""} fallback={<button type="button" class="main" disabled={busy()} onClick={() => void run(generate)}>Generate</button>}>
                <input class="mono" aria-label="API key" size="28" readonly autocomplete="off" spellcheck={false} value={shown() ? key() : "•".repeat(key().length)} />
                <button type="button" class="either" onClick={() => setShown(now => !now)}>
                    <span classList={{ unseen: shown() }}>Show</span><span classList={{ unseen: !shown() }}>Hide</span>
                </button>
                <button type="button" disabled={busy()} onClick={() => void run(async () => { await copy(key()); return "API key copied to clipboard" })}>Copy</button>
                <button type="button" class="danger" disabled={busy()} onClick={() => setAsking(true)}>Regenerate</button>
            </Show>
            <Outcome />
            <Show when={asking()}>
                <RegenerateDialog onClose={() => setAsking(false)} onSubmit={regenerate} />
            </Show>
        </div>
    )
}

export function ApiKey(): JSX.Element {
    const [found, setFound] = createSignal<Key>()
    const [problem, setProblem] = createSignal("")
    onMount(() => {
        get<Key>(path).then(setFound, (error: unknown) => setProblem(messageOf(error)))
    })
    return (
        <section class="panel">
            <h2>API Key</h2>
            <Problem text={problem()} />
            <Show when={found()}>{one => <KeyForm initial={one().key} />}</Show>
        </section>
    )
}
