// The address bar decides which page is shown. The server knows the same addresses (backend/internal/web/ui.go).
import { batch, createSignal, type JSX, type ParentProps } from "solid-js"

const [path, setPath] = createSignal(location.pathname)
export { path }

// Counts the pages that were opened, also the same one again.
const [visits, setVisits] = createSignal(0)
export { visits }

let returning: (() => void) | undefined

// For the browser's own back and forward. Whoever keeps something in the address reads it again then, before the page shows.
export function onReturn(read: () => void): void {
    returning = read
}

window.addEventListener("popstate", () => {
    batch(() => {
        returning?.()
        setPath(location.pathname)
    })
})

export function navigate(to: string): void {
    history.pushState({ from: path() }, "", to)
    batch(() => {
        setPath(to)
        setVisits(count => count + 1)
    })
    window.scrollTo(0, 0)
}

// Changes what the address says about the page that is open, without a step in the browser's history.
export function describePage(to: string): void {
    if (to !== location.pathname + location.search) {
        history.replaceState(history.state, "", to)
    }
}

// Back to the device list. If this page was opened from it, by going back in the history, so that the browser scrolls to where it was.
function returnToList(): void {
    if ((history.state as { from?: string } | null)?.from === "/") {
        history.back()
    } else {
        navigate("/")
    }
}

// The address of a device's page.
export function devicePage(id: number): string {
    return `/devices/${String(id)}`
}

export function deviceId(address: string): number | undefined {
    const id = /^\/devices\/(\d+)$/.exec(address)?.[1]
    return id === undefined ? undefined : Number(id)
}

type LinkProps = ParentProps<{ to: string, class?: string, current?: boolean, label?: string, tip?: string, cut?: boolean, back?: boolean }>

// An ordinary link, except that a plain click doesn't load the whole app again. back: to the device list, where it was. cut: with a tooltip of its
// text, but only while that is cut short.
export function Link(props: LinkProps): JSX.Element {
    const follow = (event: MouseEvent): void => {
        if (event.button === 0 && !event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey) {
            event.preventDefault()
            if (props.back === true) {
                returnToList()
            } else {
                navigate(props.to)
            }
        }
    }
    return (
        <a
            href={props.to} class={props.class} onClick={follow} data-tip={props.tip} data-cut={props.cut === true ? "" : undefined} aria-label={props.label}
            aria-current={props.current === true ? "page" : undefined}
        >
            {props.children}
        </a>
    )
}
