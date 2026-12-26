# Proposal

## Why

The overlay pill currently sits centered at the top of each monitor, where it competes with GNOME's top bar and window title areas. Moving it to the bottom-right corner with a bottom margin keeps it out of the way of top-edge UI while remaining glanceable.

## What Changes

- Anchor the floating pill at the bottom-right corner of each monitor instead of top-center.
- Keep a margin from the bottom edge (and a matching margin from the right edge) so the pill does not touch the screen boundary.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `desktop-overlay`: The "Floating pill on every monitor" requirement changes pill placement from centered at the top of each monitor to anchored at the bottom-right with a bottom margin.

## Impact

- `extension/terminal-clock@local/extension.js`: pill wrapper positioning and alignment.
- No changes to the terminal application, state file contract, or other extension behavior.
