# The site

The site has a start page and a demo of the web page on sample data: <https://ugreen-nas-control.github.io/ugreen-nas-control-proxmox/>.

- **Start page** (`site/index.html`): switches for the product (PBS, PVE) and the language (German, English), the demo, the table of tested models, a call for testers and the install command. The table reads `site/models.json`; a new model is a new entry there, with the same status as in the README.
- **Demo** (`demo/`): the page of `web/` itself. `site/demo-shim.js` answers its `api/` calls from files that the service recorded in demo mode, so no service runs. What a visitor changes stays in that browser tab; nothing is sent. `?product=pbs` or `?product=pve` picks the product and `?model=<id>` the UGREEN model (ids in `internal/server/demomodels.json`, from the Unraid plugin); the sidebar of the demo changes both, as in the demo mode of the service ([development.md](development.md#preview-a-model)). The page itself is in German.

## Build it

`make site` writes `build/site`. Open it over http, not as a file: `python3 -m http.server -d build/site`.
`scripts/build-site.sh` starts the service with `-demo`, saves the answers of `status`, `config`, `update` and `history`, adds the model catalogue and puts them next to a copy of `web/`.
A change to the page in `web/` is in the demo with the next build; a new `api/` call needs an answer in `site/demo-shim.js`.

## Publish it

The workflow `Site` (`.github/workflows/pages.yml`) builds and publishes `build/site` on every push to `main`, and by hand from the Actions tab.
The setting is Settings, Pages, source "GitHub Actions". The site shows the state of `main`, so it follows the stable releases.
