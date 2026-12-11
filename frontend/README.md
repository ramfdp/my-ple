# sv

Everything you need to build a Svelte project, powered by [`sv`](https://github.com/sveltejs/cli).

## Creating a project

If you're seeing this, you've probably already done this step. Congrats!

```sh
# create a new project
npx sv create my-app
```

To recreate this project with the same configuration:

```sh
# recreate this project
npx sv@0.17.0 create --template minimal --types ts --install npm .
```

## Developing

Once you've created a project and installed dependencies with `npm install` (or `pnpm install` or `yarn`), start a development server:

```sh
npm run dev

# or start the server and open the app in a new browser tab
npm run dev -- --open
```

## Building

To create a production version of your app:

```sh
npm run build
```

You can preview the production build with `npm run preview`.

> To deploy your app, you may need to install an [adapter](https://svelte.dev/docs/kit/adapters) for your target environment.

## Finance App: Jurnal

Jurnal uses a separate ledger. It does not post records to KAS automatically. Project totals sum the exact entries matched by the respective panel's filters. The month is derived from `Tanggal` as it changes; an unsaved AppSheet probe retained the original month after changing the date, and persisted source behavior was not verified. Project choices come from the MyHIS project list, not an imported AppSheet list.

Run the frontend suite from this directory with `node --test tests/*.test.mjs`. For the opt-in Journal browser fixture, supply a Playwright installation (`PLAYWRIGHT_MODULE`, or the default `playwright`) and a Chrome/Chromium executable (`CHROMIUM_PATH` when not using a Playwright-managed browser), then run `node tests/finance-journal-browser.mjs`. The fixture starts the rendered app and a loopback API with synthetic data; `JOURNAL_SCREENSHOT` optionally saves a dashboard screenshot.
