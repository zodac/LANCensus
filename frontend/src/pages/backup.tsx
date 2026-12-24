import { createSignal, Show, type JSX } from "solid-js"
import { post } from "../api"
import { count } from "../format"
import { FormDialog, Problem } from "../parts"
import { mayEdit, refresh } from "../state"

interface BackupFile {
    format: string
    createdAt: string
    categories: object[]
    owners: object[]
    rooms?: object[] // none in an older backup
    devices: object[]
}

interface Restored {
    added: number
    updated: number
}

// Only enough to describe the file. The server checks the rest.
async function read(file: File): Promise<BackupFile> {
    try {
        const content = JSON.parse(await file.text()) as Partial<BackupFile> | null
        if (content?.format === "lancensus-backup" && [content.categories, content.owners, content.devices].every(Array.isArray)) {
            return content as BackupFile
        }
    } catch {
        // Not JSON
    }
    throw new Error(`${file.name} isn't a LANCensus backup`)
}

function RestoreDialog(props: { file: BackupFile, onDone(done: Restored): void, onClose(): void }): JSX.Element {
    const contents = (): string => [
        count(props.file.devices.length, "device"),
        count(props.file.categories.length, "category", "categories"),
        count(props.file.owners.length, "owner"),
        count(props.file.rooms?.length ?? 0, "room"),
    ].join(", ")
    const restore = async (): Promise<void> => {
        props.onDone(await post<Restored>("/api/restore", props.file))
        await refresh()
    }
    return (
        <FormDialog title="Restore this backup?" submit="Restore" onSubmit={restore} onClose={() => { props.onClose() }}>
            <p>It is from {new Date(props.file.createdAt).toLocaleString()}, and holds {contents()}.</p>
            <p class="quiet">Devices with the same MAC addresses get the backup's details. Everything else you have stays.</p>
        </FormDialog>
    )
}

export function Backup(): JSX.Element {
    let picker: HTMLInputElement | undefined
    const [file, setFile] = createSignal<BackupFile>()
    const [message, setMessage] = createSignal("")
    const [problem, setProblem] = createSignal("")
    const choose = async (chosen: File | undefined): Promise<void> => {
        setMessage("")
        setProblem("")
        if (picker) {
            picker.value = "" // so that the same file can be chosen again
        }
        if (chosen) {
            try {
                setFile(await read(chosen))
            } catch (error) {
                setProblem((error as Error).message)
            }
        }
    }
    return (
        <section class="panel">
            <h2>Backup</h2>
            <p>Your devices with their names, notes, last IP addresses and other details, and the categories, owners and rooms. Not when each device was online.</p>
            <div class="tool">
                <a class="button" href="/api/backup" download="">Download a backup</a>
                <Show when={mayEdit()}><button type="button" onClick={() => picker?.click()}>Restore a backup…</button></Show>
                <input ref={picker} type="file" accept=".json,application/json" hidden aria-label="Backup file" onChange={event => void choose(event.currentTarget.files?.[0])} />
                <span class="quiet" role="status">{message()}</span>
                <Problem text={problem()} />
            </div>
            <Show when={file()}>
                {found => (
                    <RestoreDialog
                        file={found()} onClose={() => setFile(undefined)}
                        onDone={done => setMessage(`Restored: ${count(done.added, "device")} added, ${String(done.updated)} updated.`)}
                    />
                )}
            </Show>
        </section>
    )
}
