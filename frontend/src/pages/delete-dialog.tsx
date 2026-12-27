import { For, type JSX } from "solid-js"
import { change, type Device } from "../api"
import { displayName, mainMac } from "../devices"
import { count, macText } from "../format"
import { FormDialog } from "../parts"
import { refresh } from "../state"

export function describe(device: Device): string {
    return [displayName(device), device.ip, macText(mainMac(device)?.mac)].filter(text => text !== undefined && text !== "").join(" · ")
}

export function DeleteDialog(props: { devices: Device[], onDone(): void, onClose(): void }): JSX.Element {
    const remove = async (): Promise<void> => {
        try {
            for (const id of props.devices.map(device => device.id)) {
                await change("DELETE", `/api/devices/${String(id)}`)
            }
            props.onDone()
        } finally {
            await refresh("devices") // some may be gone even if one failed
        }
    }
    return (
        <FormDialog title={`Delete ${count(props.devices.length, "device")}?`} submit="Delete" danger onSubmit={remove} onClose={props.onClose}>
            <ul><For each={props.devices}>{device => <li>{describe(device)}</li>}</For></ul>
            <p class="quiet">Their details and history are lost. A device that is seen again comes back as new.</p>
        </FormDialog>
    )
}
