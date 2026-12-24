// The device list's header: a click sorts, a drag moves a column, and the menu at its end shows, hides and moves them.
import { createSignal, createUniqueId, For, onCleanup, Show, type JSX } from "solid-js"
import { alwaysShown, move, usualColumns } from "../columns"
import type { Column } from "../devices"
import { Icon } from "../icons"
import { changeView, columns, shownColumns, sort } from "../state"

export const columnLabels: Record<Column, string> = {
    device: "Device", owner: "Owner", room: "Room", ip: "IP address", vendor: "Vendor", status: "Status", uptime: "Uptime (24h)", lastSeen: "Last seen",
}

// Hidden on a phone
export function columnClass(column: Column): string {
    return ["device", "ip", "status"].includes(column) ? "" : "wide"
}

const DRAG_FROM = 5 // pixels. Less is a click

export function ColumnHeaders(): JSX.Element {
    const [dragged, setDragged] = createSignal<Column>()
    const [drop, setDrop] = createSignal(0) // the place among the shown columns
    let ignoreClick = false
    let listening: AbortController | undefined
    onCleanup(() => listening?.abort())

    const click = (column: Column): void => {
        if (!ignoreClick) {
            changeView({ sort: { column, descending: sort().column === column && !sort().descending } })
        }
    }
    const grab = (event: PointerEvent, column: Column): void => {
        const row = (event.currentTarget as Element).parentElement
        if (event.button !== 0 || !row) {
            return
        }
        listening?.abort()
        listening = new AbortController()
        const { signal } = listening
        const stop = (): void => {
            listening?.abort()
            setDragged(undefined)
        }
        window.addEventListener("pointermove", moved => {
            if (dragged() === undefined && Math.abs(moved.clientX - event.clientX) < DRAG_FROM) {
                return
            }
            const middles = [...row.querySelectorAll("th.column")].map(cell => cell.getBoundingClientRect()).filter(box => box.width > 0)
                .map(box => box.left + box.width / 2)
            setDrop(middles.filter(middle => middle < moved.clientX).length)
            setDragged(column)
        }, { signal })
        window.addEventListener("pointerup", () => {
            if (dragged() !== undefined) {
                changeView({ columns: move(columns(), column, shownColumns()[drop()]) })
                // The browser may send a click after this, which shouldn't sort
                ignoreClick = true
                setTimeout(() => { ignoreClick = false })
            }
            stop()
        }, { signal })
        window.addEventListener("pointercancel", stop, { signal })
    }
    return (
        <For each={shownColumns()}>
            {(column, index) => {
                const active = (): boolean => sort().column === column
                const direction = (): "ascending" | "descending" => sort().descending ? "descending" : "ascending"
                const dropping = (place: number): boolean => dragged() !== undefined && drop() === place
                return (
                    <th
                        class={`column ${columnClass(column)}`} aria-sort={active() ? direction() : undefined}
                        classList={{
                            "dragged": dragged() === column,
                            "drop-before": dropping(index()),
                            "drop-after": index() === shownColumns().length - 1 && dropping(index() + 1),
                        }}
                        onPointerDown={event => { grab(event, column) }}
                    >
                        <button type="button" title="Click to sort, drag to move" onClick={() => { click(column) }}>
                            {columnLabels[column]}<span class="arrow" aria-hidden="true">{active() ? (sort().descending ? "▼" : "▲") : ""}</span>
                        </button>
                    </th>
                )
            }}
        </For>
    )
}

export function ColumnMenu(): JSX.Element {
    let button: HTMLButtonElement | undefined
    let menu: HTMLDivElement | undefined
    const id = createUniqueId()
    const [open, setOpen] = createSignal(false)
    const order = (): Column[] => columns().map(one => one.column)
    const isShown = (column: Column): boolean => shownColumns().includes(column)

    const toggle = (event: ToggleEvent): void => {
        setOpen(event.newState === "open")
        const box = button?.getBoundingClientRect()
        if (box && menu) {
            menu.style.top = `${String(box.bottom + scrollY + 4)}px`
            menu.style.right = `${String(document.documentElement.clientWidth - box.right)}px`
        }
    }
    const show = (column: Column, shown: boolean): void => {
        changeView({ columns: columns().map(one => one.column === column ? { column, shown } : one) })
    }
    const step = (event: MouseEvent, column: Column, by: -1 | 1): void => {
        const to = order().indexOf(column) + by
        if (to >= 0 && to < order().length) {
            changeView({ columns: move(columns(), column, order()[by < 0 ? to : to + 1]) })
            ;(event.currentTarget as HTMLElement).focus() // which moving it took away
        }
    }
    return (
        <>
            <button ref={button} type="button" class="columns-button" title="Choose the columns" popovertarget={id}>
                <Icon name="columns-3-cog" /><span class="hidden">Columns</span>
            </button>
            <div ref={menu} id={id} popover="auto" class="panel column-menu" role="group" aria-label="Columns" onBeforeToggle={toggle}>
                <Show when={open()}>
                    <ul>
                        <For each={order()}>
                            {(column, index) => (
                                <li>
                                    <label class="option grow">
                                        <input
                                            type="checkbox" checked={isShown(column)} disabled={column === alwaysShown}
                                            onChange={event => { show(column, event.currentTarget.checked) }}
                                        />{columnLabels[column]}
                                    </label>
                                    <button type="button" aria-label={`Move ${columnLabels[column]} left`} aria-disabled={index() === 0} onClick={event => { step(event, column, -1) }}>
                                        <Icon name="chevron-up" />
                                    </button>
                                    <button
                                        type="button" aria-label={`Move ${columnLabels[column]} right`} aria-disabled={index() === order().length - 1}
                                        onClick={event => { step(event, column, 1) }}
                                    >
                                        <Icon name="chevron-down" />
                                    </button>
                                </li>
                            )}
                        </For>
                    </ul>
                    <button type="button" class="reset" onClick={() => { changeView({ columns: usualColumns }) }}>Reset</button>
                </Show>
            </div>
        </>
    )
}
