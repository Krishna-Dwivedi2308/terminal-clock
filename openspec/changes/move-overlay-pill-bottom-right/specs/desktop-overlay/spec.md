# Spec Delta

## MODIFIED Requirements

### Requirement: Floating pill on every monitor
The extension SHALL render a rounded floating pill anchored at the bottom-right corner of each connected monitor, inset from the bottom and right edges by a margin. It MUST stay above normal and fullscreen windows, MUST remain visible across all workspaces, and MUST NOT take keyboard focus or block pointer input to windows beneath it.

#### Scenario: Pill appears on every monitor
- **GIVEN** multiple monitors are connected
- **WHEN** the extension is active
- **THEN** one pill is rendered anchored at the bottom-right of each monitor with a margin from the bottom and right edges

#### Scenario: Visible over windows and workspaces
- **GIVEN** the extension is active
- **WHEN** the user switches workspace or opens a fullscreen window
- **THEN** the pill remains visible above it

#### Scenario: Does not interfere with input
- **GIVEN** the pill is visible
- **WHEN** the user clicks or types through its area
- **THEN** the pill does not receive keyboard focus and underlying windows receive the input
