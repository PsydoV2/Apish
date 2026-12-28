# 🐝 apish

> **The terminal-first API client with a brain.** Lighter than Postman, smarter than curl — a single binary that lives in your terminal and gets out of your way.

---

## ✨ Why apish?

Postman is too heavy. `curl` is too manual. `apish` is the sweet spot.

- **Zero bloat** — single Go binary, no Electron, no Docker, no cloud account
- **Local-first** — all data stays on your machine
- **Keyboard-driven** — every action reachable without touching the mouse
- **Persistent history** — every request saved and restored across restarts

---

## 🚀 Features

|                             |                                                                                                 |
| --------------------------- | ----------------------------------------------------------------------------------------------- |
| 🌐 **HTTP methods**         | GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS                                                    |
| 🔗 **Query params builder** | Add, edit and delete params in a KV editor; merged into the URL at send time                    |
| 📋 **Request headers**      | Per-request custom headers with the same KV interface                                           |
| 🔐 **Authentication**       | Bearer token, HTTP Basic, or custom API Key header                                              |
| 📦 **Body editor**          | Key-value builder (generates JSON) or raw text                                                  |
| 🌍 **Environments**         | Named environments with `{{variable}}` placeholders resolved at send time                       |
| 🗂 **Collections**           | Save requests as `collection/name` and reopen them                                              |
| 📥 **curl import**          | Paste any `curl ...` command into the URL field — method, headers and body parsed automatically |
| 📤 **curl export**          | Copy the equivalent curl command to your clipboard in one keypress                              |
| 🪝 **Webhook catcher**      | Local HTTP listener that keeps running in the background; replay captured requests to your app  |
| ⏱ **Response metadata**     | Status code, content type, response time and size for every request                             |
| 🎨 **Syntax highlighting**  | JSON, XML, HTML and YAML — adapts to your terminal color scheme                                 |
| 🔎 **Search**                | Find text in the response body                                                                  |

---

## 📦 Installation

**Windows** — PowerShell, no admin rights needed

```powershell
irm https://raw.githubusercontent.com/PsydoV2/Apish/main/install.ps1 | iex
```

**macOS / Linux**

```sh
curl -fsSL https://raw.githubusercontent.com/PsydoV2/Apish/main/install.sh | sh
```

Both verify the checksum. Run them again to update.

### Package managers

**macOS / Linux** — [Homebrew](https://brew.sh)

```sh
brew tap PsydoV2/apish https://github.com/PsydoV2/Apish
brew install --cask apish
```

**Windows** — [Scoop](https://scoop.sh)

```powershell
scoop bucket add apish https://github.com/PsydoV2/Apish
scoop install apish
```

**Debian / Ubuntu, Fedora, Alpine** — download the `.deb`, `.rpm` or `.apk` from the
[latest release](https://github.com/PsydoV2/Apish/releases/latest) and install it with your package manager.

**Go**

```sh
go install github.com/PsydoV2/Apish/cmd/apish@latest
```

**Manually** — the [latest release](https://github.com/PsydoV2/Apish/releases/latest) has archives for every
platform. With the GitHub CLI you can verify that a file was built by this repository:

```sh
gh attestation verify <file> --repo PsydoV2/Apish
```

---

## ⌨️ Keybindings

### Menu

| Key       | Action      |
| --------- | ----------- |
| `j` / `k` | Move cursor |
| `Enter`   | Select      |
| `q`       | Quit        |

---

### Request view

The sections are URL → Params → Headers → Auth → Body.

| Key                 | Action                                                              |
| ------------------- | ------------------------------------------------------------------- |
| `F1` – `F7`         | Method (GET / POST / PUT / PATCH / DELETE / HEAD / OPTIONS)         |
| `Tab` / `Shift+Tab` | Next / previous section                                             |
| `Esc`               | Previous section; in the URL field: leave; while sending: cancel    |
| `ctrl+s`            | Send from anywhere                                                  |
| `ctrl+o`            | Save to a collection                                                |
| `ctrl+y`            | Copy as curl command (POSIX shell syntax)                           |
| `Enter`             | In the URL field: send, or jump to the body (POST / PUT / PATCH)    |
| `↑` / `↓`           | In the URL field: browse history                                    |

> Paste a `curl ...` command into the URL field and press `Enter` to import it. File uploads and multipart forms are not supported.

A missing scheme is completed: `http://` for localhost, `https://` for everything else.

#### Params, headers and body fields

| Key     | Action                           |
| ------- | -------------------------------- |
| `n`     | Add entry                        |
| `d`     | Delete selected                  |
| `Enter` | Edit selected / confirm          |
| `Tab`   | Switch key ↔ value while editing |
| `Esc`   | Cancel editing                   |

#### Auth

| Key           | Action                                             |
| ------------- | -------------------------------------------------- |
| `1` – `4`     | None / Bearer token / HTTP Basic / API key header  |
| `←` / `→`     | Change the type                                    |
| `Tab` / `Esc` | Into the fields / back to the type                 |

#### Body _(POST / PUT / PATCH / DELETE)_

`r` opens the raw editor, `ctrl+r` returns to the fields if the text is a JSON object.

In the fields, anything that is valid JSON keeps its type: `42`, `true`, `null`, `[1, 2]`, `{"a": 1}`.
Everything else is a string, including `01234`. Quote a value to force a string: `"42"`.

---

### Response view

| Key                 | Action                          |
| ------------------- | ------------------------------- |
| `j` / `k`           | Scroll                          |
| `PgUp` / `PgDn`     | Page scroll                     |
| `←` / `→`           | Scroll sideways                 |
| `/`, then `n` / `N` | Search, next / previous match   |
| `h`                 | Toggle headers / body           |
| `c` / `b`           | Copy curl command / body        |
| `e`                 | Back to the request             |
| `Esc`               | End search, or back to the menu |

---

### Collections

`Enter` opens a saved request, `d` pressed twice deletes it.

Literal tokens, passwords and API keys from the auth section are not saved. Use a `{{variable}}` and keep the secret in an environment.

---

### Webhook catcher

Captures requests on a local port. By default it is only reachable from this machine; change that in the settings.

| Key     | Action                                                                    |
| ------- | ------------------------------------------------------------------------- |
| `Enter` | View request detail                                                       |
| `r`     | Replay: open as a request to the "Replay to" address, with the exact body |
| `s`     | Stop the server                                                           |
| `Esc`   | Back to the menu, the server keeps running                                |

---

### Environments

`{{variable}}` in a URL, param, header, auth field or body is replaced by the value from the active environment when sending.

| Key                 | Action                  |
| ------------------- | ----------------------- |
| `Enter` / `Space`   | Activate / deactivate   |
| `e`                 | Edit                    |
| `n`                 | New environment         |
| `d` twice           | Delete                  |
| `Esc`               | Back to the menu        |

In the editor, `Tab` switches between name and variables. `ctrl+s` or `Esc` saves and returns.

---

### Settings

Request timeout, history size, theme, and whether the webhook catcher is reachable from the network.

---

## 📁 Local data

All data is stored on your machine, in files only your user can read.

| File               | Content                                                          |
| ------------------ | ---------------------------------------------------------------- |
| `history.json`     | Sent requests, with `{{variables}}` unresolved and without auth  |
| `collections.json` | Saved requests                                                   |
| `envs.json`        | Environments, including their values in plain text               |
| `settings.json`    | Settings                                                         |

They are in `~/.config/apish/` on Linux, `~/Library/Application Support/apish/` on macOS and `%AppData%\apish\` on Windows.
Set `APISH_CONFIG_DIR` to use another directory.

---

## 💻 Tech stack

|                     |                                                          |
| ------------------- | -------------------------------------------------------- |
| Language            | Go ≥ 1.24                                                |
| TUI framework       | [Bubble Tea](https://github.com/charmbracelet/bubbletea) |
| Styling             | [Lip Gloss](https://github.com/charmbracelet/lipgloss)   |
| Syntax highlighting | [Chroma](https://github.com/alecthomas/chroma)           |
| Clipboard           | [atotto/clipboard](https://github.com/atotto/clipboard)  |

## 🚢 Releasing

```sh
git tag v1.2.3
git push origin v1.2.3
```

GitHub Actions runs the tests, builds all packages with [GoReleaser](https://goreleaser.com), publishes the release
and updates the Homebrew cask and the Scoop manifest in this repository. A tag like `v1.2.3-rc.1` becomes a prerelease
and leaves both untouched.

---

_Built with ❤️ by [PsydoV2](https://github.com/PsydoV2)_
