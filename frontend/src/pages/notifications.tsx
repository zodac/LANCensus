// The notification settings: where they go, and what they are about.
import { createSignal, For, onMount, Show, type JSX } from "solid-js"
import { change, get, patch, type NotificationEvent, type NotificationSettings } from "../api"
import { messageOf } from "../format"
import { Collapsible, createAction, Field, Problem } from "../parts"
import { refresh } from "../state"

const events: Array<{ event: NotificationEvent, label: string }> = [
    { event: "new", label: "A new device is found" },
    { event: "deleted", label: "A device is deleted" },
    { event: "offline", label: "A device that isn't new has been offline for some hours" },
    { event: "returned", label: "A device is back, after a notification that it was offline" },
    { event: "scanning", label: "A network can't be scanned, or works again" },
    { event: "ip-changed", label: "A device that is already listed has a new IP address" },
]

const path = "/api/notifications"

// "initial": what is being typed is only replaced by saving it.
function SettingsForm(props: { initial: NotificationSettings }): JSX.Element {
    const [saved, setSaved] = createSignal(props.initial)
    const [chosen, setChosen] = createSignal(props.initial.events)
    const [hours, setHours] = createSignal(props.initial.offlineHours)
    const [tag, setTag] = createSignal(props.initial.tag)
    const [address, setAddress] = createSignal(props.initial.url)
    const off = (): boolean => address().trim() === ""
    const changed = (): boolean => address().trim() !== saved().url || tag().trim() !== saved().tag || hours() !== saved().offlineHours
        || events.some(({ event }) => chosen().includes(event) !== saved().events.includes(event))
    const { busy, run, Outcome } = createAction()

    const choose = (event: NotificationEvent, wanted: boolean): void => {
        setChosen(wanted ? [...chosen(), event] : chosen().filter(one => one !== event))
    }
    const save = (event: SubmitEvent): void => {
        event.preventDefault()
        const body = { events: chosen(), offlineHours: hours(), url: address(), tag: tag() }
        void run(async () => {
            const now = await patch<NotificationSettings>(path, body)
            setSaved(now)
            setTag(now.tag)
            setAddress(now.url)
            void refresh("status") // a device's page only offers to mute it if there is an address
            return "Saved"
        })
    }
    // Tries what is in the form, saved or not
    const test = (): void => {
        const body = { url: address(), tag: tag() }
        void run(async () => {
            await change("POST", `${path}/test`, body)
            return "Notification successfully sent"
        })
    }
    return (
        <form onSubmit={save}>
            <fieldset class="fields">
                <Field label="Apprise address">
                    {id => (
                        <input
                            id={id} maxlength="2000" autocomplete="off" spellcheck={false} value={address()} onInput={event => setAddress(event.currentTarget.value)}
                            placeholder="None: notifications are off"
                        />
                    )}
                </Field>
            </fieldset>
            {/* Without an address there is nothing to choose */}
            <fieldset class="fields" disabled={off()}>
                <Collapsible title="Events" chosen={chosen().length} total={events.length}>
                    <div role="group" aria-label="Notify when">
                        <For each={events}>
                            {({ event, label }) => (
                                <label class="option">
                                    <input type="checkbox" checked={chosen().includes(event)} onChange={change => { choose(event, change.currentTarget.checked) }} />{label}
                                </label>
                            )}
                        </For>
                    </div>
                </Collapsible>
                <Field label="Hours offline before a notification">
                    {id => <input id={id} type="number" min="1" max="8760" required value={hours()} onInput={event => setHours(event.currentTarget.valueAsNumber)} />}
                </Field>
                <Field label="Apprise tag">
                    {id => <input id={id} maxlength="200" autocomplete="off" placeholder="None" value={tag()} onInput={event => setTag(event.currentTarget.value)} />}
                </Field>
            </fieldset>
            <div class="tool">
                <button type="submit" class="main" disabled={busy() || !changed()}>Save</button>
                <Show when={!off()}>
                    <button type="button" disabled={busy()} onClick={test}>Send a test</button>
                </Show>
                <Outcome />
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
            <Show when={settings()}>{found => <SettingsForm initial={found()} />}</Show>
        </section>
    )
}
