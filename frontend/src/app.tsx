import { createEffect, createMemo, createRoot, createSignal, For, Match, on, onCleanup, onMount, Show, Switch, type JSX } from "solid-js"
import { countDevices, displayName, type Counts } from "./devices"
import { count, exact, minutesAndSeconds } from "./format"
import { GitHubLogo, Icon } from "./icons"
import { CollapseButton, sidebarCollapsed, sidebarToggled } from "./collapse-button"
import { ApiDocs } from "./pages/api-docs"
import { DeviceList } from "./pages/device-list"
import { DevicePage } from "./pages/device"
import { Labels } from "./pages/labels"
import { Settings } from "./pages/settings"
import { CloseButton, createAction } from "./parts"
import { deviceId, Link, navigate, path } from "./router"
import { signedOut } from "./api"
import { fitSidebar, sidebarWidth } from "./sidebar-width"
import { SignIn } from "./pages/sign-in"
import { ToTop } from "./pages/to-top"
import { animateOpening, isDark, switchTheme } from "./theme"
import {
    actionProblem, anyFilters, appTitle, begin, changeView, mayEdit, me, nextTry, refreshProblem, scanning, scanNow, setActionProblem, setQuery, signOut, state,
} from "./state"

const counts = createRoot(() => createMemo((): Counts => countDevices(state.devices)))

const REPOSITORY = "https://github.com/zodac/LANCensus"

function Version(): JSX.Element {
    return (
        <div class="version">
            <a href={REPOSITORY} target="_blank" rel="noreferrer" data-tip="View the source on GitHub">
                <GitHubLogo /><span class="word">LANCensus<Show when={state.status}>{status => <> v{status().version}</>}</Show></span>
            </a>
            <Show when={state.status?.newerVersion}>
                {newer => {
                    const text = (): string => `Update available: v${newer().replace(/^v/, "")}`
                    return (
                        <a class="update" href={`${REPOSITORY}/releases/tag/${newer()}`} target="_blank" rel="noreferrer" data-tip={text()} aria-label={text()}>
                            <Icon name="circle-arrow-up" />
                        </a>
                    )
                }}
            </Show>
        </div>
    )
}

function Sidebar(props: { open: boolean, onLeave(): void }): JSX.Element {
    // Without their words, the links need a tooltip
    const hint = (text: string): string | undefined => sidebarCollapsed() ? text : undefined
    let sidebar: HTMLElement | undefined
    // Its rows have the version, the counts, and the links that this user has
    fitSidebar(() => sidebar, () => state.status !== undefined && state.loaded && counts().total >= 0)
    return (
        <nav ref={sidebar} id="sidebar" class="sidebar" classList={{ open: props.open }} aria-label="Main" onClick={event => {
            if ((event.target as Element).closest("a")) {
                props.onLeave()
            }
        }}>
            <Link to="/" class="brand" tip={appTitle}><img src="/logo" alt="" width="32" height="32" /><span class="word">{appTitle}</span></Link>
            <div class="network" data-tip={hint(`${String(counts().online)} online, ${String(counts().offline)} offline`)}>
                <div class="split"><span class="word">Network</span><span>{counts().online}/{counts().total}</span></div>
                <progress max={Math.max(counts().total, 1)} value={counts().online} aria-label="Devices online" />
                <div class="split word"><span class="text-online">{counts().online} online</span><span>{counts().offline} offline</span></div>
            </div>
            <div class="links">
                <Link to="/" current={path() === "/" || deviceId(path()) !== undefined} tip={hint("Devices")}><Icon name="list" /><span class="word">Devices</span></Link>
                <Show when={mayEdit()}>
                    <Link to="/labels" current={path() === "/labels"} tip={hint("Labels")}><Icon name="tag" /><span class="word">Labels</span></Link>
                    <Link to="/settings" current={path() === "/settings"} tip={hint("Settings")}><Icon name="settings" /><span class="word">Settings</span></Link>
                </Show>
            </div>
            <Show when={mayEdit()}>
                <div class="links last">
                    <Link to="/api-docs" current={path() === "/api-docs"} tip={hint("API")}><Icon name="braces" /><span class="word">API</span></Link>
                </div>
            </Show>
            <Version />
        </nav>
    )
}

function TopBar(props: { menuOpen: boolean, onMenu(): void }): JSX.Element {
    const showNew = (): void => {
        navigate("/") // first, or the page before it in the history would change
        setQuery("")
        changeView({ filters: { ...anyFilters, tab: "new" } })
    }
    const { run, Success } = createAction()
    let userMenu: HTMLDetailsElement | undefined
    // Before the list sees it, which would untick its devices
    const onEscape = (event: KeyboardEvent): void => {
        if (event.key === "Escape" && userMenu?.open === true) {
            event.preventDefault()
            userMenu.open = false
            userMenu.querySelector("summary")?.focus()
        }
    }
    document.addEventListener("keydown", onEscape, true)
    onCleanup(() => { document.removeEventListener("keydown", onEscape, true) })
    return (
        <header class="top-bar">
            <button type="button" class="plain menu-button" aria-label="Menu" aria-expanded={props.menuOpen} aria-controls="sidebar" onClick={() => { props.onMenu() }}>
                <Icon name="menu" />
            </button>
            <span class="online-count"><b class="text-online">{counts().online}</b> / {counts().total} <span class="wide">devices online</span></span>
            <Show when={counts().new > 0}>
                <button type="button" class="pill new" data-tip="Show the new devices" onClick={showNew}>{counts().new} new</button>
            </Show>
            <span class="grow" />
            <Show when={mayEdit()}>
                <span class="scan-result"><Success /></span>
                <button type="button" class="main scan" aria-label={scanning() ? "Scanning…" : "Scan now"} disabled={scanning()} onClick={() => void run(scanNow)}>
                    <Icon name="search" /><span class="scan-word">{scanning() ? "Scanning…" : "Scan now"}</span>
                </button>
            </Show>
            <button type="button" class="plain theme-button" aria-label="Dark mode" aria-pressed={isDark()} data-tip={isDark() ? "Switch to light mode" : "Switch to dark mode"} onClick={switchTheme}>
                <Icon name={isDark() ? "sun" : "moon"} />
            </button>
            <Show when={me()?.user}>
                {user => (
                    <details ref={userMenu} class="user" onFocusOut={event => {
                        // Safari gives a clicked button no focus, and closing then would lose the click
                        if (event.relatedTarget && !event.currentTarget.contains(event.relatedTarget as Node)) {
                            event.currentTarget.open = false
                        }
                    }}>
                        <summary aria-label={`Logged in as ${user().name}`}><Icon name="user" /><span class="wide" data-cut>{user().name}</span></summary>
                        <div class="panel">
                            <b>{user().name}</b>
                            <span class="quiet">{user().role === "admin" ? "Administrator" : "Viewer"}</span>
                            <button type="button" onClick={() => void signOut()}>Log out</button>
                        </div>
                    </details>
                )}
            </Show>
        </header>
    )
}

// Covers everything, open dialogs too, as nothing would work. It can't be dismissed.
function SessionExpired(): JSX.Element {
    let dialog: HTMLDialogElement | undefined
    onMount(() => dialog?.showModal())
    return (
        <dialog
            ref={dialog} class="box expired" role="alertdialog" aria-labelledby="expired-title"
            onCancel={event => { event.preventDefault() }}
            onClose={() => {
                // Some browsers let a second Escape through
                if (dialog?.isConnected === true) {
                    dialog.showModal()
                }
            }}
        >
            <h2 id="expired-title">Your session has expired</h2>
            <a class="button main" href={path() + location.search}>Log in</a>
        </dialog>
    )
}

// Hidden from screen readers, which would read it out every second
function Countdown(): JSX.Element {
    const [now, setNow] = createSignal(Date.now())
    const timer = setInterval(() => setNow(Date.now()), 1000)
    onCleanup(() => { clearInterval(timer) })
    return <span aria-hidden="true">Retrying in {minutesAndSeconds(nextTry() - now())}…</span>
}

function Warnings(): JSX.Element {
    const failing = createMemo(() => (state.status?.targets ?? []).filter(target => target.error !== ""))
    return (
        <div class="warnings" role="status">
            <Show when={refreshProblem() !== ""}>
                <p class="problem">{refreshProblem()}. <Countdown /></p>
            </Show>
            <Show when={actionProblem() !== ""}>
                <p class="problem split"><span>{actionProblem()}</span><CloseButton label="Dismiss" onClick={() => setActionProblem("")} /></p>
            </Show>
            <For each={failing()}>
                {target => (
                    <p class="problem">
                        <b>{target.target}</b> can't be scanned: {target.error}. It has failed since {exact(target.failingSince)}.
                    </p>
                )}
            </For>
        </div>
    )
}

const pageNames: Record<string, string> = { "/labels": "Labels", "/settings": "Settings", "/api-docs": "API" }

function pageTitle(): string {
    const id = deviceId(path())
    const device = state.devices.find(one => one.id === id)
    if (device) {
        return `${displayName(device)} · ${appTitle}`
    }
    const name = mayEdit() ? pageNames[path()] : undefined // a viewer has none of them
    if (name !== undefined) {
        return `${name} · ${appTitle}`
    }
    const fresh = counts().new > 0 ? ` (${count(counts().new, "new device")})` : ""
    return `${appTitle}${fresh}`
}

// Nobody sees the app before it is known that they may.
export function App(): JSX.Element {
    onMount(() => void begin())
    return (
        <Show when={me()} fallback={<Show when={refreshProblem() !== ""}><p class="problem starting">{refreshProblem()}. <Countdown /></p></Show>}>
            {found => <Show when={found().signIn && !found().user} fallback={<Pages />}><SignIn /></Show>}
        </Show>
    )
}

function Pages(): JSX.Element {
    let main: HTMLElement | undefined
    const [menuOpen, setMenuOpen] = createSignal(false)
    createEffect(() => {
        document.title = pageTitle()
    })
    // Otherwise the focus stays on a link that is gone, and a screen reader says nothing
    createEffect(on(path, () => main?.focus({ preventScroll: true }), { defer: true }))
    createEffect(on(path, to => {
        if (deviceId(to) === undefined) {
            animateOpening(main)
        }
    }, { defer: true }))

    return (
        <div class="layout" classList={{ collapsed: sidebarCollapsed(), toggled: sidebarToggled() }} style={{ "--sidebar": sidebarWidth() === undefined ? undefined : `${String(sidebarWidth())}px` }} onKeyDown={event => {
            if (event.key === "Escape") {
                setMenuOpen(false)
            }
        }}>
            <Sidebar open={menuOpen()} onLeave={() => setMenuOpen(false)} />
            <CollapseButton />
            <Show when={menuOpen()}><div class="backdrop" onClick={() => setMenuOpen(false)} /></Show>
            <div class="content">
                <TopBar menuOpen={menuOpen()} onMenu={() => setMenuOpen(open => !open)} />
                <Warnings />
                <main ref={main} tabindex="-1">
                    <Show when={state.loaded} fallback={<p class="quiet">{refreshProblem() === "" ? "Loading…" : "Nothing to show yet."}</p>}>
                        <Switch fallback={<p>There is no such page. <Link to="/">Go to the devices</Link></p>}>
                            <Match when={path() === "/"}><DeviceList /></Match>
                            <Match when={deviceId(path())} keyed>{id => <DevicePage id={id} />}</Match>
                            <Match when={mayEdit() && path() === "/labels"}><Labels /></Match>
                            <Match when={mayEdit() && path() === "/settings"}><Settings /></Match>
                            <Match when={mayEdit() && path() === "/api-docs"}><ApiDocs /></Match>
                        </Switch>
                    </Show>
                </main>
            </div>
            <ToTop onUse={() => main?.focus({ preventScroll: true })} />
            <Show when={signedOut()}><SessionExpired /></Show>
        </div>
    )
}
