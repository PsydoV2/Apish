# apish

A terminal API client. Build a request, send it, read the response, without leaving the shell.

```
╭────────────────────────────────────────────────────────────────────────────╮
│   Request   ENV staging                                                    │
│                                                                            │
│                                                                            │
│    GET  POST  PUT  PATCH  DELETE  HEAD  OPTIONS                            │
│                                                                            │
│                                                                            │
│     ▸  URL         {{host}}/users                                          │
│                                                                            │
│     ▸  Params      (none)                                                  │
│                                                                            │
│     ▸  Headers     X-Request-Id                                            │
│                                                                            │
│     ▸  Auth        None                                                    │
│                                                                            │
│     ▾  Body  JSON fields                                                   │
│                                                                            │
│         KEY                      VALUE                                     │
│         ────────────────────────────────────────────────────────────────   │
│         name                     Ada                                       │
│       > age                      36                                        │
│                                                                            │
│                                                                            │
│                                                                            │
│   ──────────────────────────────────────────────────────────────────────   │
│   n add    d delete    Enter edit    r raw    Tab next    ctrl+s send      │
│   Esc back                                                                 │
╰────────────────────────────────────────────────────────────────────────────╯
```

It is a single binary and needs no account. Requests, environments and settings are stored as JSON files on your machine.

## Install

Windows (PowerShell, no admin rights needed):

```powershell
irm https://raw.githubusercontent.com/PsydoV2/Apish/main/install.ps1 | iex
```

macOS and Linux:

```sh
curl -fsSL https://raw.githubusercontent.com/PsydoV2/Apish/main/install.sh | sh
```

Run the same command again to update.

<details>
<summary>Homebrew, Scoop, Linux packages, Go</summary>

Homebrew:

```sh
brew tap PsydoV2/apish https://github.com/PsydoV2/Apish
brew install --cask apish
```

Scoop:

```powershell
scoop bucket add apish https://github.com/PsydoV2/Apish
scoop install apish
```

Go 1.24 or newer:

```sh
go install github.com/PsydoV2/Apish/cmd/apish@latest
```

`.deb`, `.rpm`, `.apk` and plain archives are on the [releases page](https://github.com/PsydoV2/Apish/releases/latest).

</details>

## Usage

Start `apish` and pick "API Request". The available keys are always shown at the bottom of the screen. These work anywhere in a request:

| Key | |
| --- | --- |
| `Tab`, `Shift+Tab` | next, previous section |
| `F1` to `F7` | method |
| `ctrl+s` | send |
| `ctrl+n` | new request |
| `ctrl+e` | switch the environment |
| `ctrl+f` | find a request in the history |
| `ctrl+g` | go to the last response |
| `ctrl+o` | save to a collection |
| `ctrl+y` | copy as curl command |

In the URL field, `↑` and `↓` go through the history. In the response, `r` sends the request again. Without a scheme, apish uses `http://` for localhost and `https://` for everything else.

If the terminal is at least 140 columns wide, request and response are shown side by side.

### curl

Paste a curl command into the URL field and press `Enter` to import it. File uploads and multipart forms are not supported. Exported commands are quoted for POSIX shells, so they don't work in `cmd.exe`.

### JSON bodies

The body editor takes key-value pairs and turns them into a JSON object. Values that are valid JSON keep their type, everything else becomes a string:

| Input | JSON |
| --- | --- |
| `42` | `42` |
| `"42"` | `"42"` |
| `01234` | `"01234"` |
| `[1, 2]` | `[1, 2]` |

Press `r` to write the body by hand and `ctrl+r` to go back to pairs.

### Environments

An environment is a set of variables, for example one for staging and one for production. `{{host}}` in a URL, param, header, auth field or body is replaced when the request is sent. Variables without a value are pointed out before sending.

### Collections

Requests are saved as `collection/name`. Tokens and passwords from the auth section are left out, unless they are a variable like `{{token}}`.

### Webhooks

The webhook catcher listens on a local port and lists incoming requests. It keeps running while you use the rest of the app. `r` opens a captured request with its original body, ready to be sent to your own server.

By default it only accepts connections from your machine. You can change that in the settings.

## Files

| System | Directory |
| --- | --- |
| Linux | `~/.config/apish` |
| macOS | `~/Library/Application Support/apish` |
| Windows | `%AppData%\apish` |

Set `APISH_CONFIG_DIR` to use a different one. Environment values are stored in plain text.

## Development

```sh
go run ./cmd/apish
go test ./...
```

To release, add a section to [CHANGELOG.md](CHANGELOG.md) and push a tag like `v1.2.3`.

## License

[MIT](LICENSE)
