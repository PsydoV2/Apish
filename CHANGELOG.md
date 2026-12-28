# Changelog

The section of a version is used as the text of its GitHub release.

## 0.3.0

This release lets requests build on each other, and lets you share them with your team.

### Capture values from responses

- Press `v` in a response to pick a value, such as a token or an ID. It becomes a variable that any other request can use as `{{variable}}`.
- The rule is kept with the request and runs again after each successful response. Log in once more, and the new token is in place.
- Rules read JSON bodies (`data.items[0].id`) and headers (`header:Location`).

### Requests in your repository

- Save requests to `.apish` in your project, one readable JSON file each, and commit them like any other file.
- apish finds them from any subdirectory of the repository and lists them above your personal ones.
- Environments stay on your machine. If a request contains something that looks like a secret, apish warns before saving it to the project.

### Fixed

- Control characters in responses and saved requests can no longer disturb lists and tables.

## 0.2.0

This release is about working on a request without interruptions, and about giving the interface more room.

### More room

- Every screen fills the terminal, with the keys at the bottom. Before, most terminals got a condensed layout without any spacing.
- From 140 columns on, request and response are shown side by side.
- Input fields, tables and the body editor grow with the window.
- The menu shows what is going on: the request you were working on, the active environment, the running webhook catcher.

### New

- Your request is kept when you go to the menu, switch the environment or browse the history. `ctrl+n` starts a new one.
- `ctrl+e` switches the environment without leaving the request.
- `ctrl+f` searches the history by method, URL and status. It also shows when a request was sent and how long it took.
- `r` in the response sends the request again, `ctrl+g` goes back to the last response.
- Variables without a value are shown in the form and have to be confirmed before sending. Until now, `{{token}}` was sent literally.

### Changed

- `Esc` in the response leads back to the request instead of the menu. Use `q` for the menu.
- `ctrl+e`, `ctrl+f` and `ctrl+n` no longer move the cursor in text fields.

## 0.1.1

- Install scripts for Windows, macOS and Linux that verify the checksum.
- New README.

## 0.1.0

First release with packages for Windows, macOS and Linux.

- Requests with params, headers, auth and JSON or raw body
- Environments with `{{variables}}`, collections and history
- Import and export of curl commands
- Webhook catcher that can replay captured requests
- Search in responses
