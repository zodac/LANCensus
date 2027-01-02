import { render } from "solid-js/web"
import { App } from "./app"
import { watchFocus } from "./focus"
import { startTooltips } from "./tooltip"
import "./style.css"

const root = document.getElementById("app")
if (root) {
    render(() => <App />, root)
    startTooltips()
    watchFocus()
}
