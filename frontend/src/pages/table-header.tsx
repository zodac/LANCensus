// The device list's header: a click sorts, a drag moves a column, and the menu at its end shows, hides and moves them.
import { createSignal, createUniqueId, For, onCleanup, Show, type JSX } from "solid-js"
import { alwaysShown, move, resize, RESIZE_STEP, usualColumns } from "../columns"
import type { Column } from "../devices"
import { Icon } from "../icons"
import { changeView, columns, shownColumns, sort } from "../state"

export const columnLabels: Record<Column, string> = {
    device: "Device Name", deviceType: "Device type", owner: "Owner", room: "Room", ip: "IP address", vendor: "Vendor", status: "Status", uptime: "Uptime (24h)", lastSeen: "Last seen",
}

const DRAG_FROM = 5 // pixels. Less is a click

// The right edge of a header. A finger has no such thin thing to grab, and scrolls the table instead. The keyboard does the same on the header.
function ResizeHandle(props: { column: Column }): JSX.Element {
    let from: { x: number, width: number, least: number } | undefined
    const set = (width?: number, least?: number): void => {
        changeView({ columns: resize(columns(), props.column, width, least) })
    }
    return (
        <span
            class="resize-handle" aria-hidden="true" data-tip="Drag to resize, or double-click to reset"
            onDblClick={() => { set() }}
            onPointerDown={event => {
                event.stopPropagation() // or the column moves
                const header = event.currentTarget.closest("th")
                if (event.button === 0 && header) {
                    event.preventDefault()
                    event.currentTarget.setPointerCapture(event.pointerId)
                    from = { x: event.clientX, ...sizeOf(header) }
                }
            }}
            onPointerMove={event => {
                if (from && event.currentTarget.hasPointerCapture(event.pointerId) && event.clientX !== from.x) {
                    set(from.width + event.clientX - from.x, from.least)
                }
            }}
            onLostPointerCapture={() => { from = undefined }}
        />
    )
}

// How wide a column is, and what its header needs at least.
function sizeOf(header: HTMLElement): { width: number, least: number } {
    const { paddingLeft, paddingRight } = getComputedStyle(header)
    const button = header.querySelector("button")
    return { width: header.getBoundingClientRect().width, least: Math.ceil((button?.offsetWidth ?? 0) + parseFloat(paddingLeft) + parseFloat(paddingRight)) }
}

function resizeByKey(event: KeyboardEvent, column: Column): void {
    const by = event.shiftKey ? { ArrowLeft: -RESIZE_STEP, ArrowRight: RESIZE_STEP }[event.key] : undefined
    const header = (event.currentTarget as Element).closest("th")
    if (by !== undefined && header) {
        event.preventDefault()
        const { width, least } = sizeOf(header)
        changeView({ columns: resize(columns(), column, width + by, least) })
    }
}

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
        // A finger scrolls the table instead
        if (event.pointerType !== "mouse" || event.button !== 0 || !row) {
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
                        class="column" aria-sort={active() ? direction() : undefined}
                        classList={{
                            "dragged": dragged() === column,
                            "drop-before": dropping(index()),
                            "drop-after": index() === shownColumns().length - 1 && dropping(index() + 1),
                        }}
                        onPointerDown={event => { grab(event, column) }}
                    >
                        <button
                            type="button" data-tip="Click to sort, drag to move, or press Shift and an arrow key to resize"
                            onClick={() => { click(column) }} onKeyDown={event => { resizeByKey(event, column) }}
                        >
                            {columnLabels[column]}<span class="arrow" aria-hidden="true">{active() ? (sort().descending ? "▼" : "▲") : ""}</span>
                        </button>
                        <ResizeHandle column={column} />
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
        changeView({ columns: columns().map(one => one.column === column ? { ...one, shown, evenEmpty: shown } : one) })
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
            <button ref={button} type="button" class="columns-button" data-tip="Choose the columns" popovertarget={id}>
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
