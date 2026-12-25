// The notification settings: where they go, and what they are about.
import { createSignal, For, onMount, Show, type JSX } from "solid-js"
import { change, get, patch, type NotificationEvent, type NotificationSettings } from "../api"
import { messageOf } from "../format"
import { Field, Problem } from "../parts"
import { mayEdit } from "../state"

const events: Array<{ event: NotificationEvent, label: string }> = [
    { event: "new", label: "A new device is found" },
    { event: "deleted", label: "A device is deleted" },
    { event: "offline", label: "A known device has been offline for some hours" },
    { event: "returned", label: "A device is back, after a notification that it was offline" },
    { event: "scanning", label: "A network can't be scanned, or works again" },
    { event: "ip-changed", label: "A device that is already listed has a new IP address" },
]

const path = "/api/notifications"

function State(props: { on: boolean }): JSX.Element {
    return (
        <p>
            {props.on ? "On, through your " : "Off, as there is no address of an "}
            <a href="https://github.com/caronc/apprise-api" target="_blank" rel="noreferrer">Apprise</a> server.
        </p>
    )
}

// What somebody sees who may only look.
function Summary(props: { settings: NotificationSettings }): JSX.Element {
    const wanted = (): string[] => events.filter(({ event }) => props.settings.events.includes(event)).map(({ label }) => label)
    return (
        <>
            <State on={props.settings.on} />
            <ul class="labels"><For each={wanted()} fallback={<li class="quiet">About nothing</li>}>{label => <li>{label}</li>}</For></ul>
            <dl class="details">
                <div><dt>Hours offline before a notification</dt><dd>{props.settings.offlineHours}</dd></div>
                <div><dt>Apprise tag</dt><dd>{props.settings.tag === "" ? "None" : props.settings.tag}</dd></div>
            </dl>
        </>
    )
}

// "initial": what is being typed is only replaced by saving it.
function SettingsForm(props: { initial: NotificationSettings }): JSX.Element {
    const [on, setOn] = createSignal(props.initial.on)
    const [chosen, setChosen] = createSignal(props.initial.events)
    const [hours, setHours] = createSignal(props.initial.offlineHours)
    const [tag, setTag] = createSignal(props.initial.tag)
    const [address, setAddress] = createSignal("")
    const [busy, setBusy] = createSignal(false)
    const [message, setMessage] = createSignal("")
    const [problem, setProblem] = createSignal("")

    const choose = (event: NotificationEvent, wanted: boolean): void => {
        setChosen(wanted ? [...chosen(), event] : chosen().filter(one => one !== event))
    }
    const run = async (action: () => Promise<string>): Promise<void> => {
        setBusy(true)
        setMessage("")
        setProblem("")
        try {
            setMessage(await action())
        } catch (error) {
            setProblem(messageOf(error))
        }
        setBusy(false)
    }
    // Without an address, the saved one is meant
    const destination = (): { tag: string, url?: string } => {
        const typed = address().trim()
        return { tag: tag(), ...typed === "" ? {} : { url: typed } }
    }
    const save = (event: SubmitEvent): void => {
        event.preventDefault()
        const body = { events: chosen(), offlineHours: hours(), ...destination() }
        void run(async () => {
            const saved = await patch<NotificationSettings>(path, body)
            setOn(saved.on)
            setTag(saved.tag)
            setAddress("")
            return "Saved."
        })
    }
    const turnOff = async (): Promise<string> => {
        setOn((await patch<NotificationSettings>(path, { url: "" })).on)
        return "The address was removed."
    }
    // Tries what is in the form, saved or not
    const test = (): void => {
        const body = destination()
        void run(async () => {
            await change("POST", `${path}/test`, body)
            return "Apprise accepted it."
        })
    }
    return (
        <form onSubmit={save}>
            <State on={on()} />
            <fieldset class="fields">
                <div role="group" aria-label="Notify when">
                    <For each={events}>
                        {({ event, label }) => (
                            <label class="option">
                                <input type="checkbox" checked={chosen().includes(event)} onChange={change => { choose(event, change.currentTarget.checked) }} />{label}
                            </label>
                        )}
                    </For>
                </div>
                <Field label="Hours offline before a notification">
                    {id => <input id={id} type="number" min="1" max="8760" required value={hours()} onInput={event => setHours(event.currentTarget.valueAsNumber)} />}
                </Field>
                <Field label="Apprise address">
                    {id => (
                        <input
                            id={id} maxlength="2000" autocomplete="off" spellcheck={false} value={address()} onInput={event => setAddress(event.currentTarget.value)}
                            placeholder={on() ? "Saved, and never shown. Type another to replace it" : "http://127.0.0.1:8000/notify/lancensus"}
                        />
                    )}
                </Field>
                <Field label="Apprise tag">
                    {id => <input id={id} maxlength="200" autocomplete="off" placeholder="None: services without a tag" value={tag()} onInput={event => setTag(event.currentTarget.value)} />}
                </Field>
            </fieldset>
            <p class="quiet">For embeds in Discord, add <code>?format=markdown</code> to the <code>discord://</code> address in Apprise. A device can be muted from its own page.</p>
            <div class="tool">
                <button type="submit" class="main" disabled={busy()}>Save</button>
                <Show when={on() || address().trim() !== ""}>
                    <button type="button" disabled={busy()} onClick={test}>Send a test</button>
                </Show>
                <Show when={on()}>
                    <button type="button" disabled={busy()} onClick={() => void run(turnOff)}>Remove the address</button>
                </Show>
                <span class="quiet" role="status">{message()}</span>
                <Problem text={problem()} />
            </div>
        </form>
    )
}

export function Notifications(): JSX.Element {
    const [settings, setSettings] = createSignal<NotificationSettings>()
    const [problem, setProblem] = createSignal("")
    onMount(() => {
        get<NotificationSettings>(path).then(setSettings, (error: unknown) => setProblem(messageOf(error)))
    })
    return (
        <section class="panel">
            <h2>Notifications</h2>
            <Problem text={problem()} />
            <Show when={settings()}>{found => <Show when={mayEdit()} fallback={<Summary settings={found()} />}><SettingsForm initial={found()} /></Show>}</Show>
        </section>
    )
}
