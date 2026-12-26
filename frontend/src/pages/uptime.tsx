import { createMemo, createSignal, For, Show, type JSX } from "solid-js"
import type { Hour, Uptime } from "../api"
import { clock, exact } from "../format"
import { statusNames } from "../parts"
import { state } from "../state"
import { BAR, bars, blocks, percentText, windows, type Bar } from "../uptime"

const HOUR = 3_600_000
const barNames: Record<Hour, string> = { ...statusNames, partial: "Partly online", failed: "Failed scan" }
const barKinds: Bar[] = ["online", "partial", "offline", "failed"]

// A bar for each part of a time. One shape for each status, and the text of only the bar under the mouse, as a long list of devices has
// thousands of bars. A status differs in height as well as in colour, and unknown is a gap.
function Bars(props: { bars: Hour[], label: string, class?: string, times(index: number): string }): JSX.Element {
    const [pointed, setPointed] = createSignal<number>()
    const point = (event: PointerEvent & { currentTarget: Element }): void => {
        const box = event.currentTarget.getBoundingClientRect()
        const index = Math.floor((event.clientX - box.left) / box.width * props.bars.length)
        setPointed(Math.min(Math.max(index, 0), props.bars.length - 1))
    }
    const describe = (index: number): string => `${barNames[props.bars[index] ?? "unknown"]}: ${props.times(index)}`
    return (
        <svg
            class={`timeline ${props.class ?? ""}`} viewBox={`0 0 ${String(props.bars.length * BAR - 1)} 20`} preserveAspectRatio="none" onPointerMove={point}
            role="img" aria-label={props.label}
        >
            <Show when={pointed() !== undefined}><title>{describe(pointed() ?? 0)}</title></Show>
            <For each={barKinds}>{kind => <path class={kind} d={bars(props.bars, kind)} />}</For>
        </svg>
    )
}

// The last day in the device list: a bar for each whole hour.
export function Hours(props: { hours: Hour[], until: string }): JSX.Element {
    const online = (): number => props.hours.filter(hour => hour === "online" || hour === "partial").length
    const partly = (): number => props.hours.filter(hour => hour === "partial").length
    const times = (index: number): string => {
        const at = (hoursAgo: number): string => clock.format(new Date(props.until).getTime() - hoursAgo * HOUR)
        return `${at(props.hours.length - index)} to ${at(props.hours.length - index - 1)}`
    }
    const label = (): string => `Online in ${String(online())} of the last ${String(props.hours.length)} hours${partly() > 0 ? `, ${String(partly())} of them only partly` : ""}`
    return <Bars class="hours" bars={props.hours} label={label()} times={times} />
}

// The percentages choose what the bars show.
export function UptimePanel(props: { uptime: Uptime | undefined }): JSX.Element {
    const [days, setDays] = createSignal(30)
    const percent = (of: number): string => props.uptime ? percentText(props.uptime.percentages.find(one => one.days === of)?.percent) : "…"
    const chosen = createMemo(() => windows.find(one => one.days === days()) ?? windows[0])
    const all = createMemo(() => blocks(props.uptime ?? { timeline: [], failures: [] }, days(), chosen()?.hours ?? 1, state.now))
    const times = (index: number): string => {
        const at = (milliseconds = 0): string => exact(new Date(milliseconds).toISOString())
        return `${at(all()[index]?.from)} to ${at(all()[index]?.until)}`
    }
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
            <Bars bars={all().map(block => block.status)} label={`Online in the last ${chosen()?.name ?? ""}: ${percent(days())}`} times={times} />
            <div class="split quiet small"><span>{chosen()?.name} ago</span><span>Each bar is {chosen()?.bar}</span><span>Now</span></div>
            <ul class="legend small">
                <li><span class="swatch-online" />Online</li>
                <li><span class="swatch-partial" />Partly online</li>
                <li><span class="swatch-offline" />Offline</li>
                <li><span class="swatch-failed" />Failed scan</li>
            </ul>
        </section>
    )
}
