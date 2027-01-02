// What was clicked keeps the focus, but gets no ring until somebody uses the keyboard. For a browser, that is already so with Shift alone, as in a
// shortcut of the system, such as the one for a screenshot.
const MODIFIERS = new Set(["Shift", "Control", "Alt", "AltGraph", "Meta"])

// "unmarked" stays until the next key, or until something else has the focus. It can be set elsewhere too
export function watchFocus(): void {
    document.addEventListener("click", event => {
        const focused = document.activeElement
        // Without a mouse it is 0. A text field always has its ring
        if (event.detail > 0 && focused?.matches(":focus-visible") === false) {
            focused.classList.add("unmarked")
        }
    })
    document.addEventListener("keydown", event => {
        if (!MODIFIERS.has(event.key)) {
            document.activeElement?.classList.remove("unmarked")
        }
    }, true)
    document.addEventListener("focusout", event => {
        // Another window or tab takes the focus too, but the element is then still the page's active one
        if (event.target instanceof Element && event.target !== document.activeElement) {
            event.target.classList.remove("unmarked")
        }
    })
}
