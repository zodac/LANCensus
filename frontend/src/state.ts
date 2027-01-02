// What the whole app shares: the last answers of the server, and keeping them fresh.
import { batch, createMemo, createRoot, createSignal } from "solid-js"
import { createStore, reconcile } from "solid-js/store"
import {
    change, get, post, setSignedOut, signedOut, SignedOutError, type AppStatus, type Device, type DeviceType, type Label, type Me, type PortRange, type PortScanReport,
} from "./api"
import { listAddress, readAddress } from "./address"
import { arrange, drawnColumns, usualColumns, type ColumnChoice } from "./columns"
import { pageSizes, usualPageSize, type Column, type Filters, type Sort } from "./devices"
import { count, messageOf } from "./format"
import { onReturn } from "./router"
import { remember, remembered } from "./storage"

// APP_TITLE: the server puts it into the page
export const appTitle = document.title

const LOOK_EVERY = 60_000
const COMPLETE_EVERY = 15 * 60_000
const RETRY_EVERY = 5000
const SCAN_POLL_EVERY = 250
const LONG_SCAN_POLL_EVERY = 500 // for a large network, whose scan takes minutes
const LONG_SCAN = 10_000
const STILL_FRESH = 10_000

interface State {
    loaded: boolean
    devices: Device[]
    deviceTypes: DeviceType[]
    owners: Label[]
    rooms: Label[]
    status: AppStatus | undefined
    now: Date // moves on every minute, also without an answer
    devicesAt: Date // when the devices were last fetched
}

const [state, setState] = createStore<State>({ loaded: false, devices: [], deviceTypes: [], owners: [], rooms: [], status: undefined, now: new Date(), devicesAt: new Date() })
export { state }

// Why the last refresh failed, or "".
export const [refreshProblem, setRefreshProblem] = createSignal("")
// When the next refresh is, or the next try to start, as Date.now() counts.
export const [nextTry, setNextTry] = createSignal(0)
// Why the last action without a dialog of its own failed, or "".
export const [actionProblem, setActionProblem] = createSignal("")
export const [scanning, setScanning] = createSignal(false)

// Who is using the app. Undefined until the server has answered.
export const [me, setMe] = createSignal<Me>()

// Whether they are an administrator. The server refuses the changes of a viewer, and the content of the Settings page: this only hides what they can't use.
export function mayEdit(): boolean {
    return me()?.signIn === false || me()?.user?.role === "admin"
}

// Finds out who is using the app, and starts showing it if they may.
export async function begin(): Promise<void> {
    try {
        const found = await get<Me>("/api/me")
        setRefreshProblem("")
        setMe(found)
        if (!found.signIn || found.user) {
            keepFresh()
        }
    } catch (error) {
        setRefreshProblem(messageOf(error))
        setNextTry(Date.now() + RETRY_EVERY)
        setTimeout(() => void begin(), RETRY_EVERY)
    }
}

export async function signOut(): Promise<void> {
    try {
        location.assign((await post<{ to: string }>("/auth/logout", {})).to)
    } catch (error) {
        setActionProblem(messageOf(error))
    }
}

export type Part = "devices" | "deviceTypes" | "owners" | "rooms" | "status"

const readers: Record<Part, () => Promise<() => void>> = {
    devices: async () => {
        const found = await get<Device[]>("/api/devices")
        return () => {
            setState("devices", reconcile(found))
            setState({ now: new Date(), devicesAt: new Date() })
        }
    },
    deviceTypes: async () => {
        const found = await get<DeviceType[]>("/api/device-types")
        return () => { setState("deviceTypes", reconcile(found)) }
    },
    owners: async () => {
        const found = await get<Label[]>("/api/owners")
        return () => { setState("owners", reconcile(found)) }
    },
    rooms: async () => {
        const found = await get<Label[]>("/api/rooms")
        return () => { setState("rooms", reconcile(found)) }
    },
    status: async () => {
        const found = await get<AppStatus>("/api/status")
        return () => {
            setState("status", reconcile(found))
            if (found.portScanning && mayEdit() && portScan()?.running !== true) {
                void followPortScan()
            }
        }
    },
}
const everything = Object.keys(readers) as Part[]

let started = 0
const applied: Record<Part, number> = { devices: 0, deviceTypes: 0, owners: 0, rooms: 0, status: 0 }
let completeAt = 0 // when everything was last fetched, as Date.now() counts
let scanShown: string | null | undefined // the end of the last scan that the devices on the page are from

// Fetches again what can have changed: these parts, or everything, as also after a failure. An answer that a newer one has overtaken is dropped, as
// it could undo an edit on the screen.
export async function refresh(...parts: Part[]): Promise<void> {
    const turn = ++started
    const wanted = parts.length === 0 || !state.loaded || refreshProblem() !== "" || signedOut() ? everything : parts
    try {
        const answers = await Promise.all(wanted.map(async part => ({ part, apply: await readers[part]() })))
        batch(() => {
            // Reconciled, so that only what changed is drawn again
            for (const { part, apply } of answers.filter(one => turn > applied[one.part])) {
                applied[part] = turn
                apply()
            }
            if (wanted.includes("devices")) {
                scanShown = state.status?.lastScan
            }
            if (wanted === everything) {
                completeAt = Date.now()
                setState("loaded", true)
                setRefreshProblem("")
                setSignedOut(false)
            }
        })
    } catch (error) {
        if (!(error instanceof SignedOutError) && wanted.every(part => turn > applied[part])) {
            setRefreshProblem(messageOf(error))
        }
    }
}

// Only a scan changes what most of the page shows, so the rest is only fetched again after one, and now and then for what somebody else changed.
// All that shows of a hidden page is its title, with the number of new devices, and it fetches everything once it is visible again.
async function lookForScan(): Promise<void> {
    setState("now", new Date())
    const visible = document.visibilityState === "visible"
    if (!state.loaded || (visible && Date.now() - completeAt >= COMPLETE_EVERY)) {
        await refresh()
        return
    }
    await refresh("status")
    if (state.status?.lastScan !== scanShown) {
        await refresh("devices")
    }
}

function keepFresh(): void {
    const refreshNow = (): void => {
        setNextTry(Date.now() + LOOK_EVERY)
        void lookForScan()
    }
    refreshNow()
    setInterval(refreshNow, LOOK_EVERY)
    // A phone stops the timer while the page is hidden. Not after a short look at another tab, unless something is wrong
    document.addEventListener("visibilitychange", () => {
        const outdated = Date.now() - completeAt >= STILL_FRESH || refreshProblem() !== "" || signedOut()
        if (document.visibilityState === "visible" && outdated) {
            void refresh()
        }
    })
}

// For a button without a dialog: does something, shows a failure at the top of the page, and refreshes what it can have changed.
export async function act(action: () => Promise<void>, ...parts: Part[]): Promise<void> {
    setActionProblem("")
    try {
        await action()
    } catch (error) {
        setActionProblem(messageOf(error))
    }
    await refresh(...parts)
}

// Starts a scan, or joins the one that is running, and waits for its end. Answers with what it found, or "" if it failed, which shows elsewhere.
export async function scanNow(): Promise<string> {
    const listed = new Set(state.devices.map(device => device.id))
    setScanning(true)
    await act(async () => {
        const before = (await get<AppStatus>("/api/status")).lastScan
        await post("/api/scan", {})
        const asked = Date.now()
        for (let status: AppStatus | undefined; status === undefined || status.scanning || status.lastScan === before;) {
            await new Promise(resolve => setTimeout(resolve, Date.now() - asked < LONG_SCAN ? SCAN_POLL_EVERY : LONG_SCAN_POLL_EVERY))
            status = await get<AppStatus>("/api/status")
        }
    }, "devices", "status")
    setScanning(false)
    const working = (state.status?.targets ?? []).filter(target => target.error === "")
    if (actionProblem() !== "" || refreshProblem() !== "" || working.length === 0) {
        return ""
    }
    const fresh = state.devices.filter(device => !device.known && !listed.has(device.id)).length
    return `${count(working.reduce((sum, target) => sum + target.found, 0), "device")} answered, ${fresh === 0 ? "none" : String(fresh)} new`
}

// The last port scan that this page saw running, whoever started it: it runs in the server, so it goes on without the page.
// lost: why the page doesn't know how it is any more
export const [portScan, setPortScan] = createSignal<PortScanReport & { lost?: string }>()

const PORT_SCAN = "/api/port-scan"

export async function startPortScan(wanted: PortRange & ({ deviceId: number } | { allDevices: true })): Promise<void> {
    try {
        void followPortScan(await post<PortScanReport>(PORT_SCAN, wanted))
    } catch (error) {
        void refresh("status") // another one can be running
        throw error
    }
}

export async function stopPortScan(): Promise<void> {
    await change("DELETE", PORT_SCAN)
}

const savedIn = (report: PortScanReport): number => report.devices?.filter(device => device.saved).length ?? 0

let followed = 0

// Shows how the port scan is until it ends. Without a report, it looks for one that is running.
async function followPortScan(started?: PortScanReport): Promise<void> {
    const turn = ++followed
    try {
        let report = started ?? await get<PortScanReport>(PORT_SCAN)
        while (report.running && turn === followed) {
            setPortScan(report)
            await untilVisible()
            const next = await get<PortScanReport>(`${PORT_SCAN}?wait=1`) // a second, or less if it ends
            if (savedIn(next) !== savedIn(report)) {
                await refresh("devices") // before the end shows, so that what was saved is there by then
            }
            if (!next.running && turn === followed) {
                setPortScan(next)
            }
            report = next
        }
    } catch (error) {
        // The next look at the server's status finds it again
        if (turn === followed) {
            setPortScan(last => last && { ...last, running: false, lost: error instanceof SignedOutError ? "" : messageOf(error) })
        }
    }
}

async function untilVisible(): Promise<void> {
    if (document.visibilityState !== "visible") {
        await new Promise(resolve => { document.addEventListener("visibilitychange", resolve, { once: true }) })
    }
}

// ── The list's search, filters, sort, columns and pages. They outlive a visit to another page, and all but the search and the page a visit to the app ──

const VIEW_KEY = "lancensus.view"

interface View {
    filters: Filters
    sort: Sort
    columns: ColumnChoice[]
    pageSize: number
}

export const anyFilters: Filters = { tab: "all", deviceType: [], owner: [], room: [], target: [] }

// A menu had only one value before, and "" for none.
function rememberedFilters(saved: Partial<Record<keyof Filters, unknown>> = {}): Filters {
    const values = (value: unknown): string[] => (Array.isArray(value) ? value as unknown[] : [value]).filter(one => typeof one === "string" && one !== "") as string[]
    const tab = (["online", "offline", "new"] as const).find(one => one === saved.tab) ?? "all"
    return { tab, deviceType: values(saved.deviceType), owner: values(saved.owner), room: values(saved.room), target: values(saved.target) }
}

function rememberedView(): View {
    const view: View = { filters: anyFilters, sort: { column: "ip", descending: false }, columns: usualColumns, pageSize: usualPageSize }
    try {
        const saved = JSON.parse(remembered(VIEW_KEY) ?? "{}") as Partial<View>
        return {
            filters: rememberedFilters(saved.filters), sort: { ...view.sort, ...saved.sort }, columns: arrange(saved.columns),
            pageSize: pageSizes.find(size => size === saved.pageSize) ?? usualPageSize,
        }
    } catch {
        return view // it can hold nonsense
    }
}

// An address with filters wins over what the browser remembers, which only changes once somebody changes the view.
const opened = location.pathname === "/" ? readAddress(location.search) : { filters: anyFilters, query: "" }
const isFiltered = listAddress(opened) !== "/"

const [view, setView] = createSignal({ ...rememberedView(), ...isFiltered ? { filters: opened.filters } : {} })
export const [query, changeQuery] = createSignal(opened.query)
export const [page, setPage] = createSignal(1)

export function setQuery(text: string): void {
    batch(() => {
        changeQuery(text)
        setPage(1)
    })
}

export function filters(): Filters {
    return view().filters
}

export function sort(): Sort {
    return view().sort
}

export function columns(): ColumnChoice[] {
    return view().columns
}

export function pageSize(): number {
    return view().pageSize
}

// Those that there can be, as an inventory has to be set up first.
export function usableColumns(): ColumnChoice[] {
    return columns().filter(({ column }) => column !== "inventory" || Boolean(state.status?.inventory))
}

export const shownColumns = createRoot(() => createMemo((): Column[] => drawnColumns(usableColumns(), state.devices), undefined, {
    equals: (before, after) => before.join() === after.join(), // or each refresh would go through every row
}))

export function changeView(change: { filters?: Partial<Filters>, sort?: Sort, columns?: ColumnChoice[], pageSize?: number }): void {
    const next = {
        filters: { ...filters(), ...change.filters }, sort: change.sort ?? sort(), columns: change.columns ?? columns(), pageSize: change.pageSize ?? pageSize(),
    }
    batch(() => {
        setView(next)
        if (!change.columns) {
            setPage(1) // the devices are in other places now
        }
    })
    remember(VIEW_KEY, JSON.stringify(next))
}

// The address of the list as it is now.
export function currentAddress(): string {
    return listAddress({ filters: filters(), query: query() })
}

// The list as it was at that point of the browser's history. Its page of the list stays, unless something else was filtered.
onReturn(() => {
    if (location.pathname === "/") {
        const then = readAddress(location.search)
        if (listAddress(then) !== currentAddress()) {
            setQuery(then.query)
            changeView({ filters: then.filters })
        }
    }
})
