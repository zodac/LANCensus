// Swagger UI, in a page of its own that the app shows in a frame (pages/api-docs.tsx), so that neither one's styles reach the other.
import SwaggerUI, { type Plugin } from "swagger-ui-dist/swagger-ui-es-bundle.js"
import "swagger-ui-dist/swagger-ui.css"
import "./swagger-ui.css"

// Instead of Swagger UI's button, which asks for the cookie. No page can set that, and the browser sends it anyway
const lock: Plugin = ({ React }) => ({
    components: {
        authorizeOperationBtn: () => React.createElement("span", {
            className: "needs-login", role: "img", title: "Needs a login", "aria-label": "Needs a login", style: { maskImage: 'url("/icons/lock.svg")' },
        }),
    },
})

SwaggerUI({
    domNode: document.getElementById("swagger-ui"),
    url: "/api/openapi.json",
    plugins: [lock],
    validatorUrl: null, // or it would send the address to a website
})
