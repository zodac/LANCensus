// A text that is edited where it is shown, such as a device's name or a setting.
import { createSignal, Show, type JSX } from "solid-js"
import type { Device } from "../api"
import { Icon } from "../icons"
import { mayEdit } from "../state"

// Sends what somebody changed, and tells whether that worked.
export type Save = (id: number, changed: object) => Promise<boolean>

export interface PartProps {
    device: Device
    save: Save
}

type TextKey = "name" | "vendorName" | "dnsName" | "notes"

// What is edited, as it is when somebody starts
export interface Source {
    text: string
    save(text: string): Promise<boolean>
}

export interface TextField {
    editing(): boolean
    text(): string
    busy(): boolean
    start(): void
    clicked(): void
    type(text: string): void
    save(): void
    cancel(): void
    input(element: TypedIn): void
    pencil(element: HTMLButtonElement): void
}

type TypedIn = HTMLInputElement | HTMLTextAreaElement

// A text that becomes a field when it is clicked, and is saved when somebody leaves the field. A refresh doesn't touch what is being typed. It stays
// open if it can't be saved.
export function createField(source: () => Source, clean = (text: string): string => text.trim()): TextField {
    const [draft, setDraft] = createSignal<string>()
    const [busy, setBusy] = createSignal(false)
    let began: Source | undefined
    let input: TypedIn | undefined
    let pencil: HTMLButtonElement | undefined
    const start = (): void => {
        if (!mayEdit() || draft() !== undefined) {
            return
        }
        began = source()
        setDraft(began.text)
        input?.focus()
        if (input?.type !== "number") { // which has no cursor to place
            input?.setSelectionRange(began.text.length, began.text.length)
        }
    }
    // The focus only goes back to the pencil if it isn't somewhere else already, and without a ring or tooltip until the next key, as nobody chose it
    const stop = (): void => {
        const focused = (input?.closest(".several") ?? input)?.contains(document.activeElement) === true
        setDraft(undefined)
        if (focused) {
            pencil?.classList.add("unmarked")
            pencil?.focus()
        }
    }
    const finish = async (): Promise<void> => {
        const typed = draft()
        if (typed === undefined || began === undefined || busy()) {
            return
        }
        const text = clean(typed)
        if (text !== began.text) {
            setBusy(true)
            const saved = await began.save(text)
            setBusy(false)
            if (!saved) {
                return
            }
        }
        stop()
    }
    return {
        editing: () => draft() !== undefined,
        text: () => draft() ?? "",
        busy,
        start,
        // Not after selecting the text, which is for copying it
        clicked: (): void => {
            if (getSelection()?.isCollapsed !== false) {
                start()
            }
        },
        type: setDraft,
        save: () => void finish(),
        cancel: (): void => {
            if (!busy()) {
                stop()
            }
        },
        input: (element): void => { input = element },
        pencil: (element): void => { pencil = element },
    }
}

// A text of the device that the page shows at that moment.
export function createTextField(props: PartProps, key: TextKey): TextField {
    const source = (): Source => {
        const id = props.device.id
        return { text: props.device[key], save: async text => await props.save(id, { [key]: text }) }
    }
    return key === "notes" ? createField(source, text => text) : createField(source)
}

// Starts editing the text that it is next to, and is the button to save it meanwhile.
export function Pencil(props: { of: string, field: TextField }): JSX.Element {
    const label = (): string => `${props.field.editing() ? "Save" : "Edit"} ${props.of}`
    // The field would lose the focus and be saved, and the click would then edit it again
    const press = (event: MouseEvent): void => {
        if (props.field.editing()) {
            event.preventDefault()
        }
    }
    const click = (event: MouseEvent): void => {
        if (event.detail > 1) {
            return // a double click would undo what the first did
        }
        if (props.field.editing()) {
            props.field.save()
        } else {
            props.field.start()
        }
    }
    return (
        <Show when={mayEdit()}>
            <button
                ref={element => { props.field.pencil(element) }} type="button" class="plain pencil"
                aria-label={label()} data-tip={label()} onMouseDown={press} onClick={click}
            >
                <Icon name={props.field.editing() ? "save" : "pencil"} />
            </button>
        </Show>
    )
}

// Another window or tab takes the focus too, but the field is then still the page's active element
export function hasLeft(event: FocusEvent & { currentTarget: HTMLElement }): boolean {
    return !event.currentTarget.contains(document.activeElement) && !event.currentTarget.contains(event.relatedTarget as Node | null)
}

interface InPlaceProps {
    label: string
    field: TextField
    placeholder: string
    small?: boolean
    lines?: boolean
    digits?: boolean // a phone shows only those
    longest?: number
}

// Text that is typed where it is shown. The same text, invisible, takes the place that it has without editing, so that nothing around it moves, and
// a click elsewhere still hits what it was aimed at.
export function InPlace(props: InPlaceProps): JSX.Element {
    const press = (event: KeyboardEvent): void => {
        if (event.isComposing) {
            return
        }
        if (event.key === "Escape") {
            props.field.cancel()
        } else if (event.key === "Enter" && props.lines !== true) {
            event.preventDefault() // it would press the pencil, which gets the focus
            props.field.save()
        }
    }
    const leave = (event: FocusEvent & { currentTarget: HTMLElement }): void => {
        if (hasLeft(event)) {
            props.field.save()
        }
    }
    // An empty last line would otherwise have no height
    const shown = (): string => props.field.text() === "" ? props.placeholder : props.field.text().replace(/\n$/, "\n ")
    return (
        <span class="in-place" classList={{ small: props.small === true }}>
            <span aria-hidden="true">{shown()}</span>
            <Show
                when={props.lines} fallback={(
                    <input
                        ref={element => { props.field.input(element) }} data-cut aria-label={props.label} placeholder={props.placeholder} maxlength={props.longest ?? 200} autocomplete="off"
                        inputmode={props.digits === true ? "numeric" : undefined}
                        value={props.field.text()} readOnly={props.field.busy()} onInput={event => { props.field.type(event.currentTarget.value) }} onKeyDown={press} onBlur={leave}
                    />
                )}
            >
                <textarea
                    ref={element => { props.field.input(element) }} aria-label={props.label} placeholder={props.placeholder} maxlength="10000"
                    value={props.field.text()} readOnly={props.field.busy()} onInput={event => { props.field.type(event.currentTarget.value) }} onKeyDown={press} onBlur={leave}
                />
            </Show>
        </span>
    )
}
