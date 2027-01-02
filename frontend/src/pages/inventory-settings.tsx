// Which of the inventory's fields are shown on a device's page, and in which order.
import { For, Show, type JSX } from "solid-js"
import { change, type InventoryFields } from "../api"
import { Icon } from "../icons"
import { Collapsible, LoadedPanel, Problem } from "../parts"
import { createChosen, createSaver, type Saver } from "../saving"
import { tool, WIDE } from "./inventory"

function wideFirst(keys: string[]): string[] {
    return keys.includes(WIDE) ? [WIDE, ...keys.filter(key => key !== WIDE)] : keys
}

function Fields(props: { initial: InventoryFields, saver: Saver }): JSX.Element {
    const [chosen, setChosen] = createChosen(
        wideFirst(props.initial.fields),
        async send => await props.saver.save(send),
        async fields => { await change("PATCH", "/api/inventory/fields", { fields }) },
    )
    // Those that are shown come first, in their order
    const order = (): InventoryFields["available"] => [
        ...chosen().flatMap(key => props.initial.available.filter(field => field.key === key)),
        ...props.initial.available.filter(({ key }) => !chosen().includes(key)),
    ]
    const choose = (box: HTMLInputElement, key: string): void => {
        setChosen(box.checked ? wideFirst([...chosen(), key]) : chosen().filter(one => one !== key))
        box.focus() // which moving it took away
    }
    const step = (button: HTMLElement, key: string, by: -1 | 1): void => {
        const from = chosen().indexOf(key)
        const other = chosen()[from + by]
        if (other !== undefined && other !== WIDE) {
            setChosen(chosen().with(from, other).with(from + by, key))
            button.focus()
        }
    }
    const movable = (): string[] => chosen().filter(key => key !== WIDE)
    return (
        <>
            <Problem text={props.initial.problem} />
            <Collapsible title="Fields" chosen={chosen().length} total={props.initial.available.length}>
                <p class="quiet">Shown on a device's page, in this order</p>
                <ul class="inventory-fields" aria-label="Fields to show">
                    <For each={order()}>
                        {({ key, name }) => (
                            <li classList={{ chosen: chosen().includes(key) }}>
                                <label class="option grow">
                                    <input type="checkbox" checked={chosen().includes(key)} onChange={event => { choose(event.currentTarget, key) }} />{name}
                                </label>
                                <Show when={movable().includes(key)}>
                                    <button
                                        type="button" aria-label={`Move ${name} up`} aria-disabled={movable()[0] === key}
                                        onClick={event => { step(event.currentTarget, key, -1) }}
                                    >
                                        <Icon name="chevron-up" />
                                    </button>
                                    <button
                                        type="button" aria-label={`Move ${name} down`} aria-disabled={movable().at(-1) === key}
                                        onClick={event => { step(event.currentTarget, key, 1) }}
                                    >
                                        <Icon name="chevron-down" />
                                    </button>
                                </Show>
                            </li>
                        )}
                    </For>
                </ul>
            </Collapsible>
        </>
    )
}

// Which fields everybody sees on the page of a device that is linked to an item.
export function InventorySettings(): JSX.Element {
    const saver = createSaver()
    return (
        <LoadedPanel<InventoryFields> title={tool()} path="/api/inventory/fields" outcome={<saver.Outcome />}>
            {found => <Fields initial={found} saver={saver} />}
        </LoadedPanel>
    )
}
