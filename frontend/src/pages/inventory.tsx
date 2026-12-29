// What an inventory of things at home, such as Homebox, has about a device. It is only read. Nothing here is about one tool: the server names it.
import { createEffect, createSignal, For, on, onCleanup, onMount, Show, type JSX } from "solid-js"
import { change, deviceApi, get, post, put, type Device, type InventoryFound, type InventoryItem, type InventoryPhoto } from "../api"
import { displayName, UNNAMED } from "../devices"
import { linkOf, messageOf, price, shorten } from "../format"
import { Icon } from "../icons"
import { Ago, CloseButton, createAction, FormDialog, Problem } from "../parts"
import { mayEdit, refresh as refreshApp, state } from "../state"
import { remember, remembered } from "../storage"

const SEARCH_AFTER = 300
const COLLAPSED_KEY = "lancensus.inventory-collapsed"

// On the page of every device
const [collapsed, setCollapsed] = createSignal(remembered(COLLAPSED_KEY) === "true")

function collapse(wanted: boolean): void {
    setCollapsed(wanted)
    remember(COLLAPSED_KEY, String(wanted))
}

// The name of the tool, as in "Open in Homebox"
export const tool = (): string => state.status?.inventory?.name ?? ""

// Only an item of the tool that is set up counts.
export function isLinked(device: Device): boolean {
    return device.inventory !== "" && device.inventory === state.status?.inventory?.id
}

// In the list of devices
export function ItemLink(props: { item: NonNullable<Device["inventoryItem"]> }): JSX.Element {
    return <a class="inventory-item" data-cut href={props.item.link} target="_blank" rel="noreferrer">{props.item.name === "" ? `Open in ${tool()}` : props.item.name}</a>
}

interface Answer {
    item: InventoryItem | null
}

function photoAddress(device: number, photo: InventoryPhoto, small: boolean): string {
    const address = `${deviceApi(device)}/inventory/photos/${photo.id}`
    // Each photo has at least one of the two
    return (small ? photo.thumbnail : !photo.original) ? `${address}/thumbnail` : address
}

function Picture(props: { address: string, title: string }): JSX.Element {
    const [failed, setFailed] = createSignal(false)
    return (
        <Show when={!failed()} fallback={<span class="no-photo small quiet">Unavailable</span>}>
            <img src={props.address} alt={props.title} loading="lazy" onError={() => setFailed(true)} />
        </Show>
    )
}

// "initial", here and below: only where it starts.
function LinkDialog(props: { device: Device, initialQuery: string, onLinked(item: InventoryItem | null): void, onClose(): void }): JSX.Element {
    const [query, setQuery] = createSignal(props.initialQuery)
    const [found, setFound] = createSignal<InventoryFound[]>()
    const [problem, setProblem] = createSignal("")
    const [chosen, setChosen] = createSignal("")
    let turn = 0
    let timer: ReturnType<typeof setTimeout> | undefined
    const look = async (): Promise<void> => {
        const mine = ++turn
        try {
            const items = await get<InventoryFound[]>(`/api/inventory/items?q=${encodeURIComponent(query().trim())}`)
            if (mine === turn) {
                setFound(items)
                setProblem("")
            }
        } catch (error) {
            if (mine === turn) {
                setProblem(messageOf(error))
            }
        }
    }
    onMount(() => void look())
    onCleanup(() => { clearTimeout(timer) })
    const type = (text: string): void => {
        setQuery(text)
        setChosen("")
        clearTimeout(timer)
        timer = setTimeout(() => void look(), SEARCH_AFTER)
    }
    const link = async (): Promise<void> => {
        props.onLinked((await put<Answer>(`${deviceApi(props.device.id)}/inventory`, { item: chosen() })).item)
    }
    // Enter would link, and not search
    const onKeyDown = (event: KeyboardEvent): void => {
        if (event.key === "Enter") {
            event.preventDefault()
        }
    }
    return (
        <FormDialog title={`Link to an item in ${tool()}`} submit="Link" incomplete={chosen() === ""} onSubmit={link} onClose={props.onClose}>
            <input
                type="search" aria-label={`Search ${tool()}`} placeholder={`Search ${tool()}`} maxlength="100" value={query()} onKeyDown={onKeyDown}
                onInput={event => { type(event.currentTarget.value) }}
            />
            <Problem text={problem()} />
            <div class="merge-list paged" role="radiogroup" aria-label={`Items in ${tool()}`}>
                <For each={found()} fallback={<p class="quiet">{found() ? "No matches" : problem() === "" && "Searching…"}</p>}>
                    {item => (
                        <label class="option">
                            <input type="radio" name="item" checked={item.id === chosen()} onChange={() => { setChosen(item.id) }} />
                            <span><b>{item.name}</b><span class="small quiet">{item.location}</span></span>
                        </label>
                    )}
                </For>
            </div>
        </FormDialog>
    )
}

function PhotoDialog(props: { device: number, photos: InventoryPhoto[], initial: number, onClose(): void }): JSX.Element {
    let dialog: HTMLDialogElement | undefined
    let stage: HTMLDivElement | undefined
    const [index, setIndex] = createSignal(props.initial)
    const photo = (): InventoryPhoto | undefined => props.photos[index()]
    const several = (): boolean => props.photos.length > 1
    const turn = (by: number): void => { setIndex((index() + by + props.photos.length) % props.photos.length) }
    const onKeyDown = (event: KeyboardEvent): void => {
        if (event.key === "ArrowLeft" || event.key === "ArrowRight") {
            turn(event.key === "ArrowLeft" ? -1 : 1)
            stage?.focus() // a button that was used before would get a ring, whichever key it was
        }
    }
    onMount(() => {
        dialog?.showModal()
        stage?.focus() // not the first button
    })
    return (
        <dialog ref={dialog} class="photo-dialog" aria-label="Photo" onClose={() => { props.onClose() }} onKeyDown={onKeyDown}>
            <div class="split">
                <span class="grow photo-title">
                    <span data-cut>{photo()?.title}</span><Show when={photo()?.primary}><span class="quiet">(Primary photo)</span></Show>
                </span>
                <Show when={several()}><span class="quiet">{index() + 1} of {props.photos.length}</span></Show>
                <CloseButton label="Close" onClick={() => dialog?.close()} />
            </div>
            <div ref={stage} tabindex="-1" class="photo-stage">
                <Show when={several()}>
                    <button type="button" class="plain" aria-label="Previous photo" onClick={() => { turn(-1) }}><Icon name="chevron-left" /></button>
                </Show>
                <Show when={photo()} keyed>{shown => <Picture address={photoAddress(props.device, shown, false)} title={shown.title} />}</Show>
                <Show when={several()}>
                    <button type="button" class="plain" aria-label="Next photo" onClick={() => { turn(1) }}><Icon name="chevron-right" /></button>
                </Show>
            </div>
        </dialog>
    )
}

function Photos(props: { device: number, photos: InventoryPhoto[] }): JSX.Element {
    const [open, setOpen] = createSignal<number>()
    return (
        <Show when={props.photos.length > 0}>
            <h3>Photos</h3>
            <ul class="photos" aria-label="Photos">
                <For each={props.photos}>
                    {(photo, index) => (
                        <li>
                            <button type="button" aria-label={`Show ${photo.title}`} onClick={() => setOpen(index())}>
                                <Picture address={photoAddress(props.device, photo, true)} title="" />
                            </button>
                        </li>
                    )}
                </For>
            </ul>
            <Show when={open() !== undefined}>
                <PhotoDialog device={props.device} photos={props.photos} initial={open() ?? 0} onClose={() => setOpen(undefined)} />
            </Show>
        </Show>
    )
}

// The description is always the first, with a row of its own
export const WIDE = "description"

const LONGEST = 64
const LONGEST_PROSE = 255 // of the description and the notes
const LONGEST_TIP = 1000 // the tool has the rest

// The whole text, for the tooltip of one that is cut short
function wholeOf(text: string, longest: number): string | undefined {
    return shorten(text, longest) === text ? undefined : shorten(text, LONGEST_TIP)
}

function Short(props: { text: string, longest?: number }): JSX.Element {
    const longest = (): number => props.longest ?? LONGEST
    return <span data-tip={wholeOf(props.text, longest())}>{shorten(props.text, longest())}</span>
}

function ItemDetails(props: { device: number, item: InventoryItem }): JSX.Element {
    const isWide = (field: { key: string }): boolean => field.key === WIDE
    const isProse = (field: { key: string }): boolean => isWide(field) || field.key === "notes"
    const plain = (): InventoryItem["values"] => props.item.values.filter(({ value }) => linkOf(value) === undefined)
    const links = (): Array<{ name: string, address: string }> => props.item.values.flatMap(({ name, value }) => {
        const address = linkOf(value)
        return address === undefined ? [] : [{ name, address }]
    })
    return (
        <>
            <dl class="details inventory-values">
                <For each={[...plain().filter(isWide), ...plain().filter(field => !isWide(field))]}>
                    {field => <div classList={{ "whole-row": isWide(field) }}><dt><Short text={field.name} /></dt><dd><Short text={price(field.value, field.currency)} longest={isProse(field) ? LONGEST_PROSE : LONGEST} /></dd></div>}
                </For>
            </dl>
            <div class="inventory-parts">
                <Show when={props.item.photos.length > 0 || props.item.documents.length > 0}>
                    <div>
                        <Photos device={props.device} photos={props.item.photos} />
                        <Show when={props.item.documents.length > 0}>
                            <h3>Documents</h3>
                            <ul class="inventory-links">
                                <For each={props.item.documents}>
                                    {found => <li><a href={found.link} target="_blank" rel="noreferrer" data-tip={wholeOf(found.title, LONGEST) ?? `Open in ${tool()}`}>{shorten(found.title, LONGEST)}</a> <span class="small quiet">{found.type}</span></li>}
                                </For>
                            </ul>
                        </Show>
                    </div>
                </Show>
                <Show when={links().length > 0}>
                    <div>
                        <h3>Links</h3>
                        <ul class="inventory-links" aria-label="Links">
                            <For each={links()}>{({ name, address }) => <li><a href={address} target="_blank" rel="noreferrer" data-tip={shorten(address, LONGEST_TIP)}>{shorten(name, LONGEST)}</a></li>}</For>
                        </ul>
                    </div>
                </Show>
            </div>
        </>
    )
}

// Only for who may edit, or a device that has an item.
export function InventoryPanel(props: { device: Device }): JSX.Element {
    const [item, setItem] = createSignal<InventoryItem | null>()
    const [problem, setProblem] = createSignal("")
    const [linking, setLinking] = createSignal(false)
    const { busy, run, Outcome } = createAction()
    const path = (): string => `${deviceApi(props.device.id)}/inventory`
    let shown = ""
    // Also if somebody else links or unlinks the device meanwhile
    createEffect(on([path, (): boolean => isLinked(props.device)], ([address, linked]): void => {
        if (address === shown && item() !== undefined && linked === (item() !== null)) {
            return
        }
        shown = address
        setProblem("")
        if (!linked) {
            setItem(null)
            return
        }
        setItem(undefined)
        get<Answer>(address).then(found => {
            if (address === path() && isLinked(props.device)) {
                setItem(found.item)
            }
        }, (error: unknown) => setProblem(messageOf(error)))
    }))
    const refresh = (): void => {
        const address = `${path()}/refresh`
        void run(async () => {
            setItem((await post<Answer>(address, {})).item)
            return "Refreshed"
        })
    }
    const unlink = (): void => {
        const address = path()
        void run(async () => {
            await change("DELETE", address)
            setItem(null)
            await refreshApp("devices")
            return "Unlinked"
        })
    }
    const showLinked = (found: InventoryItem | null): void => {
        setItem(found)
        void refreshApp("devices")
    }
    // Not on the browser's own event for it, which comes later, when the page may be gone
    const toggle = (event: MouseEvent): void => {
        event.preventDefault()
        collapse(!collapsed())
    }
    const nameToFind = (): string => displayName(props.device) === UNNAMED ? "" : displayName(props.device)
    return (
        <section class="panel inventory">
            <details class="collapsible" open={!collapsed()}>
                <summary onClick={toggle}><Icon name="chevron-right" /><h2>{tool()}</h2></summary>
                <div>
                    <Problem text={problem()} />
                    <Show when={item()} fallback={<Show when={item() === undefined && problem() === ""}><p class="quiet">Loading…</p></Show>}>
                        {found => (
                            <>
                                <p class="name-line">
                                    <a href={found().link} target="_blank" rel="noreferrer" data-tip={wholeOf(found().name, LONGEST) ?? `Open in ${tool()}`}><b>{found().name === "" ? `Open in ${tool()}` : shorten(found().name, LONGEST)}</b></a>
                                    <Show when={found().fetchedAt}>{time => <span class="small quiet">Read <Ago time={time()} within /></span>}</Show>
                                </p>
                                <Problem text={found().problem} />
                                <ItemDetails device={props.device.id} item={found()} />
                            </>
                        )}
                    </Show>
                    <Show when={mayEdit() && item() !== undefined}>
                        <div class="tool">
                            <Show when={item()} fallback={<button type="button" onClick={() => setLinking(true)}>Link to an item…</button>}>
                                <button type="button" disabled={busy()} onClick={refresh}>Refresh</button>
                                <button type="button" disabled={busy()} data-tip={`Nothing is changed in ${tool()}`} onClick={unlink}>Unlink</button>
                            </Show>
                            <Outcome />
                        </div>
                    </Show>
                </div>
            </details>
            <Show when={linking()}><LinkDialog device={props.device} initialQuery={nameToFind()} onLinked={showLinked} onClose={() => setLinking(false)} /></Show>
        </section>
    )
}
