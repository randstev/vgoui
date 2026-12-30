# vgoui: threat matrix

What can go wrong around a program made with the library, what the library does about it, and which test proves it.

Status:

- **Protected**: the threat is prevented.
- **Partial**: protection has a limit, stated in the row.
- **Accepted**: the library does not protect against this. The program or the user must.

Who may attack:

- **Sender**: made content the user opens, pastes or drops: a text, HTML, a picture, a link.
- **Local program**: runs on the same desktop as the same user.
- **Other user**: has an account on the same computer.
- **Accident**: no attacker, just damaged data.

## 1. Privacy

| ID | Threat | Who | Status | Protection and limits | Tests |
|---|---|---|---|---|---|
| P1 | The library reports to someone that the program runs or what the user does | Anyone | Protected | No telemetry and no network connections. Only sockets of the desktop and of `SingleInstance` are used; where `DISPLAY` or the D-Bus address names another computer, they lead there | `TestNoNetwork` |
| P2 | A picture in a received text tells its sender that it was read | Sender | Protected | `RichDoc` fetches nothing: a picture comes only from the `ImageFor` of the program | `TestNoNetwork` |
| P3 | A password read from the clipboard or a dump | Local program | Protected | A `Password` cannot be copied or cut, and dumps show no text of it | `TestPasswordAndHint`, `TestZZTextBoxClipboard` |
| P4 | A password read by screen readers | Local program | Partial | They get no text; on Linux they get dots, so the length is known | `TestAccess` |
| P5 | Other text of the window read through the accessibility interface, the clipboard or X11 | Local program | Accepted | The systems allow it. `VGOUI_ACCESS=0` turns AT-SPI off on Linux | - |
| P6 | The name of the computer given to other programs | Local program | Accepted | On X11 each window has it in `WM_CLIENT_MACHINE`, as the window manager expects | - |
| P7 | Traces on the disk | Other user | Accepted | `Options.Remember` keeps the place of the window in a folder with the program's name, and `SetAutostart` makes a file. Both are off unless the program asks, and others may read them where the folders allow it | - |
| P8 | A printed document read from the temporary folder | Other user | Partial | On Unix the file is created for the user alone and removed after use. After a crash on macOS it may stay | - |
| P9 | The author's name or the path in a PDF | Anyone who gets it | Protected | Only the title given by the program and the name of the library are written | - |

## 2. Content from outside

| ID | Threat | Who | Status | Protection and limits | Tests |
|---|---|---|---|---|---|
| S1 | A picture on the clipboard that claims an enormous size | Sender | Protected | Its header is checked before memory is allocated | `TestClipboardImageSizeBounded` |
| S2 | A clipboard owner that sends without end or stops halfway | Local program | Protected | On X11 the transfer is bounded in time and size | `TestClipboardIncrSlowOwnerBounded`, `TestClipboardIncrSizeBounded` |
| S3 | HTML that runs scripts | Sender | Protected | `RichDoc` keeps text and known styles only and executes nothing | `TestRichDocHTML` |
| S4 | A link that opens a file, a program or another scheme | Sender | Accepted | `OpenURL` opens whatever the system can, on Windows also programs. A program must check the scheme of links it received, as `openLink` of the `mail` and `chat` examples does: the web and mail only | `TestMailLinkSchemes`, `TestMailLinksChecked`, `TestChatLinkSchemes`, `TestChatLinksChecked` (the examples) |
| S5 | A target that the opening tool takes for its option | Sender | Protected | On Linux and macOS a target starting with `-` is refused. The folder given to `kdialog` is made a path | `TestTargetNotAnOption`, `TestKdialogDirNotAnOption` |
| S6 | A dropped address of another computer taken for a local file | Sender | Protected | On Linux only `file` addresses of this computer are accepted | `TestDropURIListRemoteHost` |
| S7 | Terminal escapes in a log that do something | Sender | Protected | `ANSI` reads colours and styles; other escapes are left out | `TestANSI` |
| S8 | Cells of an exported table that a spreadsheet runs as formulas | Sender | Accepted | Cells are written as they are. The program must mark them if the data is not trusted | - |

## 3. The computer

| ID | Threat | Who | Status | Protection and limits | Tests |
|---|---|---|---|---|---|
| L1 | Arguments given to the running copy by someone else through `SingleInstance` | Other user | Partial | The socket is in the user's cache folder, or in a private folder whose owner is checked, and has mode 0600 on Unix. On Windows the permissions of the folder apply | - |
| L2 | The same by a program of the user | Local program | Accepted | It can start the program with any arguments anyway. The message is limited to 1 MiB | `TestSingleInstance` (the exchange only) |
| L3 | A damaged file of the window's place | Accident | Protected | Impossible sizes are ignored | `TestRememberPlaceDamaged` |
| L4 | A damaged message of the Wayland compositor | Accident | Protected | Lengths are checked before use | `TestWlWireBroken` |
| L5 | Programs found through `PATH` (`xdg-open`, `kdialog`, `lp` and others) replaced by false ones | Local program | Accepted | Who controls `PATH` controls the program | - |
