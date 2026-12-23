import { Show, type JSX } from "solid-js"
import { Problem } from "../parts"
import { me } from "../state"

// What the server puts in the address when signing in fails (backend/internal/auth/auth.go)
const problems: Record<string, string> = {
    failed: "Signing in didn't work. The app's log says why.",
    denied: "Your account isn't in a group that may use LANCensus.",
    unreachable: "The sign-in service can't be reached. Try again in a moment.",
    expired: "That took too long, or began in another browser. Try again.",
}

export function signInAddress(): string {
    return `/auth/login?to=${encodeURIComponent(location.pathname)}`
}

export function SignIn(): JSX.Element {
    const problem = (): string => problems[new URLSearchParams(location.search).get("sign-in") ?? ""] ?? ""
    return (
        <main class="sign-in">
            <section class="panel">
                <img src="/logo.svg" alt="" width="64" height="64" />
                <h1>LANCensus</h1>
                <Problem text={problem()} />
                <a class="button main" href={signInAddress()}>Sign in<Show when={me()?.provider}>{name => <> with {name()}</>}</Show></a>
            </section>
        </main>
    )
}
