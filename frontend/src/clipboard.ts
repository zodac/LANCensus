// Browsers only have the clipboard of today over https, and the app is often used without.
export async function copyText(text: string): Promise<void> {
    if (window.isSecureContext) {
        await navigator.clipboard.writeText(text)
        return
    }
    const focused = document.activeElement
    const field = document.createElement("textarea")
    field.value = text
    document.body.append(field)
    field.select()
    const copied = document.execCommand("copy") // deprecated, but there is no other way over http
    field.remove()
    if (focused instanceof HTMLElement) {
        focused.focus({ preventScroll: true })
    }
    if (!copied) {
        throw new Error("The browser didn't copy it: select it, and copy it by hand")
    }
}
