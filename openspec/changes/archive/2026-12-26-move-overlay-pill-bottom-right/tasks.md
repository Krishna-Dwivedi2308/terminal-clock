# Tasks

## 1. Reposition the overlay pill

- [x] 1.1 In `extension/terminal-clock@local/extension.js`, replace `PILL_TOP_OFFSET` with bottom-right placement constants (`PILL_BOTTOM_MARGIN = 24`, `PILL_RIGHT_MARGIN = 24`) and update `_rebuildPills` so each monitor's wrapper is right-aligned (`x_align: Clutter.ActorAlign.END`), spans `monitor.width - PILL_RIGHT_MARGIN`, and is positioned at `monitor.x`, `monitor.y + monitor.height - PILL_HEIGHT - PILL_BOTTOM_MARGIN`; verify with `make install-extension` and `gnome-extensions enable terminal-clock@local` that the extension loads without errors.
- [x] 1.2 Verify on a multi-monitor setup that a pill renders at the bottom-right of each monitor with the bottom and right margins, stays above normal and fullscreen windows across workspaces, clicks pass through, and no pill remains at the top-center; verify hot-plugging a monitor rebuilds all pills in the new placement.

## Workflow follow-up

- Sync delta specs and archive the change once implementation is complete.
- Validate the archived main spec with `openspec validate --specs`.
