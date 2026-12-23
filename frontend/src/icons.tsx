// Every icon, drawn for LANCensus on a 24 by 24 grid as lines.
import type { JSX } from "solid-js"

const deviceIcons: Record<string, string> = {
    device: "M5 5h14v14H5zM9 9h6v6H9zM9 5V2M15 5V2M9 22v-3M15 22v-3M5 9H2M5 15H2M22 9h-3M22 15h-3",
    phone: "M8 2h8a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H8a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1zM11 18.5h2",
    tablet: "M6 2h12a2 2 0 0 1 2 2v16a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2zM10 18.5h4",
    laptop: "M5 5h14v10H5zM2 19h20l-3-4H5z",
    desktop: "M3 4h18v12H3zM12 16v4M8 20h8",
    server: "M4 3h16v7H4zM4 14h16v7H4zM8 6.5h.01M8 17.5h.01M12 6.5h4M12 17.5h4",
    storage: "M4 6c0-4 16-4 16 0v12c0 4-16 4-16 0zM4 6c0 4 16 4 16 0M4 12c0 4 16 4 16 0",
    network: "M9 3h6v5H9zM3 16h6v5H3zM15 16h6v5h-6zM12 8v4M6 16v-4h12v4",
    router: "M3 13h18v7H3zM7 16.5h.01M11 16.5h.01M17 13V8M13.5 6.5a5 5 0 0 1 7 0M15.3 3.5a8 8 0 0 1 3.4 0",
    tv: "M3 6h18v12H3zM8 21h8M8 2l4 4 4-4",
    printer: "M7 8V3h10v5M7 17H3V8h18v9h-4M7 14h10v7H7z",
    home: "M3 11l9-8 9 8M5 9.5V21h14V9.5M10 21v-6h4v6",
    camera: "M3 7h4l2-3h6l2 3h4v13H3zM12 9.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7z",
    speaker: "M6 2h12v20H6zM12 11a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7zM12 6.5h.01",
    game: "M7 7h10a5 5 0 0 1 5 5l-1 6-4-3H7l-4 3-1-6a5 5 0 0 1 5-5zM8 9.5v3M6.5 11h3M15.5 11h.01M17.5 11h.01",
    watch: "M7 7h10v10H7zM9 7l.5-5h5l.5 5M9 17l.5 5h5l.5-5M12 10v2h1.5",
    light: "M9 18h6M10 21.5h4M9 18c0-3-3-4-3-8.5a6 6 0 0 1 12 0c0 4.5-3 5.5-3 8.5",
    plug: "M9 2v5M15 2v5M6 7h12v4a6 6 0 0 1-12 0zM12 17v5",
    car: "M3 12l2.5-6h13l2.5 6v6H3zM3 12h18M6 18v2.5M18 18v2.5M6.5 15h.01M17.5 15h.01",
}

const interfaceIcons = {
    devices: "M4 6h.01M4 12h.01M4 18h.01M9 6h12M9 12h12M9 18h12",
    labels: "M3 3h8l10 10-8 8L3 11zM7.5 7.5h.01",
    about: "M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 11v5.5M12 7.5h.01",
    menu: "M3 6h18M3 12h18M3 18h18",
    back: "M15 5l-7 7 7 7",
    search: "M10.5 4a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13zM15.5 15.5L21 21",
    user: "M12 4a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM4 21c0-7 16-7 16 0",
    close: "M6 6l12 12M18 6L6 18",
}

type InterfaceIcon = keyof typeof interfaceIcons

export const deviceIconNames = Object.keys(deviceIcons)

function Drawing(props: { path: string }): JSX.Element {
    return <svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d={props.path} /></svg>
}

export function Icon(props: { name: InterfaceIcon }): JSX.Element {
    return <Drawing path={interfaceIcons[props.name]} />
}

// CATEGORIES can name any icon: one that doesn't exist here is drawn as a plain device.
export function DeviceIcon(props: { name?: string }): JSX.Element {
    return <Drawing path={deviceIcons[props.name ?? "device"] ?? deviceIcons["device"] ?? ""} />
}
