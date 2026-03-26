# Session List Color Unification Design

**Issue:** [#116](https://github.com/yuyamada/cctail/issues/116)
**Date:** 2026-03-26

## Problem

The session list picker (`ui/picker.go`) uses Bubble Tea's `list.NewDefaultDelegate()`
without custom styling. The main log view uses a consistent ANSI 256-color palette.
This creates a visual disconnect between the two screens.

## Approach

Customize the `DefaultDelegate.Styles` on the existing Bubble Tea list component.
No custom delegate needed — the default delegate exposes all necessary style fields.

## Color Mapping

All colors are drawn from the existing palette used in `ui/model.go` and `render/`.

| Element                  | Color                              | Source                |
|--------------------------|------------------------------------|-----------------------|
| List title               | Fg 12 (bright blue), Bold          | `styleOverlayHeader`  |
| Normal item title        | Fg 7 (light gray)                  | Pane footer active    |
| Normal item description  | Fg 8 (dark gray)                   | `styleOverlayDim`     |
| Selected item title      | Bg 235, Fg 15 (white)             | `styleOverlaySelected`|
| Selected item desc       | Bg 235, Fg 246 (medium gray)      | `styleBulletPending`  |
| Footer help text         | Fg 8 (dark gray)                   | `styleOverlayDim`     |

## Changes

**File: `ui/picker.go`**

1. Import `lipgloss` (already available in the `ui` package).
2. After `list.New(...)`, obtain the default delegate and override its `Styles`:
   - `NormalTitle`: Fg 7
   - `NormalDesc`: Fg 8
   - `SelectedTitle`: Bg 235, Fg 15, Bold
   - `SelectedDesc`: Bg 235, Fg 246
3. Set the list title style: Fg 12, Bold (matching `styleOverlayHeader`).
4. Style the footer text with Fg 8.

## Scope

- Only `ui/picker.go` is modified.
- No new files, no new types, no new dependencies.
- Footer keybinding text gets the same dim styling for consistency.
