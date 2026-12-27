// A button that opens a list to choose from, with labels in their colours. The browser's own menus can't draw those, nor choose several without Ctrl.
import { createSignal, createUniqueId, Index, Show, type JSX, type ParentProps } from "solid-js"
import type { Option } from "../devices"
import { Icon } from "../icons"
import { LabelPill } from "../parts"

const HIGHEST = 320
const WIDEST = 300 // as in style.css
const GAP = 4
const EDGE = 8
const TYPING = 700 // milliseconds between two letters of a name. A space is one of them then, and otherwise chooses

type PickProps = ParentProps<{
    label: string
    name?: string // to find its button in a form
    text: string // what is chosen, for a screen reader
    options: Option[]
    chosen: string[]
    several?: boolean // the list then stays open
    class?: string
    tip?: string | undefined
    onPick(value: string): void
}>

function isLetter(event: KeyboardEvent): boolean {
    return event.key.length === 1 && !event.ctrlKey && !event.metaKey && !event.altKey
}

export function Pick(props: PickProps): JSX.Element {
    let button: HTMLButtonElement | undefined
    let list: HTMLDivElement | undefined
    const id = createUniqueId()
    const [open, setOpen] = createSignal(false)
    let typed = ""
    let typedAt = 0

    const rows = (): HTMLElement[] => [...list?.querySelectorAll<HTMLElement>("[role=option]") ?? []]
    const isChosen = (value: string): boolean => props.chosen.includes(value) || (value === "" && props.chosen.length === 0)

    // Below the button, or above it if there is more room. It scrolls with the page
    const place = (): void => {
        const box = button?.getBoundingClientRect()
        if (!box || !list) {
            return
        }
        const { clientWidth, clientHeight } = document.documentElement
        const [above, below] = [box.top - GAP - EDGE, clientHeight - box.bottom - GAP - EDGE]
        const isBelow = below >= Math.min(HIGHEST, above)
        const fitsRight = box.left + WIDEST + EDGE <= clientWidth
        Object.assign(list.style, {
            top: isBelow ? `${String(box.bottom + scrollY + GAP)}px` : "auto",
            bottom: isBelow ? "auto" : `${String(clientHeight - box.top - scrollY + GAP)}px`,
            left: fitsRight ? `${String(box.left)}px` : "auto",
            right: fitsRight ? "auto" : `${String(Math.max(EDGE, clientWidth - box.right))}px`,
            minWidth: `${String(Math.min(Math.max(box.width, 180), WIDEST))}px`,
            maxHeight: `${String(Math.min(HIGHEST, isBelow ? below : above))}px`,
        })
    }
    // Of a row that is no label: all of them, none, which looks as a missing label does on a device's page, or a network
    const styleOf = (value: string): string => {
        if (value === "" && props.several === true) {
            return "all"
        }
        return value === "" || value === "none" ? "unset" : "plain"
    }
    const pick = (value: string): void => {
        props.onPick(value)
        if (props.several !== true) {
            list?.hidePopover() // which also moves the focus back to the button
        }
    }
    // The next row, from the one with the focus, that starts with what was typed in quick succession
    const find = (key: string): HTMLElement | undefined => {
        const now = Date.now()
        typed = now - typedAt < TYPING ? typed + key.toLowerCase() : key.toLowerCase()
        typedAt = now
        const all = rows()
        const from = all.findIndex(row => row === document.activeElement) + (typed.length === 1 ? 1 : 0)
        return [...all.slice(from), ...all.slice(0, from)].find(row => row.textContent.trim().toLowerCase().startsWith(typed))
    }
    const chooses = (event: KeyboardEvent): boolean => event.key === "Enter" || (event.key === " " && Date.now() - typedAt >= TYPING)
    const press = (event: KeyboardEvent): void => {
        const all = rows()
        const at = all.findIndex(row => row === document.activeElement)
        const to = { ArrowDown: Math.min(at + 1, all.length - 1), ArrowUp: Math.max(at - 1, 0), Home: 0, End: all.length - 1 }[event.key]
        if (event.key === "Tab") {
            list?.hidePopover() // and the browser goes on from the button
        } else if (to !== undefined) {
            event.preventDefault()
            all[to]?.focus()
        } else if (chooses(event)) {
            event.preventDefault()
            all[at]?.click()
        } else if (isLetter(event)) {
            event.preventDefault() // a space would scroll
            find(event.key)?.focus()
        }
    }
    return (
        <>
            <button
                ref={button} type="button" name={props.name} class={props.class ?? "pick"} classList={{ active: props.several === true && props.chosen.length > 0 }}
                aria-label={`${props.label}: ${props.text}`} aria-haspopup="listbox" aria-expanded={open()} data-tip={props.tip} popovertarget={id}
            >
                {props.children}
            </button>
            <div
                ref={list} id={id} popover="auto" class="panel pick-list" role="listbox" aria-label={props.label} aria-multiselectable={props.several === true}
                onKeyDown={press}
                onBeforeToggle={event => {
                    if (event.newState === "open") {
                        setOpen(true)
                        place()
                    }
                }}
                onToggle={event => {
                    if (event.newState === "open") {
                        (rows().find(row => row.ariaSelected === "true") ?? rows()[0])?.focus()
                    } else {
                        setOpen(false) // only now, as the browser moves the focus back from the rows
                    }
                }}
            >
                <Show when={open()}>
                    <Index each={props.options}>
                        {option => (
                            <div role="option" tabindex="-1" aria-selected={isChosen(option().value)} onClick={() => { pick(option().value) }}>
                                <span class="pick-mark"><Show when={isChosen(option().value)}><Icon name="check" /></Show></span>
                                <Show when={option().look} fallback={<span class={`pill label ${styleOf(option().value)}`} data-cut>{option().label}</span>}>{look => <LabelPill label={look()} icon={look().icon} />}</Show>
                            </div>
                        )}
                    </Index>
                </Show>
            </div>
        </>
    )
}
