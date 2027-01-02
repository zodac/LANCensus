// The notification settings: where they go, and what they are about.
import { createSignal, For, Show, type JSX } from "solid-js"
import { change, patch, type NotificationEvent, type NotificationSettings } from "../api"
import { Collapsible, createAction, LoadedPanel } from "../parts"
import { createChosen, createSaver, type Saver } from "../saving"
import { refresh } from "../state"
import { createField, InPlace, Pencil, type Source, type TextField } from "./text-field"

const events: Array<{ event: NotificationEvent, label: string }> = [
    { event: "new", label: "A new device is found" },
    { event: "deleted", label: "A device is deleted" },
    { event: "offline", label: "A device that isn't new has been offline for some hours" },
    { event: "returned", label: "A device is back, after a notification that it was offline" },
    { event: "scanning", label: "A network can't be scanned, or works again" },
    { event: "ip-changed", label: "A device that is already listed has a new IP address" },
]

const path = "/api/notifications"

interface SettingProps {
    title: string
    field: TextField
    text: string // empty: there is none
    label?: string // if the title is too short to say it
    add?: string // what an empty one invites to
    placeholder?: string // if it isn't that
    longest?: number
    digits?: boolean
    disabled?: boolean
}

// As the boxes on a device's page
function Setting(props: SettingProps): JSX.Element {
    const label = (): string => props.label ?? props.title
    const empty = (): string => props.disabled === true ? "None" : props.add ?? ""
    const click = (): void => {
        if (props.disabled !== true) {
            props.field.clicked()
        }
    }
    return (
        <div classList={{ off: props.disabled === true }}>
            <dt class="with-pencil">{props.title}<Show when={props.disabled !== true}><Pencil of={label()} field={props.field} /></Show></dt>
            <dd>
                <Show
                    when={props.field.editing()}
                    fallback={<span classList={{ editable: props.disabled !== true, quiet: props.text === "" }} onClick={click}>{props.text === "" ? empty() : props.text}</span>}
                >
                    <InPlace label={label()} field={props.field} placeholder={props.placeholder ?? empty()} longest={props.longest} digits={props.digits} />
                </Show>
            </dd>
        </div>
    )
}

// What is saved, which nothing but this page changes
function Settings(props: { initial: NotificationSettings, saver: Saver }): JSX.Element {
    const [saved, setSaved] = createSignal(props.initial)
    const off = (): boolean => saved().url === ""
    const send = async (changed: Partial<NotificationSettings>): Promise<void> => {
        setSaved(await patch<NotificationSettings>(path, changed))
        void refresh("status") // a device's page only offers to mute it if there is an address
    }
    const save = async (changed: Partial<NotificationSettings>): Promise<boolean> => await props.saver.save(async () => { await send(changed) })
    const address = createField((): Source => ({ text: saved().url, save: async url => await save({ url }) }))
    const tag = createField((): Source => ({ text: saved().tag, save: async text => await save({ tag: text }) }))
    const hours = createField((): Source => ({
        text: String(saved().offlineHours),
        // The server would take what isn't a number for no change
        save: async text => await save({ offlineHours: /^\d+$/.test(text) ? Number(text) : 0 }),
    }))
    const [chosen, setChosen] = createChosen(
        props.initial.events,
        async one => await props.saver.save(one),
        async wanted => { await send({ events: wanted }) },
    )
    const choose = (event: NotificationEvent, wanted: boolean): void => {
        setChosen(wanted ? [...chosen(), event] : chosen().filter(one => one !== event))
    }
    const { busy, run, Outcome } = createAction()
    // Clicking this leaves the field, so what is typed there may not be saved yet
    const test = (): void => {
        const body = { url: address.editing() ? address.text() : saved().url, tag: tag.editing() ? tag.text() : saved().tag }
        void run(async () => {
            await change("POST", `${path}/test`, body)
            return "Notification successfully sent"
        })
    }
    return (
        <>
            <dl class="facts notification-settings">
                <Setting title="Apprise address" field={address} text={saved().url} add="Add an address" placeholder="https://apprise.example.com:8000/notify/key" longest={2000} />
                {/* Without an address there is nothing to choose */}
                <Setting title="Hours offline" label="Hours offline before a notification" field={hours} text={String(saved().offlineHours)} placeholder="24" longest={4} digits disabled={off()} />
                <Setting title="Apprise tag" field={tag} text={saved().tag} add="Add a tag" disabled={off()} />
            </dl>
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
            </fieldset>
            <Show when={!off()}>
                <div class="tool">
                    <button type="button" disabled={busy()} onClick={test}>Send a test</button>
                    <Outcome />
                </div>
            </Show>
        </>
    )
}

export function Notifications(): JSX.Element {
    const saver = createSaver()
    return (
        <LoadedPanel<NotificationSettings> title="Notifications" path={path} outcome={<saver.Outcome />}>
            {found => <Settings initial={found} saver={saver} />}
        </LoadedPanel>
    )
}
