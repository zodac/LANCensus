// Port scans: of one device on its page, and of all of them on the Settings page.
import { createEffect, createMemo, createSignal, For, on, Show, type JSX, type ParentProps } from "solid-js"
import { sentence, type Device, type PortRange, type PortScanReport } from "../api"
import { joinPorts, MANY_PORTS, openPortsText, portChangesText } from "../devices"
import { count, exact, messageOf } from "../format"
import { AddressLink, Ago, createAction, Problem } from "../parts"
import { portScan, startPortScan, stopPortScan } from "../state"

const MOST_LINKS = 1000 // as each one costs time to draw, and a device can have 65535
const LINKS_IN_CELL = 20 // which is more than its width shows

function PortLink(props: { ip: string, port: number | string }): JSX.Element {
    return <>{typeof props.port === "number" ? <AddressLink ip={props.ip} port={props.port} /> : <span class="mono">{props.port}</span>}</>
}

// What joinPorts gave, as one line of text, so that it can be copied as such. After very many links, the other ports are only text.
function PortLinks(props: { ip: string, ports: Array<number | string> }): JSX.Element {
    return (
        <>
            <For each={props.ports.slice(0, MOST_LINKS)}>
                {(port, index) => <>{index() > 0 ? ", " : ""}<PortLink ip={props.ip} port={port} /></>}
            </For>
            {props.ports.slice(MOST_LINKS).map(port => `, ${String(port)}`).join("")}
        </>
    )
}

// In the list
export function OpenPorts(props: { device: Device, scan: NonNullable<Device["portScan"]> }): JSX.Element {
    const ports = createMemo(() => joinPorts(props.scan.open))
    return (
        <span class="open-ports" data-tip={`${openPortsText(props.device)}. ${portScanText(props.scan)}`} classList={{ quiet: ports().length === 0 }}>
            <Show when={ports().length > 0} fallback="None">
                <PortLinks ip={props.device.ip} ports={ports().slice(0, LINKS_IN_CELL)} />{ports().length > LINKS_IN_CELL ? ", …" : ""}
            </Show>
        </span>
    )
}

const rangeText = ({ from, to }: PortRange): string => from === to ? `port ${String(from)}` : `ports ${String(from)} to ${String(to)}`

// When a device's ports were scanned, and which.
function portScanText(scan: NonNullable<Device["portScan"]>): string {
    return `Last scan: ${rangeText(scan)}, ${exact(scan.at)}`
}

// How far a scan is. Apart from the status, or a screen reader would read it out every second.
const sizeOf = ({ from, to }: PortRange): number => to - from + 1
const percent = (checked: number, range: PortRange): string => `${String(Math.floor(100 * checked / sizeOf(range)))}%`
const grouped = (number: number): string => number.toLocaleString("en")

const LAST_PORT = 65535
const DIGITS = String(LAST_PORT).length

// Takes no more digits than a port can have. Whether it is one is only checked when the scan starts.
function PortField(props: { label: string, least: number, value: number, onInput(port: number): void }): JSX.Element {
    const type = (field: HTMLInputElement): void => {
        // A field for numbers has no maxlength
        if (field.value.length > DIGITS) {
            field.value = field.value.slice(0, DIGITS)
        }
        props.onInput(field.valueAsNumber)
    }
    return (
        <input
            class="port" type="number" min={props.least} max={LAST_PORT} required aria-label={props.label} value={props.value}
            onInput={event => { type(event.currentTarget) }}
        />
    )
}

type PortFormProps = ParentProps<{ submit: string, of: { deviceId: number } | { allDevices: true }, running: boolean, disabled?: boolean, problem: string }>

function PortForm(props: PortFormProps): JSX.Element {
    const [from, setFrom] = createSignal(1)
    const [to, setTo] = createSignal(LAST_PORT)
    const [problem, setProblem] = createSignal("")
    let asking = false
    const submit = async (event: SubmitEvent): Promise<void> => {
        event.preventDefault()
        if (asking) {
            return
        }
        asking = true
        setProblem("")
        try {
            await (props.running ? stopPortScan() : startPortScan({ ...props.of, from: from(), to: to() }))
        } catch (error) {
            setProblem(messageOf(error))
        }
        asking = false
    }
    return (
        <form class="tool" onSubmit={event => void submit(event)}>
            <label>Ports <PortField label="First port" least={1} value={from()} onInput={setFrom} /></label>
            <label>to <PortField label="Last port" least={from() || 1} value={to()} onInput={setTo} /></label>
            <button type="submit" class="main" disabled={props.disabled} formNoValidate={props.running}>{props.running ? "Stop" : props.submit}</button>
            {props.children}
            <Problem text={problem() || props.problem} />
        </form>
    )
}

// What a scan of one device does, or did. Its problem shows elsewhere.
function scanOfOneText(scan: PortScanReport | undefined): string {
    if (scan?.running === true) {
        return `Scanning ${rangeText(scan)}…`
    }
    if (scan?.stopped === true) {
        return "Stopped. Nothing was saved."
    }
    const ended = scan?.devices?.[0]
    if (ended === undefined || ended.problem !== undefined) {
        return ""
    }
    return `Finished: ${count(ended.openPorts.length, "open port")}.${ended.saved ? "" : " Not saved, as the device isn't online."}`
}

export function PortScan(props: { device: Device }): JSX.Element {
    const scan = createMemo(() => portScan()?.deviceId === props.device.id ? portScan() : undefined)
    const running = createMemo(() => scan()?.running === true)
    const result = (): NonNullable<PortScanReport["devices"]>[number] | undefined => scan()?.devices?.[0]
    // Found by a scan that runs, or whose result wasn't saved
    const found = (): number[] | undefined => result()?.saved === true ? undefined : result()?.openPorts ?? scan()?.now?.openPorts
    const ports = createMemo(() => joinPorts(found() ?? props.device.portScan?.open ?? []))

    const changes = createAction()
    const showChanges = (text: string): void => { void changes.run(() => Promise.resolve(text)) }
    let last: Device["portScan"] = null
    createEffect(on(running, now => {
        const ended = scan()
        if (now) {
            last = props.device.portScan && { ...props.device.portScan, open: [...props.device.portScan.open] } // as a refresh changes it in place
            showChanges("")
        } else if (ended && result()?.saved === true) {
            showChanges(portChangesText(last, { from: ended.from, to: ended.to, open: result()?.openPorts ?? [] }))
        }
    }))

    const done = (checked: number, range: PortRange): string => `${grouped(checked)} of ${grouped(sizeOf(range))} (${percent(checked, range)})`
    return (
        <div>
            <h3>Port Scan</h3>
            <PortForm
                submit="Scan ports" of={{ deviceId: props.device.id }} running={running()} disabled={props.device.ip === ""}
                problem={scan()?.lost ?? sentence(result()?.problem ?? "")}
            >
                <span class="quiet" role="status">{props.device.ip === "" ? "Its address isn't known yet." : scanOfOneText(scan())}</span>
                <changes.Success />
                <Show when={running() && scan()}>{now => <span class="quiet port-progress">{done(now().now?.checkedPorts ?? 0, now())}</span>}</Show>
                <Show when={ports().length > 0}>
                    <div class="ports" classList={{ many: ports().length > MANY_PORTS }}><PortLinks ip={props.device.ip} ports={ports()} /></div>
                </Show>
                <Show when={found() === undefined && props.device.portScan}>
                    {shown => <span class="quiet last-port-scan">{shown().open.length === 0 ? "No open ports. " : ""}Last scan: {rangeText(shown())}, <Ago time={shown().at} within /></span>}
                </Show>
            </PortForm>
        </div>
    )
}

// What a scan of all devices does, or did.
function scanOfAllText(scan: PortScanReport): string {
    if (scan.running) {
        return `Scanning ${rangeText(scan)} of ${scan.now?.device ?? "a device"}, ${String(scan.scannedDevices + 1)} of ${String(scan.totalDevices)}…`
    }
    const devices = scan.devices ?? []
    const saved = devices.filter(device => device.saved).length
    const away = scan.skippedDevices + devices.filter(device => !device.saved && device.problem === undefined).length
    const skipped = away > 0 && !scan.stopped ? ` Skipped ${count(away, "device")} not online.` : ""
    return `${scan.stopped ? "Stopped" : "Finished"}: ${count(saved, "device")} scanned.${skipped}`
}

function failuresText(scan: PortScanReport): string {
    const problems = (scan.devices ?? []).flatMap(device => device.problem ?? [])
    return problems.length === 0 ? "" : `${count(problems.length, "device")} couldn't be scanned. ${sentence(problems.at(-1) ?? "")}`
}

export function PortScanOfAll(): JSX.Element {
    const scan = createMemo(() => portScan()?.deviceId === undefined ? portScan() : undefined)
    const running = (): boolean => scan()?.running === true
    const text = (): string => {
        const now = scan()
        return now === undefined || now.lost !== undefined ? "" : scanOfAllText(now)
    }
    const problem = (): string => {
        const now = scan()
        return now === undefined || now.running ? "" : now.lost ?? failuresText(now)
    }
    return (
        <section class="panel">
            <h2>Port Scan</h2>
            <PortForm submit="Scan all devices" of={{ allDevices: true }} running={running()} problem={problem()}>
                <span class="quiet" role="status">{text()}</span>
                <Show when={running() && scan()}>{now => <span class="quiet port-progress">{percent(now().now?.checkedPorts ?? 0, now())}</span>}</Show>
            </PortForm>
        </section>
    )
}
