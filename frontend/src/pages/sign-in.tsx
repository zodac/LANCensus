import { createSignal, onMount, Show, type JSX } from "solid-js"
import { change } from "../api"
import { messageOf } from "../format"
import { Field, Problem } from "../parts"
import { appTitle, begin, me } from "../state"

// What the server puts in the address when signing in fails (backend/internal/auth/auth.go)
const problems: Record<string, string> = {
    failed: "Logging in didn't work. The app's log says why.",
    denied: "You are not authorised to view this application.",
    unreachable: "The login service can't be reached. Try again in a moment.",
    expired: "That took too long, or began in another browser. Try again.",
}

function signInAddress(): string {
    const failed = new URLSearchParams(location.search).has("sign-in")
    return `/auth/login?to=${encodeURIComponent(location.pathname + (failed ? "" : location.search))}`
}

function PasswordForm(): JSX.Element {
    const [username, setUsername] = createSignal("")
    const [password, setPassword] = createSignal("")
    const [busy, setBusy] = createSignal(false)
    const [problem, setProblem] = createSignal("")
    const submit = async (event: SubmitEvent): Promise<void> => {
        event.preventDefault()
        setBusy(true)
        setProblem("")
        try {
            await change("POST", "/auth/password", { username: username(), password: password() })
            if (new URLSearchParams(location.search).has("sign-in")) {
                history.replaceState(null, "", location.pathname) // without the last failure
            }
            await begin()
        } catch (error) {
            setProblem(messageOf(error))
        }
        setBusy(false)
    }
    return (
        <form class="fields" onSubmit={event => void submit(event)}>
            <Field label="Username">
                {id => <input id={id} required autocomplete="username" value={username()} onInput={event => setUsername(event.currentTarget.value)} />}
            </Field>
            <Field label="Password">
                {id => <input id={id} type="password" required autocomplete="current-password" value={password()} onInput={event => setPassword(event.currentTarget.value)} />}
            </Field>
            <Problem text={problem()} />
            <button type="submit" class="main" disabled={busy()}>Log in</button>
        </form>
    )
}

function ProviderButton(): JSX.Element {
    return <a class="button main" href={signInAddress()}>Log in with {providerName()}</a>
}

function providerName(): string {
    const name = me()?.provider ?? ""
    return name === "" ? "OpenID Connect" : name
}

export function SignIn(): JSX.Element {
    const result = new URLSearchParams(location.search).get("sign-in")
    const byPassword = me()?.password === true
    const byProvider = me()?.oidc === true
    // With only one way in there is nothing to choose. After a failure or logging out it would go round in circles
    const straightOn = byProvider && !byPassword && result === null
    onMount(() => {
        if (straightOn) {
            location.replace(signInAddress())
        }
    })
    return (
        <main class="sign-in">
            <section class="panel">
                <img src="/logo" alt="" width="64" height="64" />
                <h1>{appTitle}</h1>
                <Problem text={problems[result ?? ""] ?? ""} />
                <Show when={result === "out"}><p>You are logged out.</p></Show>
                <Show when={!straightOn} fallback={<p class="quiet">Taking you to {providerName()}…</p>}>
                    <Show when={byPassword}><PasswordForm /></Show>
                    <Show when={byPassword && byProvider}><p class="or quiet">or</p></Show>
                    <Show when={byProvider}><ProviderButton /></Show>
                </Show>
            </section>
        </main>
    )
}
