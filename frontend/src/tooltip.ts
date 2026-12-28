// The app's only tooltip, as the browser's own is small, slow, and missing on a phone and from the keyboard. An element with `data-tip` has that
// text. One with `data-cut` has its own text, and only while that is cut short.

import { textWidth } from "./text-width"

const DELAY = 300
const GAP = 6
const EDGE = 8
const ARROW = 20 // what a menu's arrow takes of its width, at most

type Field = HTMLInputElement | HTMLSelectElement

const box = document.createElement("div")

let owner: Element | undefined // whose text is shown, or will be after the delay
let pointerX: number | undefined // none if the keyboard's focus shows it
let timer: ReturnType<typeof setTimeout> | undefined
let touched = false

const isField = (element: Element): element is Field => element instanceof HTMLInputElement || element instanceof HTMLSelectElement

function fieldText(field: Field): string {
    if (field instanceof HTMLSelectElement) {
        return field.selectedOptions[0]?.text ?? ""
    }
    return field.value === "" ? field.placeholder : field.value
}

function fieldTextWidth(field: Field, style: CSSStyleDeclaration): number {
    return textWidth(fieldText(field), `${style.fontWeight} ${style.fontSize} ${style.fontFamily}`) + (field instanceof HTMLSelectElement ? ARROW : 0)
}

function contentWidth(element: Element): number {
    const range = document.createRange()
    range.selectNodeContents(element)
    return range.getBoundingClientRect().width
}

function isCut(element: Element): boolean {
    const style = getComputedStyle(element)
    const sides = [style.paddingLeft, style.paddingRight, style.borderLeftWidth, style.borderRightWidth]
    const room = element.getBoundingClientRect().width - sides.reduce((sum, side) => sum + (parseFloat(side) || 0), 0)
    return (isField(element) ? fieldTextWidth(element, style) : contentWidth(element)) > room + 0.1
}

function textOf(element: Element): string {
    const tip = element.getAttribute("data-tip")
    if (tip !== null) {
        return tip
    }
    if (!isCut(element)) {
        return ""
    }
    return isField(element) ? fieldText(element) : element.textContent
}

// A text for the whole wins over a part's that is cut short, as it says more.
function tippedAt(target: EventTarget | null): Element | undefined {
    return target instanceof Element ? target.closest("[data-tip]") ?? target.closest("[data-cut]") ?? undefined : undefined
}

// Below the element, or above it if there is no room. The bars of an uptime are wide, so theirs is at the mouse.
function place(element: Element): void {
    const around = element.getBoundingClientRect()
    const { width, height } = box.getBoundingClientRect()
    const middle = element instanceof SVGElement && pointerX !== undefined ? pointerX : around.left + around.width / 2
    const below = around.bottom + GAP
    const left = Math.max(EDGE, Math.min(middle - width / 2, document.documentElement.clientWidth - width - EDGE))
    const top = below + height + EDGE > innerHeight ? Math.max(EDGE, around.top - GAP - height) : below
    box.style.left = `${String(left)}px`
    box.style.top = `${String(top)}px`
}

const changes = new MutationObserver(show)

function hide(): void {
    clearTimeout(timer)
    changes.disconnect()
    if (owner?.getAttribute("aria-describedby") === box.id) {
        owner.removeAttribute("aria-describedby")
    }
    owner = undefined
    if (box.matches(":popover-open")) {
        box.hidePopover()
    }
    box.textContent = ""
}

function show(): void {
    const text = owner?.isConnected === true ? textOf(owner) : ""
    if (!owner || text === "") {
        hide()
        return
    }
    box.textContent = text
    if (!box.matches(":popover-open")) {
        box.showPopover()
        changes.observe(owner, { attributeFilter: ["data-tip"] })
        // Not if it would only repeat the element's name
        if (owner.hasAttribute("data-tip") && owner.getAttribute("aria-label") !== text && !owner.hasAttribute("aria-describedby")) {
            owner.setAttribute("aria-describedby", box.id)
        }
    }
    place(owner)
}

function showFor(element: Element): void {
    hide()
    owner = element
    pointerX = undefined
    show()
}

function onPointerOver(event: PointerEvent): void {
    const element = tippedAt(event.target)
    if (event.pointerType === "touch" || element === owner) {
        return
    }
    hide()
    if (element) {
        owner = element
        pointerX = event.clientX
        timer = setTimeout(show, DELAY)
    }
}

function onPointerMove(event: PointerEvent): void {
    if (owner instanceof SVGElement && event.pointerType !== "touch") {
        pointerX = event.clientX
        if (box.matches(":popover-open")) {
            place(owner)
        }
    }
}

function onFocus(event: FocusEvent): void {
    const element = event.target instanceof Element && event.target.matches(":focus-visible:not(.unmarked)") ? tippedAt(event.target) : undefined
    if (element) {
        hide()
        owner = element
        pointerX = undefined
        timer = setTimeout(show) // not at once: the focus can move while another popover opens or closes, when none can be shown
    }
}

// A finger can't hover, so it taps a text that is cut short, or an icon with `data-tap`. That does nothing else, such as opening the row's device, unless it is on a control.
function onClick(event: MouseEvent): void {
    const element = tippedAt(event.target)
    if (touched && element?.closest("a, button, input, select, label, summary, .label-choice") === null && (element.hasAttribute("data-tap") || isCut(element))) {
        event.stopPropagation()
        showFor(element)
    }
}

// Reaching an element with the keyboard can scroll, and the mouse can still be on the same one afterwards.
function onScroll(): void {
    if (owner && pointerX === undefined) {
        place(owner)
    } else if (owner) {
        const element = owner
        const x = pointerX
        hide()
        owner = element
        pointerX = x
        timer = setTimeout(() => {
            if (element.matches(":hover")) {
                show()
            } else {
                hide()
            }
        }, DELAY)
    }
}

export function startTooltips(): void {
    box.id = "tooltip"
    box.className = "tooltip"
    box.role = "tooltip"
    box.popover = "manual" // above everything, also an open dialog
    document.body.append(box)
    document.addEventListener("pointerover", onPointerOver)
    document.addEventListener("pointermove", onPointerMove)
    document.documentElement.addEventListener("pointerleave", hide)
    document.addEventListener("pointerdown", event => {
        touched = event.pointerType === "touch"
        hide()
    }, { capture: true })
    document.addEventListener("click", onClick, { capture: true })
    document.addEventListener("focusin", onFocus)
    document.addEventListener("focusout", hide)
    document.addEventListener("input", hide)
    document.addEventListener("keydown", event => {
        if (event.key === "Escape") {
            hide()
        }
    })
    window.addEventListener("scroll", onScroll, { capture: true, passive: true })
    window.addEventListener("resize", hide)
}
