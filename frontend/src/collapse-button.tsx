// The button that leaves only the sidebar's icons, which the browser remembers.
import { createSignal, type JSX } from "solid-js"
import { Icon } from "./icons"
import { remember, remembered } from "./storage"

const KEY = "lancensus.sidebar-collapsed"

export const [sidebarCollapsed, setCollapsed] = createSignal(remembered(KEY) === "true")
export const [sidebarToggled, setToggled] = createSignal(false) // since the page was loaded

export function CollapseButton(): JSX.Element {
    const label = (): string => sidebarCollapsed() ? "Expand the sidebar" : "Collapse the sidebar"
    const toggle = (): void => {
        setToggled(true)
        setCollapsed(!sidebarCollapsed())
        remember(KEY, String(sidebarCollapsed()))
    }
    return (
        <button type="button" class="plain collapse-button" data-tip={label()} onClick={toggle}>
            <Icon name="chevron-left" /><span class="hidden">{label()}</span>
        </button>
    )
}
