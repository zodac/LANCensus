// The sidebar's edge, which can be dragged, and the button that leaves only its icons. The browser remembers both.
import { createSignal, type JSX } from "solid-js"
import { Icon } from "./icons"
import { remember, remembered } from "./storage"

const KEY = "lancensus.sidebar"
const COLLAPSED_KEY = "lancensus.sidebar-collapsed"
const NARROWEST = 180 // still fits everything
const WIDEST = 400
const USUAL = NARROWEST
const STEP = 16

function clamp(width: number): number {
    return Math.round(Math.min(Math.max(width, NARROWEST), WIDEST))
}

const [sidebarWidth, setWidth] = createSignal(clamp(Number(remembered(KEY) ?? USUAL) || USUAL))
export { sidebarWidth }

function rememberWidth(): void {
    remember(KEY, String(sidebarWidth()))
}

export const [sidebarCollapsed, setCollapsed] = createSignal(remembered(COLLAPSED_KEY) === "true")

export function CollapseButton(): JSX.Element {
    const label = (): string => sidebarCollapsed() ? "Expand the sidebar" : "Collapse the sidebar"
    const toggle = (): void => {
        setCollapsed(!sidebarCollapsed())
        remember(COLLAPSED_KEY, String(sidebarCollapsed()))
    }
    return (
        <button type="button" class="plain collapse-button" data-tip={label()} onClick={toggle}>
            <Icon name="chevron-left" /><span class="hidden">{label()}</span>
        </button>
    )
}

export function Splitter(): JSX.Element {
    const change = (width: number): void => {
        setWidth(clamp(width))
        rememberWidth()
    }
    const press = (event: KeyboardEvent): void => {
        const width = { ArrowLeft: sidebarWidth() - STEP, ArrowRight: sidebarWidth() + STEP, Home: NARROWEST, End: WIDEST }[event.key]
        if (width !== undefined) {
            event.preventDefault()
            change(width)
        }
    }
    return (
        <div
            class="splitter" role="separator" tabindex="0" data-tip="Drag to resize, or double-click to reset"
            aria-label="Sidebar width" aria-orientation="vertical" aria-controls="sidebar"
            aria-valuemin={NARROWEST} aria-valuemax={WIDEST} aria-valuenow={sidebarWidth()}
            onKeyDown={press}
            onDblClick={() => { change(USUAL) }}
            onMouseDown={event => { event.preventDefault() }} // or the browser drags the link that the wider sidebar puts there
            onPointerDown={event => {
                if (event.button === 0) {
                    event.currentTarget.setPointerCapture(event.pointerId)
                }
            }}
            onPointerMove={event => {
                if (event.currentTarget.hasPointerCapture(event.pointerId)) {
                    setWidth(clamp(event.clientX))
                }
            }}
            onLostPointerCapture={rememberWidth}
        />
    )
}
