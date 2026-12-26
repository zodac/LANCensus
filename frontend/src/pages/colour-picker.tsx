import { createSignal, For, Show, type JSX } from "solid-js"
import { isCustom, parseHex, presets, toHex, toHsv, toRgb, type Hsv, type Rgb } from "../colour"
import { LabelPill } from "../parts"

const channels = ["Red", "Green", "Blue"]

// What the wheel starts from: a preset has its shade in the style sheet
function hsvOf(colour: string): Hsv {
    const hex = isCustom(colour) ? colour : getComputedStyle(document.documentElement).getPropertyValue(`--${colour}`)
    return toHsv(parseHex(hex) ?? [56, 189, 248])
}

// The presets, and a wheel for any other colour. name: for the preview.
export function ColourPicker(props: { value: string, name: string, onChange(colour: string): void }): JSX.Element {
    // Not worked out from the value each time, as black has no place on the wheel to go back to
    const [picked, setPicked] = createSignal(hsvOf(props.value)) // eslint-disable-line solid/reactivity -- only where it starts
    const rgb = (): Rgb => toRgb(picked())
    const pick = (colour: Hsv): void => {
        setPicked(colour)
        props.onChange(toHex(toRgb(colour)))
    }
    const point = (event: PointerEvent & { currentTarget: HTMLElement }): void => {
        const box = event.currentTarget.getBoundingClientRect()
        const x = (event.clientX - box.left) / box.width * 2 - 1
        const y = (event.clientY - box.top) / box.height * 2 - 1
        pick({ ...picked(), hue: (Math.atan2(x, -y) * 180 / Math.PI + 360) % 360, saturation: Math.min(Math.hypot(x, y), 1) })
    }
    const place = (): { left: string, top: string } => {
        const angle = picked().hue * Math.PI / 180
        const at = (part: number): string => `${String(50 + 50 * picked().saturation * part)}%`
        return { left: at(Math.sin(angle)), top: at(-Math.cos(angle)) }
    }
    const setChannel = (index: number, value: number): void => {
        if (!Number.isNaN(value)) {
            pick(toHsv(rgb().map((part, one) => one === index ? Math.min(Math.max(Math.round(value), 0), 255) : part) as Rgb))
        }
    }
    return (
        <>
            <fieldset class="picker">
                <legend class="name-line">Colour: <LabelPill label={{ name: props.name.trim() || "Preview", colour: props.value }} /></legend>
                <For each={presets}>
                    {one => (
                        <label data-tip={one}>
                            <input type="radio" name="colour" aria-label={one} checked={props.value === one} onChange={() => { props.onChange(one) }} /><span class={`swatch colour-${one}`} />
                        </label>
                    )}
                </For>
                <label data-tip="Custom colour">
                    <input type="radio" name="colour" aria-label="Custom colour" checked={isCustom(props.value)} onChange={() => { pick(hsvOf(props.value)) }} /><span class="swatch any" />
                </label>
            </fieldset>
            <Show when={isCustom(props.value)}>
                <div class="custom-colour" role="group" aria-label="Custom colour">
                    {/* From the keyboard, the numbers do the same */}
                    <div
                        class="wheel" aria-hidden="true" style={{ "--brightness": String(picked().value) }}
                        onPointerDown={event => {
                            if (event.button === 0) {
                                event.currentTarget.setPointerCapture(event.pointerId)
                                point(event)
                            }
                        }}
                        onPointerMove={event => {
                            if (event.currentTarget.hasPointerCapture(event.pointerId)) {
                                point(event)
                            }
                        }}
                    >
                        <span style={{ left: place().left, top: place().top }} />
                    </div>
                    <div class="grow">
                        <label class="field">
                            Brightness
                            <input
                                type="range" min="0" max="100" value={Math.round(picked().value * 100)}
                                onInput={event => { pick({ ...picked(), value: event.currentTarget.valueAsNumber / 100 }) }}
                            />
                        </label>
                        <div class="rgb">
                            <For each={channels}>
                                {(channel, index) => (
                                    <label class="field">
                                        {channel}
                                        <input
                                            type="number" min="0" max="255" required value={rgb()[index()]}
                                            onInput={event => { setChannel(index(), event.currentTarget.valueAsNumber) }}
                                        />
                                    </label>
                                )}
                            </For>
                        </div>
                    </div>
                </div>
                <p class="quiet small">Shown a little lighter or darker where that is needed to read it.</p>
            </Show>
        </>
    )
}
