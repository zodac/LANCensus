// The address bar decides which page is shown. The server knows the same addresses (backend/internal/web/ui.go).
import { createSignal, type JSX, type ParentProps } from "solid-js"

const [path, setPath] = createSignal(location.pathname)
export { path }

window.addEventListener("popstate", () => {
    setPath(location.pathname)
})

export function navigate(to: string): void {
    history.pushState(null, "", to)
    setPath(to)
    window.scrollTo(0, 0)
}

// The address of a device's page.
export function devicePage(id: number): string {
    return `/devices/${String(id)}`
}

export function deviceId(address: string): number | undefined {
    const id = /^\/devices\/(\d+)$/.exec(address)?.[1]
    return id === undefined ? undefined : Number(id)
}

type LinkProps = ParentProps<{ to: string, class?: string, current?: boolean, label?: string, tip?: string }>

// An ordinary link, except that a plain click doesn't load the whole app again.
export function Link(props: LinkProps): JSX.Element {
    const follow = (event: MouseEvent): void => {
        if (event.button === 0 && !event.ctrlKey && !event.metaKey && !event.shiftKey && !event.altKey) {
            event.preventDefault()
            navigate(props.to)
        }
    }
    return (
        <a href={props.to} class={props.class} onClick={follow} data-tip={props.tip} aria-label={props.label} aria-current={props.current === true ? "page" : undefined}>
            {props.children}
        </a>
    )
}
