# Vendored from the Unraid plugin

`plugin.css` is the stylesheet of the [Unraid plugin](https://github.com/ugreen-nas-control/ugreen-nas-control) page, `plugin-ui.js` the page
code that draws the case (front, rear, inside) and the markup components (cards, switches, buttons, pills), as one script that sets `window.UncUI`.
Both are MIT-licensed and carry the commit they were taken from in their first line. They are generated: `scripts/vendor-plugin-ui.sh <checkout>` (needs bun).
Never edit them here; change the original or the script.
