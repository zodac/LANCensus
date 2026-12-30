---
name: try-app
description: Start the built app with invented devices, and look at it or measure it in a real browser. Use to see a change to the interface, take a screenshot, or try an API request, instead of writing Docker commands.
---

# Try the app

```shell
docker build -q -t lancensus:dev .
.github/scripts/demo.sh start lancensus:dev                      # prints its address, which curl can reach
.github/scripts/demo.sh start lancensus:dev -e SCAN_INTERVAL=1m      # with more options for `docker run`
.github/scripts/demo.sh browse <directory> look.mjs              # runs <directory>/look.mjs with Playwright
.github/scripts/demo.sh stop
```

- It is one home, `frontend/screenshots/demo.sql`: 12 devices, 80 days of history, no sign-in. Starting it again replaces it.
- The containers are `lancensus-demo` (`docker logs`) and `lancensus-demo-db` (`docker exec ... psql -U postgres`).
- A script for `browse` imports from `@playwright/test`, finds the app at `process.env.APP_ADDRESS`, and writes files to the directory it is in:

  ```js
  import { chromium } from "@playwright/test"
  const browser = await chromium.launch()
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } })
  await page.goto(process.env.APP_ADDRESS)
  await page.getByText("NAS").first().waitFor()
  await page.screenshot({ path: "list.png" })
  await browser.close()
  ```

- Keep the directory in the scratchpad. Print only what you need, and look at few screenshots, as each one stays in the context.
- The network has no internet access and publishes no port, so the user can't open it.
- What should stay true belongs in a test in `frontend/browser/`, which the gate's `browser` step runs.
