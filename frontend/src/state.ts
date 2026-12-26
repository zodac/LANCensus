// What the whole app shares: the last answers of the server, and keeping them fresh.
import { batch, createMemo, createRoot, createSignal } from "solid-js"
import { createStore, reconcile } from "solid-js/store"
import { get, post, setSignedOut, SignedOutError, type AppStatus, type Device, type DeviceType, type Label, type Me } from "./api"
import { arrange, drawnColumns, usualColumns, type ColumnChoice } from "./columns"
import { pageSizes, usualPageSize, type Column, type Filters, type Sort } from "./devices"
import { messageOf } from "./format"

// APP_TITLE: the server puts it into the page
export const appTitle = document.title

const REFRESH_EVERY = 60_000
const RETRY_EVERY = 5000
const SCAN_POLL_EVERY = 1000

interface State {
    loaded: boolean
    devices: Device[]
    deviceTypes: DeviceType[]
    owners: Label[]
    rooms: Label[]
    status: AppStatus | undefined
    now: Date
}

const [state, setState] = createStore<State>({ loaded: false, devices: [], deviceTypes: [], owners: [], rooms: [], status: undefined, now: new Date() })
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

let started = 0
let applied = 0

// Fetches everything again. An answer that a newer one has overtaken is dropped, as it could undo an edit on the screen.
export async function refresh(): Promise<void> {
    const turn = ++started
    try {
        const [devices, deviceTypes, owners, rooms, status] = await Promise.all([
            get<Device[]>("/api/devices"),
            get<DeviceType[]>("/api/device-types"),
            get<Label[]>("/api/owners"),
            get<Label[]>("/api/rooms"),
            get<AppStatus>("/api/status"),
        ])
        if (turn < applied) {
            return
        }
        applied = turn
        batch(() => {
            // Reconciled, so that only what changed is drawn again
            setState("devices", reconcile(devices))
            setState("deviceTypes", reconcile(deviceTypes))
            setState("owners", reconcile(owners))
            setState("rooms", reconcile(rooms))
            setState("status", reconcile(status))
            setState({ loaded: true, now: new Date() })
            setRefreshProblem("")
            setSignedOut(false)
        })
    } catch (error) {
        if (!(error instanceof SignedOutError) && turn >= applied) {
            setRefreshProblem(messageOf(error))
        }
    }
}

function keepFresh(): void {
    const refreshNow = (): void => {
        setNextTry(Date.now() + REFRESH_EVERY)
        void refresh()
    }
    refreshNow()
    setInterval(refreshNow, REFRESH_EVERY)
    // A phone stops the timer while the page is hidden
    document.addEventListener("visibilitychange", () => {
        if (document.visibilityState === "visible") {
            void refresh()
        }
    })
}

// For a button without a dialog: does something, shows a failure at the top of the page, and refreshes.
export async function act(action: () => Promise<void>): Promise<void> {
    setActionProblem("")
    try {
        await action()
    } catch (error) {
        setActionProblem(messageOf(error))
    }
    await refresh()
}

// Starts a scan, or joins the one that is running, and waits for its end.
export async function scanNow(): Promise<void> {
    setScanning(true)
    await act(async () => {
        const before = (await get<AppStatus>("/api/status")).lastScan
        await post("/api/scan", {})
        for (let status: AppStatus | undefined; status === undefined || status.scanning || status.lastScan === before;) {
            await new Promise(resolve => setTimeout(resolve, SCAN_POLL_EVERY))
            status = await get<AppStatus>("/api/status")
        }
    })
    setScanning(false)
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
        const saved = JSON.parse(localStorage.getItem(VIEW_KEY) ?? "{}") as Partial<View>
        return {
            filters: rememberedFilters(saved.filters), sort: { ...view.sort, ...saved.sort }, columns: arrange(saved.columns),
            pageSize: pageSizes.find(size => size === saved.pageSize) ?? usualPageSize,
        }
    } catch {
        return view // storage can be blocked, or hold nonsense
    }
}

const [view, setView] = createSignal(rememberedView())
export const [query, changeQuery] = createSignal("")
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

export const shownColumns = createRoot(() => createMemo((): Column[] => drawnColumns(columns(), state.devices), undefined, {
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
    try {
        localStorage.setItem(VIEW_KEY, JSON.stringify(next))
    } catch {
        // Then it is only remembered until the page closes
    }
}
