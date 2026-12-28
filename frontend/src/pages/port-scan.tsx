// Port scans: of one device on its page, and of all of them on the Settings page.
import { createMemo, createSignal, For, onCleanup, Show, type JSX, type ParentProps } from "solid-js"
import { scanPorts, SignedOutError, type Device, type PortRange } from "../api"
import { displayName, joinPorts, MANY_PORTS, openPortsText, portChangesText } from "../devices"
import { count, exact, messageOf } from "../format"
import { AddressLink, Ago, createAction, Problem } from "../parts"
import { refresh, state } from "../state"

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

const REDRAW = 500 // milliseconds, as a device can have very many open ports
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

type PortFormProps = ParentProps<{ submit: string, running: boolean, disabled: boolean, onStart(range: PortRange): void, onStop(): void }>

function PortForm(props: PortFormProps): JSX.Element {
    const [from, setFrom] = createSignal(1)
    const [to, setTo] = createSignal(LAST_PORT)
    const submit = (event: SubmitEvent): void => {
        event.preventDefault()
        if (props.running) {
            props.onStop()
        } else {
            props.onStart({ from: from(), to: to() })
        }
    }
    return (
        <form class="tool" onSubmit={submit}>
            <label>Ports <PortField label="First port" least={1} value={from()} onInput={setFrom} /></label>
            <label>to <PortField label="Last port" least={from() || 1} value={to()} onInput={setTo} /></label>
            <button type="submit" class="main" disabled={props.disabled} formNoValidate={props.running}>{props.running ? "Stop" : props.submit}</button>
            {props.children}
        </form>
    )
}

export function PortScan(props: { device: Device }): JSX.Element {
    const [found, setFound] = createSignal<number[]>() // by a scan that runs, or whose result wasn't saved
    const [message, setMessage] = createSignal("")
    const [problem, setProblem] = createSignal("")
    const [running, setRunning] = createSignal<AbortController>()
    const [done, setDone] = createSignal("")
    const changes = createAction()
    const showChanges = (text: string): void => { void changes.run(() => Promise.resolve(text)) }
    onCleanup(() => running()?.abort())
    const ports = createMemo(() => joinPorts(found() ?? props.device.portScan?.open ?? []))

    const scan = async (range: PortRange): Promise<void> => {
        const controller = new AbortController()
        const open: number[] = []
        const last = props.device.portScan && { ...props.device.portScan, open: [...props.device.portScan.open] } // as a refresh changes it in place
        const sorted = (): number[] => [...open].sort((a, b) => a - b)
        let redraw: number | undefined
        const draw = (): void => {
            clearTimeout(redraw)
            redraw = undefined
            setFound(sorted())
        }
        setRunning(controller)
        draw()
        setProblem("")
        showChanges("")
        setMessage(`Scanning ${rangeText(range)}…`)
        const checked = (ports: number): void => {
            setDone(`${grouped(ports)} of ${grouped(sizeOf(range))} (${percent(ports, range)})`)
        }
        checked(0)
        try {
            const result = await scanPorts(props.device.id, range, controller.signal, {
                port: port => {
                    open.push(port)
                    redraw ??= window.setTimeout(draw, REDRAW)
                },
                checked,
            })
            draw()
            if (result === "saved") {
                await refresh("devices")
                setFound(undefined)
                showChanges(portChangesText(last, { ...range, open: sorted() }))
            }
            const ended = `Finished: ${count(open.length, "open port")}.`
            setMessage({ "saved": ended, "not saved": `${ended} Not saved, as the device isn't online.`, "cut off": "" }[result])
            setProblem(result === "cut off" ? "The scan was cut off, so ports may be missing" : "")
        } catch (error) {
            draw()
            setMessage(controller.signal.aborted ? "Stopped. Nothing was saved." : "")
            setProblem(controller.signal.aborted ? "" : messageOf(error))
        }
        setRunning(undefined)
    }
    return (
        <div>
            <h3>Port Scan</h3>
            <PortForm submit="Scan ports" running={running() !== undefined} disabled={props.device.ip === ""} onStart={range => void scan(range)} onStop={() => running()?.abort()}>
                <span class="quiet" role="status">{props.device.ip === "" ? "Its address isn't known yet." : message()}</span>
                <changes.Success />
                <Show when={running()}><span class="quiet port-progress">{done()}</span></Show>
                <Problem text={problem()} />
                <Show when={ports().length > 0}>
                    <div class="ports" classList={{ many: ports().length > MANY_PORTS }}><PortLinks ip={props.device.ip} ports={ports()} /></div>
                </Show>
                <Show when={found() === undefined && props.device.portScan}>
                    {last => <span class="quiet last-port-scan">{last().open.length === 0 ? "No open ports. " : ""}Last scan: {rangeText(last())}, <Ago time={last().at} within /></span>}
                </Show>
            </PortForm>
        </div>
    )
}

// The scan of all devices goes on while other pages of the app are open, so what it does is kept here.
const [scanOfAll, setScanOfAll] = createSignal<AbortController>()
const [progress, setProgress] = createSignal("")
const [doneOfDevice, setDoneOfDevice] = createSignal("")
const [failure, setFailure] = createSignal("")

// One after another, as the server shares its connections between all scans anyway. Only those that are online, as no other result is saved.
async function scanAllPorts(range: PortRange): Promise<void> {
    const controller = new AbortController()
    const { signal } = controller
    const online = state.devices.filter(device => device.status === "online" && device.ip !== "").map(device => ({ id: device.id, name: displayName(device) }))
    let [saved, away, failed, reason] = [0, state.devices.length - online.length, 0, ""]
    setScanOfAll(controller)
    setFailure("")
    for (const [index, { id, name }] of online.entries()) {
        setProgress(`Scanning ${rangeText(range)} of ${name}, ${String(index + 1)} of ${String(online.length)}…`)
        setDoneOfDevice(percent(0, range))
        try {
            const result = await scanPorts(id, range, signal, { checked: ports => { setDoneOfDevice(percent(ports, range)) } })
            saved += Number(result === "saved")
            away += Number(result === "not saved")
            if (result === "cut off") {
                failed++
                reason = "The scan was cut off"
            }
        } catch (error) {
            if (signal.aborted || error instanceof SignedOutError) {
                controller.abort()
                break
            }
            failed++
            reason = messageOf(error)
        }
    }
    await refresh("devices")
    const skipped = away > 0 && !signal.aborted ? ` Skipped ${count(away, "device")} not online.` : ""
    setProgress(`${signal.aborted ? "Stopped" : "Finished"}: ${count(saved, "device")} scanned.${skipped}`)
    setFailure(failed > 0 ? `${count(failed, "device")} couldn't be scanned. ${reason}` : "")
    setScanOfAll(undefined)
}

export function PortScanOfAll(): JSX.Element {
    return (
        <section class="panel">
            <h2>Port Scan</h2>
            <PortForm submit="Scan all devices" running={scanOfAll() !== undefined} disabled={false} onStart={range => void scanAllPorts(range)} onStop={() => scanOfAll()?.abort()}>
                <span class="quiet" role="status">{progress()}</span>
                <Show when={scanOfAll()}><span class="quiet port-progress">{doneOfDevice()}</span></Show>
                <Problem text={failure()} />
            </PortForm>
        </section>
    )
}
