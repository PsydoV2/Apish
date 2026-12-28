# Changelog

The section of a version is used as the text of its GitHub release.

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
