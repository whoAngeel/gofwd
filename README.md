# gofwd

Named, stable local ports for services on your remote dev VM, with SSH tunnels managed for you.

[![Go Reference](https://pkg.go.dev/badge/github.com/whoAngeel/gofwd.svg)](https://pkg.go.dev/github.com/whoAngeel/gofwd)
[![CI](https://github.com/whoAngeel/gofwd/actions/workflows/ci.yml/badge.svg)](https://github.com/whoAngeel/gofwd/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/whoAngeel/gofwd)](https://github.com/whoAngeel/gofwd/releases)

<img src="./demo.gif" alt="gofwd demo" width="700">

## Why

You run several services on a remote dev VM and reach them by hand:

```sh
ssh -N -L 8080:localhost:8080 devvm
```

Then the usual pain shows up: one command per port, local ports already taken, ports that change between sessions (breaking bookmarks, `.env` files and OAuth callbacks), and hung tunnels piling up.

`gofwd` gives each remote port a **name** and a **stable local port**, keeps all tunnels of a host on one managed SSH connection, and remembers everything for next time. Nothing is installed on the remote.

## Install

```sh
go install github.com/whoAngeel/gofwd/cmd/gofwd@latest
```

Make sure `$(go env GOPATH)/bin` is on your `PATH`:

```sh
export PATH="$PATH:$(go env GOPATH)/bin"
```

Or download a prebuilt binary from [Releases](https://github.com/whoAngeel/gofwd/releases) (linux/darwin, amd64/arm64), archived as `gofwd_<os>_<arch>.tar.gz`:

```sh
curl -fsSL https://github.com/whoAngeel/gofwd/releases/latest/download/gofwd_linux_amd64.tar.gz \
  | tar xz -C ~/.local/bin gofwd
```

**Upgrade:** rerun the same command (or download the latest archive). **Verify:** `gofwd --version`.

Requires the OpenSSH client locally and `ss`, `netstat` or `lsof` on the remote.

## Quick start

Hosts are anything `ssh` understands (a name from `~/.ssh/config` or `user@host`). Examples use `devvm`.

```sh
gofwd scan devvm                    # what is listening on the remote?
gofwd up devvm 8080 5432=db         # forward 8080, and 5432 named "db"
gofwd ls                            # active tunnels
gofwd                               # open the TUI
gofwd down --all                    # close everything
```

```
ALIAS  HOST    REMOTE → LOCAL  STATUS  URL
-      devvm   8080 → 8080     up      http://localhost:8080
db     devvm   5432 → 5432     up      http://localhost:5432
```

## TUI

Run `gofwd` in a terminal to open it. On start it **restores stale tunnels immediately** and keeps **auto-restore on** (every 10s). `gofwd tui` opens it with auto-restore off; `gofwd tui --watch` is the same as bare `gofwd`. When stdin or stdout is not a terminal (pipes, scripts, CI), bare `gofwd` prints help instead.

Press `?` in the TUI for every shortcut.

| Group | Key | Action |
| ----- | --- | ------ |
| Tunnels | `u` | Start the selected forward (also works on `down` rows) |
| | `d` | Stop the selected forward |
| | `r` | Restore all stale tunnels |
| | `o` | Open the URL in the browser |
| Edit | `a` | Rename alias |
| | `x` | Forget forward (asks first; closes it if active) |
| | `y` | Copy URL (or `localhost:<port>` for non-HTTP) |
| | `s` | Scan a host and start ports from the result |
| Profiles | `p` | Saved profiles (`enter` starts one) |
| | `space` | Mark / unmark a forward (`esc` clears marks) |
| | `P` | Save marked forwards (one host) as a profile |
| View | `/` | Filter by host, alias or port |
| | `w` | Toggle auto-restore (restores right away when turned on) |
| | `↑`/`k` `↓`/`j` | Move |
| | `?` | Show / close help |
| | `q` / `ctrl+c` | Quit |

Notes:

- ssh must not prompt on the screen the TUI owns, so inside it ssh runs with `BatchMode=yes`, no stdin, and its stderr goes to `ssh.log` next to the state file (`~/.local/state/gofwd/ssh.log`). If a host needs a passphrase or host-key confirmation, run `gofwd up <host> <port>` once from the shell.
- Copy uses the OSC 52 terminal sequence. In tmux enable it with `set -g set-clipboard on`.

## CLI reference

| Command | What it does | Example |
| ------- | ------------ | ------- |
| `scan <host> [--all]` | List listening TCP ports (hides 22 unless `--all`) | `gofwd scan devvm` |
| `up <host> <target>... [--open]` | Open forwards | `gofwd up devvm 3000=web --open` |
| `ls [--all]` | List active tunnels; `--all` includes stopped ones | `gofwd ls -a` |
| `down [target...] [--all]` | Close forwards | `gofwd down devvm:db` |
| `restore [host...] [--watch] [--interval 30s]` | Re-establish stale tunnels; `--watch` keeps running (interval ≥ 1s) | `gofwd restore --watch` |
| `alias <target> <alias>` | Rename an alias | `gofwd alias db postgres` |
| `forget <target> [--force]` | Remove a saved forward (`--force` closes it first) | `gofwd forget devvm:8080 --force` |
| `profile save <host> <name> <ports>...` | Save a named set of remote ports | `gofwd profile save devvm app 8080=web 5432=db` |
| `profile ls` / `profile rm <host> <name>` | List / remove profiles | `gofwd profile rm devvm app` |
| `tui [--watch]` | Open the TUI | `gofwd tui --watch` |

### Targets

| Target | Meaning | Used by |
| ------ | ------- | ------- |
| `8080` | Remote port 8080 | `up`, `down` (as `host:port`) |
| `db` | Alias saved earlier | `up`, `down`, `alias`, `forget` |
| `5432=db` | Port 5432, named `db` | `up` |
| `devvm:db` | Alias on a specific host | `down`, `alias`, `forget` |
| `devvm:8080` | Port on a specific host | `down`, `alias`, `forget` |
| `@app` | Every port of profile `app` | `up`, `down` |
| `devvm:@app` | Profile on a specific host | `down` |

Aliases are lowercase letters, digits, `-` and `_` (1–32 chars, starting with a letter or digit) and unique per host.

## Profiles

A profile is a named set of remote ports on a host, to open or close a whole stack at once. It stores remote ports only; local ports and aliases live in the saved forwards.

```sh
gofwd profile save devvm app 8080=web 5432=db 6379=redis
gofwd up devvm @app          # open them all (plus extras: gofwd up devvm @app 9000)
gofwd down @app              # close them (devvm:@app if several hosts have "app")
gofwd profile rm devvm app   # saved forwards and aliases are kept
```

In the TUI: mark forwards with `space`, then `P`.

## How it works

`gofwd` drives your system `ssh`. For each host it starts one master connection (`ssh -M -N -f`, `ControlMaster=yes`, `ControlPersist=yes`) and adds or removes forwards with `ssh -O forward` / `-O cancel`. `ssh -O check` tells whether the master is alive, `-O exit` stops it. Sockets live in `$XDG_RUNTIME_DIR/gofwd` (or a per-user dir under the OS temp dir).

- Tunnels bind to `127.0.0.1` only.
- `~/.ssh/config` is respected: ProxyJump, keys and ssh-agent work as usual.
- **Stable local ports:** same as the remote port if free, else remote + 10000, else a random free one. The choice is persisted and reused; `gofwd` warns when it has to move a port.
- **Remote discovery** runs `ss -tlnpH`, falling back to `netstat -tlnp`, then `lsof -nP -iTCP -sTCP:LISTEN`. Nothing is installed remotely.
- In `ls`, `stale` means recorded as active but no longer live (for example the connection dropped).

### Do tunnels survive closing gofwd?

**Yes.** The master is a detached `ssh` process, not a child of gofwd or the TUI, so quitting the TUI leaves tunnels running. They end when:

- you run `gofwd down` / `gofwd forget`;
- the network drops (ssh gives up after ~45s without server replies: `ServerAliveInterval=15`, `ServerAliveCountMax=3`);
- the machine sleeps or reboots;
- you log out and systemd has `KillUserProcesses=yes`.

Auto-restore only runs while the TUI (or `gofwd restore --watch`) is running; otherwise run `gofwd restore` yourself.

## State

`$XDG_STATE_HOME/gofwd/state.json` (default `~/.local/state/gofwd/state.json`), format version 2. It holds the local port and alias of each forward, the active set and the profiles. Each operation takes a file lock (`flock`) and writes atomically, so concurrent gofwd commands are safe. gofwd v0.4 and older cannot read version 2.

## Troubleshooting

- **Process shows `-` in `scan`:** names are only visible for processes of your remote user; gofwd does not use sudo.
- **Auth fails inside the TUI:** ssh runs in `BatchMode` there. Run `gofwd up <host> <port>` once from the shell (or `ssh-add`), then go back. Details are in `ssh.log`.
- **"local port busy … using N":** another process had the port, so gofwd picked and saved a new one.
- **ssh.log:** `~/.local/state/gofwd/ssh.log` (next to the state file).
- **Stuck master:** `gofwd down --all`, or `ssh -O exit -S <socket> devvm` using a socket from `$XDG_RUNTIME_DIR/gofwd`.

## Roadmap

- Homebrew tap
- v1.0 with a frozen state format

## Built with

[Cobra](https://github.com/spf13/cobra), [Fang](https://github.com/charmbracelet/fang) and [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## License

MIT
