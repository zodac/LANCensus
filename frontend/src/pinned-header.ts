// Keeps a table's header in the window while the page scrolls past the table. The style sheet does that where the whole table fits. One that scrolls
// sideways would only keep it at the top of its own box, so there the header is moved instead.
import { onCleanup, onMount } from "solid-js"

export function pinHeader(boxOf: () => HTMLElement | undefined): void {
    onMount(() => {
        const box = boxOf()
        const table = box?.querySelector("table")
        const header = table?.tHead
        if (!box || !table || !header) {
            return
        }
        const place = (): void => {
            const fits = box.classList.contains("fits")
            const furthest = Math.max(0, table.offsetHeight - header.offsetHeight)
            const by = fits ? 0 : Math.min(Math.max(0, -box.getBoundingClientRect().top - box.clientTop), furthest)
            header.style.translate = by > 0 ? `0 ${String(by)}px` : ""
        }
        const watcher = new ResizeObserver(() => {
            box.classList.toggle("fits", table.offsetWidth <= box.clientWidth)
            place()
        })
        watcher.observe(box)
        watcher.observe(table)
        window.addEventListener("scroll", place, { passive: true })
        onCleanup(() => {
            watcher.disconnect()
            window.removeEventListener("scroll", place)
        })
    })
}
