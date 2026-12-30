# vgoui: design

This document is the primary source for design decisions: change it first, then the code. How to use the library is described in [AGENTS.md](../AGENTS.md), what it protects against in [threats.md](threats.md).

## 1. Goals

- Desktop programs for Windows, Linux and macOS from one code base, built by a plain `go build`.
- The program keeps its own data. The library keeps only what the program should not have to: carets, scroll offsets, focus.
- An idle program uses no processor time.
- Programs can be tested without a display.

## 2. Decisions

| ID | Decision | Reason |
|---|---|---|
| D1 | Pure Go: Win32 through `syscall`, X11 and Cocoa through `purego` | No C compiler is needed, and building for another system is `GOOS=...` |
| D2 | Immediate mode for the program, a retained frame inside | The interface cannot get out of step with the data, and only what changed is drawn |
| D3 | `view` runs again when a widget reports a change | The picture never lags behind the data |
| D4 | Input is matched against the tree the user saw, not the one being recorded | A click goes to what was under the pointer |
| D5 | State is kept by id, a hash of the label and the scope, and dropped when the id is not seen | No widget objects to create and free |
| D6 | Drawing by damage: display items are hashed and compared with the last frame | Redrawing costs as much as the change |
| D7 | No frame loop. Other goroutines call `Wake` | Nothing runs while nothing happens |
| D8 | Large lists, tables and histories record only the visible rows | A million rows cost as much as a screenful |
| D9 | Fonts are embedded: Noto Sans and JetBrains Mono | The layout is the same on every system |
| D10 | On Windows text is drawn by GDI, elsewhere by Go | Small sizes are hinted and sharp on Windows |
| D11 | Dialogs of files and printing are those of the system | They are familiar, and in a sandbox the portal grants the access |
| D12 | Importing `ui` opens and loads nothing | One program may be a server and a window |
| D13 | The library opens no network connections and fetches nothing by address | A picture in a received text must not tell its sender that it was read |

## 3. Layers

| Package | Role | May import |
|---|---|---|
| `ui` | Everything programs use | `internal/platform`, `gl` |
| `gl` | OpenGL, a trial | the system only |
| `internal/platform` | Windows, input, clipboard, dialogs, screen readers | `internal/canvas` |
| `internal/canvas` | A small pixel canvas | the standard library |
| `examples` | Whole programs, also used as tests | `ui`, `gl` |

The files of `ui` are listed at the end of [AGENTS.md](../AGENTS.md).

## 4. Rejected alternatives

| Alternative | Reason |
|---|---|
| cgo | See D1 |
| A frame loop | See D7 |
| Widget objects kept by the program | See D2 and D5 |

## 5. Trials and gaps

- Wayland without X11, and OpenGL, are trials: they may change or go away.
- On macOS a click on a notification is not reported, as the system reports it only to signed bundles.
