# gofwd

Named, stable local ports for services on your remote dev VM, with SSH tunnels managed for you.

<img src="./demo.gif" alt="gofwd demo" width="700">

## Why

You run services on a remote dev VM and reach them with:

```sh
ssh -N -L 8080:localhost:8080 devvm
```

Then the usual pain shows up:

- You have to remember (or re-type) that command for every port.
- The local port is already taken, so you pick another one and lose track of it.
- Ports change between sessions, which breaks bookmarks, `.env` files and OAuth callbacks.
- Hung tunnels pile up in the background.

`gofwd` gives each remote port a stable local port (and optionally a name), opens the tunnels over a single SSH connection per host, and remembers everything for next time.

## Features

- Scans remote listening TCP ports, with the process name when visible.
- Stable local ports: the same as the remote port if free, otherwise remote + 10000, otherwise one picked by the OS. The choice is persisted and reused, and `gofwd` warns when it has to fall back.
- Per-host aliases (`5432=db`) so you can say `gofwd down db` instead of remembering numbers.
- One SSH ControlMaster connection per host, shared by all its tunnels.
- Respects `~/.ssh/config`: hosts, users, keys, ProxyJump and ssh-agent all work as usual.
- Nothing is installed on the remote.
- Tunnels are bound to `127.0.0.1` only.
- Prints a clickable `http://localhost:<port>` URL; `--open` opens it in your browser.

## Install

With Go:

```sh
go install github.com/whoAngeel/gofwd/cmd/gofwd@latest
```

Make sure `$(go env GOPATH)/bin` is on your `PATH`, e.g. add this to `~/.zshrc`:

```sh
export PATH="$PATH:$(go env GOPATH)/bin"
```

Or grab a prebuilt binary from [GitHub Releases](https://github.com/whoAngeel/gofwd/releases) (linux/darwin, amd64/arm64):

```sh
# Linux, amd64
curl -fsSL https://github.com/whoAngeel/gofwd/releases/latest/download/gofwd_linux_amd64.tar.gz \
  | tar xz -C ~/.local/bin gofwd

# macOS, Apple Silicon
curl -fsSL https://github.com/whoAngeel/gofwd/releases/latest/download/gofwd_darwin_arm64.tar.gz \
  | tar xz -C ~/.local/bin gofwd
```

Replace `<os>_<arch>` (`linux`/`darwin`, `amd64`/`arm64`) as needed, and make sure the target directory is on your `PATH`.

**Updating:** rerun the same command.

## Usage

Hosts are anything `ssh` understands: a name from `~/.ssh/config` or `user@host`. The examples below use a host called `devvm`.

```sh
# See what's listening on the remote
gofwd scan devvm

# Forward port 8080, and port 5432 under the alias "db"
gofwd up devvm 8080 5432=db

# Forward port 3000 as "web" and open it in the browser
gofwd up devvm 3000=web --open

# List tunnels (also: gofwd list)
gofwd ls

# Also list stopped forwards (remembered but not up), shown as "down"
gofwd ls --all

# Close forwards
gofwd down db
gofwd down devvm:web
gofwd down devvm:8080
gofwd down --all

# Re-establish active tunnels that went stale (all hosts, or only devvm)
gofwd restore
gofwd restore devvm

# Keep watching and restore tunnels as they break (Ctrl+C to stop)
gofwd restore --watch --interval 30s

# Rename an alias, or drop a saved forward (--force closes it first if active)
gofwd alias db postgres
gofwd forget devvm:web
gofwd forget devvm:8080 --force
```

Sample `gofwd ls` output:

```
ALIAS  HOST    REMOTE → LOCAL  STATUS  URL
-      devvm   8080 → 8080     up      http://localhost:8080
db     devvm   5432 → 5432     up      http://localhost:5432
web    devvm   3000 → 13000    up      http://localhost:13000
```

### Targets

`gofwd up <host> <target>...` accepts three forms:

| Target       | Meaning                                              |
| ------------ | ---------------------------------------------------- |
| `8080`       | Forward remote port 8080                             |
| `db`         | Forward the port previously saved under alias `db`   |
| `5432=db`    | Forward port 5432 and name it `db`                   |

Aliases are lowercase letters, digits, `-` and `_` (1–32 characters, starting with a letter or digit). They are unique per host. `gofwd down` accepts `alias`, `host:alias` or `host:port`; if the same alias exists on several hosts, use `host:alias` to say which one.

### Profiles

A profile is a named set of remote ports on a host, so you can open or close a whole stack at once. Profiles store remote ports only; local ports and aliases stay in the saved forwards (a port that was never forwarded gets its local port when you run `up`).

```sh
# Save a profile (nothing is opened yet)
gofwd profile save devvm app 8080=web 5432=db 6379=redis 3000=api

# List profiles
gofwd profile ls

# Open every port of the profile, optionally with extra targets
gofwd up devvm @app
gofwd up devvm @app 9000

# Close the profile's active forwards (use devvm:@app if several hosts have "app")
gofwd down @app

# Remove the profile (saved forwards and aliases are kept)
gofwd profile rm devvm app
```

> **Note:** the state file is now version 2 (it gained a `profiles` section). gofwd v0.4 and older cannot read it, so upgrade gofwd on every machine that shares the file.

## TUI

```sh
gofwd tui
gofwd tui --watch   # start with auto-restore on
```

A full-screen view of your tunnels (host, remote and local port, alias, status, URL) that refreshes every 3 seconds. Stopped forwards stay in the list as `○ down`, so after `d` you can bring them back with `u`.

The footer shows only the most common keys on a single line; press `?` for every shortcut, grouped by Tunnels, Edit, Profiles and View (`?` or `esc` closes it).

| Key               | Action                                                    |
| ----------------- | --------------------------------------------------------- |
| `↑`/`k`, `↓`/`j`  | Move the selection                                        |
| `u`               | Bring the selected forward up (also works on `down` rows) |
| `d`               | Close the selected forward                                |
| `o`               | Open the selected URL in the browser                      |
| `r`               | Restore every stale tunnel                                |
| `w`               | Toggle auto-restore: every 10s, restore tunnels that stopped working (header shows `⟳ auto-restore`) |
| `s`               | Scan a host: pick a known host or type one, then select ports and start them |
| `p`               | Pick a saved profile (`enter` brings it up, `esc` goes back) |
| `a`               | Rename the alias of the selected forward (`enter` saves, `esc` cancels) |
| `x`               | Forget the selected forward (asks first; `y` confirms, `n`/`esc` cancels; an active tunnel is closed) |
| `space`           | Mark or unmark the selected forward (`◆`); `esc` clears the marks |
| `P`               | Save the marked forwards (or the selected one) as a profile; they must share one host |
| `y`               | Copy the selected URL (or `localhost:<port>` for non-HTTP services) to the clipboard |
| `/`               | Filter by host, alias or port (`enter` keeps it, `esc` clears it) |
| `?`               | Show or hide the full list of shortcuts (a grouped overlay) |
| `q` / `ctrl+c`    | Quit                                                      |

In the scan result (`s`), `↑`/`↓` move, `space` selects ports, `enter` starts the selected ports in one go (or the highlighted one if none is selected; ports already up are skipped), `a` shows port 22, and `esc` closes. Copying uses the OSC 52 terminal sequence, so it needs a terminal that supports it (most modern ones do; inside tmux enable `set-clipboard on`). Auto-restore reports what it restored in the status bar, and warns when a tunnel had to move to another local port.

ssh must never prompt on the screen the TUI owns, so inside the TUI it runs with `BatchMode=yes`, no stdin, and its stderr goes to `ssh.log` next to the state file (`~/.local/state/gofwd/ssh.log` by default). If a host needs a passphrase or host-key confirmation, the TUI shows an error pointing to that log; run `gofwd up <host> <port>` once from the shell to authenticate, then go back to the TUI.

## How it works

`gofwd` drives your system `ssh` binary. For each host it starts one master connection (`-M`, with `ControlMaster`/`ControlPersist`) and adds or removes forwards on it with `ssh -O forward` and `ssh -O cancel`. `ssh -O check` tells whether the master is alive, and `ssh -O exit` shuts it down.

Master sockets live in `$XDG_RUNTIME_DIR/gofwd`, or in a per-user directory under the OS temp dir when that variable is unset.

State is kept in `$XDG_STATE_HOME/gofwd/state.json` (falling back to `~/.local/state/gofwd/state.json`). It remembers which local port each remote port got, its alias, and which tunnels are active:

```json
{
  "version": 2,
  "mappings": {
    "devvm:5432": { "local": 5432, "alias": "db" },
    "devvm:3000": { "local": 13000, "alias": "web" }
  },
  "active": ["devvm:5432", "devvm:3000"],
  "profiles": {
    "devvm": { "app": [3000, 5432] }
  }
}
```

`gofwd scan` runs `ss -tlnpH` on the remote, falling back to `netstat -tlnp` and then `lsof -nP -iTCP -sTCP:LISTEN`, and uses the first one that works.

In `gofwd ls`, the `STATUS` column is `up` when the tunnel is live. `stale` means it is recorded as active but is no longer live (for example, the SSH connection dropped).

## Requirements

- OpenSSH client on your machine.
- A remote Linux host with `ss`, `netstat` or `lsof` (all standard).

## Limitations

- Process names are only visible for processes owned by your remote user (`gofwd` doesn't use sudo).
- Stale tunnels are not reconnected on their own: run `gofwd restore`, or keep `gofwd restore --watch` running. If another process took a tunnel's local port, `restore` picks a new one and warns. `--interval` must be at least 1s.

## Roadmap

- Auto-reconnect
- Clickable OSC 8 links
- Native Go SSH backend
- Homebrew tap

## Built with

[Cobra](https://github.com/spf13/cobra), [Fang](https://github.com/charmbracelet/fang) and [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## License

TBD
