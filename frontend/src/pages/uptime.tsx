import { createMemo, createSignal, For, Index, Show, type JSX } from "solid-js"
import type { Status, Uptime } from "../api"
import { exact } from "../format"
import { statusNames } from "../parts"
import { state } from "../state"
import { percentText, spans, windows, type Span } from "../uptime"

const WIDTH = 1000
const LONGEST_LIST = 100

const time = (milliseconds: number): string => exact(new Date(milliseconds).toISOString())
const describe = (span: Span): string => `${statusNames[span.status]}: ${time(span.from)} to ${time(span.until)}`

const HOUR = 3_600_000
const BAR = 6

// The last day in the device list: a bar for each hour.
export function Hours(props: { hours: Status[] }): JSX.Element {
    const online = (): number => props.hours.filter(hour => hour === "online").length
    const clock = (hoursAgo: number): string => new Date(state.now.getTime() - hoursAgo * HOUR).toLocaleTimeString(undefined, { timeStyle: "short" })
    return (
        <svg
            class="timeline hours" viewBox={`0 0 ${String(props.hours.length * BAR)} 20`} preserveAspectRatio="none"
            role="img" aria-label={`Online in ${String(online())} of the last ${String(props.hours.length)} hours`}
        >
            <Index each={props.hours}>
                {(hour, index) => (
                    <rect class={hour()} x={index * BAR} width={BAR - 1} y={hour() === "offline" ? 13 : 0} height={hour() === "offline" ? 7 : 20}>
                        <title>{`${statusNames[hour()]}: ${clock(props.hours.length - index)} to ${clock(props.hours.length - index - 1)}`}</title>
                    </rect>
                )}
            </Index>
        </svg>
    )
}

// The percentages choose what the timeline shows. A status differs in height as well as in colour.
export function UptimePanel(props: { uptime: Uptime | undefined }): JSX.Element {
    const [days, setDays] = createSignal(30)
    const percent = (of: number): string => props.uptime ? percentText(props.uptime.percentages.find(one => one.days === of)?.percent) : "…"
    const name = (): string => windows.find(one => one.days === days())?.name ?? ""
    const all = createMemo(() => props.uptime ? spans(props.uptime.timeline, days(), state.now) : [])
    const start = (): number => all()[0]?.from ?? 0
    const scale = (): number => WIDTH / ((all().at(-1)?.until ?? 1) - start())
    return (
        <section class="panel">
            <h2>Uptime</h2>
            <div class="uptimes" role="group" aria-label="Period">
                <For each={windows}>
                    {one => (
                        <button type="button" aria-pressed={days() === one.days} onClick={() => setDays(one.days)}>
                            <span class="quiet small">{one.name}</span> <b>{percent(one.days)}</b>
                        </button>
                    )}
                </For>
            </div>
            <svg class="timeline" viewBox={`0 0 ${String(WIDTH)} 28`} preserveAspectRatio="none" role="img" aria-label={`Online in the last ${name()}: ${percent(days())}`}>
                <For each={all()}>
                    {span => (
                        <rect
                            class={span.status}
                            x={(span.from - start()) * scale()}
                            width={(span.until - span.from) * scale()}
                            y={span.status === "offline" ? 18 : 0}
                            height={span.status === "offline" ? 10 : 28}
                        >
                            <title>{describe(span)}</title>
                        </rect>
                    )}
                </For>
            </svg>
            <div class="split quiet small"><span>{name()} ago</span><span>Now</span></div>
            <ul class="legend small">
                <li><span class="swatch-online" />Online</li>
                <li><span class="swatch-offline" />Offline</li>
                <li><span class="swatch-unknown" />Unknown: not scanned</li>
            </ul>
            <details>
                <summary>Show the times</summary>
                <ul class="times small">
                    <For each={all().slice(-LONGEST_LIST).reverse()}>{span => <li>{describe(span)}</li>}</For>
                </ul>
                <Show when={all().length > LONGEST_LIST}><p class="quiet small">Only the latest {LONGEST_LIST} are listed.</p></Show>
            </details>
        </section>
    )
}
