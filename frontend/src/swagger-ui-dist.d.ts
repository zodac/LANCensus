// The package has no types of its own. Only what swagger-ui.ts uses.
declare module "swagger-ui-dist/swagger-ui-es-bundle.js" {
    export type Plugin = (system: { React: { createElement(tag: string, properties: object): unknown } }) => { components: Record<string, () => unknown> }

    export default function SwaggerUI(options: { domNode: HTMLElement | null, url: string, plugins: Plugin[], validatorUrl: null }): void
}
