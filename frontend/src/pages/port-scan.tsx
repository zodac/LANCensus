// Port scans: of one device on its page, and of all of them on the Settings page.
import { createSignal, For, onCleanup, Show, type JSX, type ParentProps } from "solid-js"
import { scanPorts, SignedOutError, type Device, type PortRange } from "../api"
import { displayName } from "../devices"
import { count, exact, messageOf } from "../format"
import { AddressLink, Ago, Problem } from "../parts"
import { refresh, state } from "../state"

// One line of text, so that it can be copied as such
export function PortLinks(props: { ip: string, ports: number[] }): JSX.Element {
    return <For each={props.ports}>{(port, index) => <>{index() > 0 ? ", " : ""}<AddressLink ip={props.ip} port={port} /></>}</For>
}

const rangeText = ({ from, to }: PortRange): string => from === to ? `port ${String(from)}` : `ports ${String(from)} to ${String(to)}`

// When a device's ports were scanned, and which.
export function portScanText(scan: NonNullable<Device["portScan"]>): string {
    return `Last scan: ${rangeText(scan)}, ${exact(scan.at)}`
}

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
    onCleanup(() => running()?.abort())
    const ports = (): number[] => found() ?? props.device.portScan?.open ?? []

    const scan = async (range: PortRange): Promise<void> => {
        const controller = new AbortController()
        let open: number[] = []
        setRunning(controller)
        setFound(open)
        setProblem("")
        setMessage(`Scanning ${rangeText(range)}…`)
        try {
            const result = await scanPorts(props.device.id, range, controller.signal, port => {
                open = [...open, port].sort((a, b) => a - b)
                setFound(open)
            })
            if (result === "saved") {
                await refresh("devices")
                setFound(undefined)
            }
            const ended = `Finished: ${count(open.length, "open port")}.`
            setMessage({ "saved": ended, "not saved": `${ended} Not saved, as the device isn't online.`, "cut off": "" }[result])
            setProblem(result === "cut off" ? "The scan was cut off, so ports may be missing" : "")
        } catch (error) {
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
                <Problem text={problem()} />
                <Show when={ports().length > 0}>
                    <div class="ports"><PortLinks ip={props.device.ip} ports={ports()} /></div>
                </Show>
                <Show when={found() === undefined && props.device.portScan}>
                    {last => <span class="quiet last-port-scan">{last().open.length === 0 ? "No open ports. " : ""}Last scan: {rangeText(last())}, <Ago time={last().at} /></span>}
                </Show>
            </PortForm>
        </div>
    )
}

// The scan of all devices goes on while other pages of the app are open, so what it does is kept here.
const [scanOfAll, setScanOfAll] = createSignal<AbortController>()
const [progress, setProgress] = createSignal("")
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
        try {
            const result = await scanPorts(id, range, signal, () => undefined)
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
                <Problem text={failure()} />
            </PortForm>
        </section>
    )
}
