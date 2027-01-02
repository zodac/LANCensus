// For settings that are saved without a button.
import { createSignal, type JSX } from "solid-js"
import { createAction } from "./parts"

type Save = (send: () => Promise<void>) => Promise<boolean> // whether that worked

export interface Saver {
    save: Save
    Outcome(): JSX.Element
}

// Sends one change after the other, so that an earlier one never replaces a later one.
export function createSaver(): Saver {
    const { run, Outcome } = createAction()
    let last: Promise<unknown> = Promise.resolve()
    const save = async (send: () => Promise<void>): Promise<boolean> => {
        let saved = false
        const mine = last.then(async () => {
            await run(async () => {
                await send()
                saved = true
                return "Saved"
            })
        })
        last = mine
        await mine
        return saved
    }
    return { save, Outcome }
}

// A list that is saved with each change of what is chosen. What can't be saved is as it was again.
export function createChosen<T extends string>(initial: T[], save: Save, send: (chosen: T[]) => Promise<void>): [() => T[], (chosen: T[]) => void] {
    const [chosen, setChosen] = createSignal(initial)
    let saved = initial
    const choose = (next: T[]): void => {
        setChosen(next)
        void save(async () => {
            try {
                await send(next)
                saved = next
            } catch (error) {
                if (chosen() === next) { // or a later choice, which has this one in it, is still to be sent
                    setChosen(saved)
                }
                throw error
            }
        })
    }
    return [chosen, choose]
}
