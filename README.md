# sparkplugbctl

Sparkplug B 3.0.0 CLI for MQTT monitoring, publishing, simulation and debugging.

[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![CI](https://github.com/otfabric/sparkplugbctl/actions/workflows/ci.yaml/badge.svg)](https://github.com/otfabric/sparkplugbctl/actions/workflows/ci.yaml)
[![Release](https://img.shields.io/github/v/release/otfabric/sparkplugbctl?include_prereleases)](https://github.com/otfabric/sparkplugbctl/releases)

sparkplugbctl is a command-line tool for exploring, monitoring, publishing,
simulating and debugging [Eclipse Sparkplug B 3.0.0](https://sparkplug.eclipse.org/specification/version/3.0/documents/sparkplug-specification-3.0.0.pdf)
MQTT infrastructure. Built in Go on
[go-sparkplugb](https://github.com/otfabric/go-sparkplugb).

---

## Install

```bash
curl -fsSL https://get.otfabric.io/sparkplugbctl | sh
```

```powershell
irm https://get.otfabric.io/sparkplugbctl.ps1 | iex
```

Linux (amd64, arm64, armv7), macOS (Intel, Apple silicon) and Windows (amd64, arm64). The installer verifies the release's SHA-256 checksum, installs per user without `sudo` (`~/.local/bin`, Windows `%LOCALAPPDATA%\OTFabric\bin`), and upgrades in place when run again. Pin a version with `OTF_VERSION=x.y.z`; for CI, containers and device images use `OTF_UNMANAGED_INSTALL=<dir>`; all options: [otfabric/install](https://github.com/otfabric/install#options). For offline machines, the archives and checksums are on [Releases](https://github.com/otfabric/sparkplugbctl/releases).

From source (Go 1.26.0+): `go install github.com/otfabric/sparkplugbctl@latest`

### Shell completion

Besides the commands and flags, the type in `--metric name:type=value` completes, and the TLS flags complete `.pem`, `.crt`, `.cer` and `.key` files.

```bash
# bash (needs the bash-completion package)
mkdir -p ~/.local/share/bash-completion/completions
sparkplugbctl completion bash > ~/.local/share/bash-completion/completions/sparkplugbctl

# zsh: a directory on your fpath, then restart the shell
mkdir -p ~/.zsh/completions && sparkplugbctl completion zsh > ~/.zsh/completions/_sparkplugbctl
# and once in ~/.zshrc:  fpath=(~/.zsh/completions $fpath); autoload -U compinit && compinit

# fish
mkdir -p ~/.config/fish/completions && sparkplugbctl completion fish > ~/.config/fish/completions/sparkplugbctl.fish
```

```powershell
# PowerShell: add this line to your profile ($PROFILE)
sparkplugbctl completion powershell | Out-String | Invoke-Expression
```

---

## Quick start

```bash
# Listen to all Sparkplug B traffic on a broker
sparkplugbctl listen --broker tcp://localhost:1883

# Simulate an edge node publishing temperature every 2 s
sparkplugbctl edge --group plant --node gw1 \
  --metric "temperature:Double=22.5" --interval 2s

# Decode a base64-encoded Sparkplug payload
base64 -d < payload.b64 | sparkplugbctl decode

# Run a host application that tracks every edge node
sparkplugbctl host --host-id scada --broker tcp://localhost:1883

# Run a passive application (no STATE, just tracking)
sparkplugbctl app --broker tcp://localhost:1883
```

---

## Commands

```
sparkplugbctl
├── listen         Subscribe to spBv1.0/# and decode Sparkplug payloads and STATE live
├── publish        Publish a single Sparkplug B payload with typed metrics
├── edge           Simulate a Sparkplug B edge node (birth, data, rebirth)
├── host           Simulate a Sparkplug B host application (STATE, tracking)
├── app            Run a Sparkplug B application (subscriber, no STATE)
├── decode         Decode a binary Sparkplug B Protobuf payload (stdin or file)
├── encode         Encode typed metrics into binary Sparkplug B Protobuf
├── completion     Generate shell completion (bash|zsh|fish|powershell)
└── version        Print version and build info
```

---

## Global flags

| Flag | Default | Description |
|------|---------|-------------|
| `--broker` | `tcp://localhost:1883` | MQTT broker URL |
| `--client-id` | per command, see below | MQTT client ID |
| `--username` | | MQTT username |
| `--password` | | MQTT password; deprecated, it shows in process listings and shell history: use `--password-file` or `SPARKPLUGBCTL_PASSWORD` |
| `--password-file` | | File holding the MQTT password; one trailing line end (`\n` or `\r\n`) is not part of it. Not together with `--password` |
| `--tls-cert` | | TLS client certificate file |
| `--tls-key` | | TLS client key file |
| `--tls-ca` | | TLS CA certificate file |
| `--json` | `false` | Output as JSON |

Without `--client-id`, `app`, `listen` and `publish` connect as
`sparkplugbctl-<command>-` and 8 random hex digits, e.g.
`sparkplugbctl-listen-3f9a0c1e`, a new one for each run: a broker disconnects a
client when another connects with its client ID, so two runs against one broker
must not share one. `host` connects as `sparkplugbctl-host-<host-id>` and `edge`
as `sparkplugbctl-edge-<group>-<node>`, after their Sparkplug identity, which
must be unique on the broker anyway. A `--client-id` is used as given.

`listen`, `publish`, `edge`, `host` and `app` log in with `--username` and the
password. MQTT carries a password only with a username: a password without
`--username` is not sent, and a warning says so on stderr.

The `--tls-*` files are used with a `tls://`, `ssl://`, `mqtts://` or `wss://`
broker URL (also `mqtt+ssl://` and `tcps://`). With any other scheme, or none,
the connection would not be encrypted: a `--tls-*` flag (or its
`SPARKPLUGBCTL_TLS_*` variable) together with such a URL is refused with exit
code 2 before anything connects, and the error names the flags, the URL and
its TLS form (since v0.9.0). For TLS give a TLS URL; for a connection
without TLS leave the `--tls-*` flags and their variables unset. A password in the user
information of `--broker` (`tcp://user:pass@host:1883`) is used to log in,
and printed as `xxxxx`.

---

## Usage

### listen

Subscribe to all Sparkplug B topics and decode payloads in real time. A
primary host's STATE message (JSON) is shown as such.

```bash
# All traffic
sparkplugbctl listen --broker tcp://localhost:1883

# Filter by group and node
sparkplugbctl listen --group plant --node gateway

# JSON output for scripting
sparkplugbctl listen --json
```

Example output:

```
[STATE] spBv1.0/STATE/scada
  online=true  ts=2026-10-27T11:12:18Z

[NBIRTH] spBv1.0/plant/NBIRTH/gw1
  seq=0  ts=2026-10-27T11:12:18Z
  bdSeq                 Int64    1
  Node Control/Rebirth  Boolean  false
  temperature           Double   22.5

[DBIRTH] spBv1.0/plant/DBIRTH/gw1/sensor1
  seq=1  ts=2026-10-27T11:12:18Z
  status  Boolean  true

[NDATA] spBv1.0/plant/NDATA/gw1
  seq=2  ts=2026-10-27T11:12:20Z
  temperature  Double  22.816084857923634
```

A metric with a quality property shows it, e.g. `quality=STALE`.

In the text output, the control characters, bidirectional formatting
characters, line and paragraph separators and bytes that are not UTF-8 of
names and string values are printed as Go escapes (`\x1b`, `\u202e`, `\xff`),
so that what other clients publish cannot act on the terminal; `--json`
carries the strings as they arrived. The metric lines of a message are
aligned in columns, in blocks of up to 4096 lines.

A message above `--max-payload` bytes (default 16777216, 16 MiB) is not
decoded: a line on stderr reports it, as for a payload that does not decode,
and `listen` goes on.

### edge

Simulate a Sparkplug B edge node with automatic lifecycle management and
periodic data publishing. Each device is born with one metric, `status`
(Boolean). Received NCMD and DCMD messages are reported; a rebirth request
is answered with new births.

`--group`, `--node` and every `--device` are Sparkplug IDs: not empty, valid
UTF-8, and without `/`, `+` or `#`, the rule of a topic segment in Sparkplug
B 3.0.0. They are checked first, before the node connects: any other value
ends the command with exit 3 and a message that names the flag and the value,
and nothing is published.

`--metric` and `--interval` are checked before the node connects too: a
metric that does not parse, or an interval that is not more than 0, ends the
command with exit 3 and nothing is published.

With `--primary-host`, the node waits for that host's STATE to be online
before its births. When the host goes offline, the node publishes NDEATH,
reconnects and waits again, as Sparkplug 3.0.0 requires.

```bash
# Default metrics (temperature, humidity, pressure)
sparkplugbctl edge --group plant --node gateway

# Custom metrics and devices
sparkplugbctl edge --group plant --node gw1 \
  --device sensor1 --device sensor2 \
  --metric "temperature:Double=22.5" \
  --metric "pressure:Double=1013.25" \
  --interval 2s

# With primary host awareness
sparkplugbctl edge --group plant --node gw1 --primary-host scada
```

Example output:

```
[INFO]  state: disconnected -> connecting
[INFO]  state: connecting -> subscribing
[INFO]  state: subscribing -> waiting_for_primary_host
Connected to tcp://localhost:1883 as plant/gw1
Waiting for primary host scada to be online
Publishing data every 2s (Ctrl+C to stop)
[INFO]  state: waiting_for_primary_host -> online
Published NBIRTH (1 metrics)
Published DBIRTH for sensor1
Published NDATA (1 metrics)
^C
Shutting down edge node...
Published DDEATH for sensor1
Disconnected
```

### host

Run a Sparkplug B host application that publishes STATE birth/death
certificates and tracks all edge nodes.

```bash
sparkplugbctl host --host-id scada --broker tcp://localhost:1883
```

Example output:

```
[INFO]  host state: disconnected -> connecting
[INFO]  host state: connecting -> connected
Host scada online (broker: tcp://localhost:1883)
Listening for edge activity (Ctrl+C to stop)
[NBIRTH] plant/gw1 (3 metrics)
[DBIRTH] plant/gw1/sensor1 (1 metrics)
[NDATA]  plant/gw1 (1 metrics)
^C
Shutting down host...
[INFO]  host state: connected -> disconnected
Disconnected
```

`host` prints one `[NDEATH]` per death of an edge node. A second NDEATH of an
edge node that is already offline is not printed: the will that the broker
publishes after an MQTT 5.0 edge node's own NDEATH and its DISCONNECT with
reason code 0x04 (Sparkplug B 3.0, 6.4.25), or the same NDEATH delivered twice.

`host` and `app` print on goroutines of their own: the MQTT client handles the
messages of every edge node, and reads the answers to its keepalive, on one
goroutine, which must not wait for a standard output that does not keep up (a
pipe whose reader stopped, a paused terminal). Up to 1024 lines wait for
standard output, and as many for standard error; a line beyond that is dropped,
and `dropped <n> events: standard output did not keep up` (with `--json`, a
`DROPPED` line, see [docs/json-output.md](docs/json-output.md)) comes before
the next line printed. When the command stops it waits at most 2 s for each,
and stderr names the events that were not printed.

### app

Run a Sparkplug B application that subscribes to all Sparkplug B traffic and
tracks edge nodes and devices — without publishing STATE birth/death
certificates. Use this when you want passive monitoring or when another tool is
the primary host.

```bash
# Monitor all edge activity
sparkplugbctl app --broker tcp://localhost:1883

# Filter by group
sparkplugbctl app --group plant

# JSON output for scripting
sparkplugbctl app --json
```

Example output:

```
[INFO]  application state: disconnected -> connecting
[INFO]  application state: connecting -> connected
Application mode (no STATE) — broker: tcp://localhost:1883
Listening for edge activity (Ctrl+C to stop)
2026-10-27T12:12:18+01:00  [NBIRTH] plant/gw1 (3 metrics)
2026-10-27T12:12:18+01:00  [DBIRTH] plant/gw1/sensor1 (1 metrics)
2026-10-27T12:12:20+01:00  [NDATA]  plant/gw1 (1 metrics)
2026-10-27T12:12:30+01:00  [NDEATH] plant/gw1
^C
Shutting down application...
[INFO]  application state: connected -> disconnected
[INFO]  application state: disconnected -> closed
Disconnected
```

As with `host`, a second NDEATH of an edge node that is already offline is not
printed, in text or JSON.

### publish

Publish a single Sparkplug B payload with typed metrics. `--topic` is the
topic to publish to, without the `+` and `#` wildcards of a subscription, and
`--seq` is 0 to 255, the range of a Sparkplug sequence number; either refused
ends the command with exit 3 before it connects.

```bash
sparkplugbctl publish \
  --topic "spBv1.0/plant/NDATA/gateway" \
  --metric "temperature:Double=23.1" \
  --metric "status:Boolean=true" \
  --seq 5
```

### decode

Decode a binary Sparkplug B Protobuf payload from stdin or a file. Convert
hex or base64 to binary first. An input above `--max-payload` bytes (default
16777216, 16 MiB) is refused with exit 3, after reading one byte more than
the bound.

```bash
# From a file
sparkplugbctl decode --file payload.bin

# Binary on stdin
sparkplugbctl encode --metric "temperature:Double=23.1" | sparkplugbctl decode

# From hex or base64
xxd -r -p payload.hex | sparkplugbctl decode
base64 -d < payload.b64 | sparkplugbctl decode

# JSON output
sparkplugbctl decode --file payload.bin --json
```

Example output:

```
seq=5  ts=2026-10-27T11:09:22Z
  temperature  Double   23.1
  status       Boolean  true
```

### encode

Encode typed metrics into a binary Sparkplug B Protobuf payload.

```bash
# To stdout (pipe to file or another tool)
sparkplugbctl encode \
  --metric "temperature:Double=22.5" \
  --metric "status:Boolean=true" \
  > payload.bin

# To file, with a sequence number
sparkplugbctl encode --file payload.bin --seq 5 \
  --metric "temperature:Double=22.5"

# Base64 output
sparkplugbctl encode --metric "temperature:Double=22.5" | base64
```

### completion

Generate shell completion scripts for bash, zsh, fish and PowerShell; how to install them: [Shell completion](#shell-completion).

### version

```bash
sparkplugbctl version
sparkplugbctl version --json
```

One line on stdout. A release build:

```
sparkplugbctl 0.4.0 (tag v0.4.0, commit 1802d0f9afe8642d1e278120b76fcdfac967cb9e, built 2026-11-05T15:41:49Z, go-sparkplugb 0.3.3, go1.27.3, darwin/arm64)
```

A development build (`go build`, `go run`, or `make build` off a tag; `go install …@vX.Y.Z` reports that version):

```
sparkplugbctl dev (commit 1802d0f9afe8642d1e278120b76fcdfac967cb9e-dirty, built unknown, go-sparkplugb 0.3.3, go1.27.3, darwin/arm64)
```

With `--json` (or `SPARKPLUGBCTL_FORMAT=json`) it prints one JSON object; the fields are in [docs/json-output.md](docs/json-output.md#version).

```json
{"name":"sparkplugbctl","version":"0.4.0","tag":"v0.4.0","commit":"1802d0f9afe8642d1e278120b76fcdfac967cb9e","built":"2026-11-05T15:41:49Z","libraries":[{"name":"go-sparkplugb","version":"0.3.3"}],"go":"go1.27.3","platform":"darwin/arm64"}
```

---

## Examples

Runnable shell scripts are in the [`examples/`](examples/) directory:

| Script | Description |
|--------|-------------|
| [`01-listen.sh`](examples/01-listen.sh) | Subscribe to all Sparkplug B traffic |
| [`02-edge-node.sh`](examples/02-edge-node.sh) | Simulate an edge node with devices and metrics |
| [`03-host-app.sh`](examples/03-host-app.sh) | Run a host application (STATE + tracking) |
| [`04-application.sh`](examples/04-application.sh) | Run an application subscriber (no STATE) |
| [`05-encode-decode.sh`](examples/05-encode-decode.sh) | Encode metrics to binary and decode back |
| [`06-publish.sh`](examples/06-publish.sh) | Publish a single Sparkplug B payload |
| [`07-edge-with-host.sh`](examples/07-edge-with-host.sh) | Full scenario: host + edge + listener |

```bash
# Run any example (start a local broker first)
./examples/02-edge-node.sh
```

---

## Supported metric types

`--metric` (on `publish`, `encode` and `edge`) takes `Int8`, `Int16`,
`Int32`, `Int64`, `UInt8`, `UInt16`, `UInt32`, `UInt64`, `Float`, `Double`,
`Boolean` (or `Bool`), `String`, `Text`, `UUID` and `Bytes` (the value's
UTF-8 bytes); type names are case-insensitive.

Metric syntax: `name:Type=value` — for example `temperature:Double=22.5` or
`active:Boolean=true`.

`listen` and `decode` show metrics of every datatype a payload carries,
including `DateTime`, arrays, `DataSet` and `Template`.

---

## Environment variables

Every global flag can be set via an environment variable. The flag takes
precedence when both are set; `--password` on the command line also takes
precedence over `SPARKPLUGBCTL_PASSWORD_FILE`, and `--password-file` over
`SPARKPLUGBCTL_PASSWORD`. Both variables set is a usage error (exit 2).

| Variable | Flag | Default |
|----------|------|---------|
| `SPARKPLUGBCTL_BROKER` | `--broker` | `tcp://localhost:1883` |
| `SPARKPLUGBCTL_CLIENT_ID` | `--client-id` | per command, see [Global flags](#global-flags) |
| `SPARKPLUGBCTL_USERNAME` | `--username` | |
| `SPARKPLUGBCTL_PASSWORD` | `--password` | |
| `SPARKPLUGBCTL_PASSWORD_FILE` | `--password-file` | |
| `SPARKPLUGBCTL_TLS_CERT` | `--tls-cert` | |
| `SPARKPLUGBCTL_TLS_KEY` | `--tls-key` | |
| `SPARKPLUGBCTL_TLS_CA` | `--tls-ca` | |
| `SPARKPLUGBCTL_JSON` | `--json` | `false` |
| `SPARKPLUGBCTL_FORMAT` | `json` sets `--json`; `SPARKPLUGBCTL_OUTPUT_FORMAT` is accepted too | |

Exit codes are listed in [docs/exitcodes.md](docs/exitcodes.md), and the `--json` output is described in [docs/json-output.md](docs/json-output.md).

---

## Building and development

| Target | Description |
|--------|-------------|
| `make build` | Build the binary to `bin/sparkplugbctl` |
| `make test` | Run all tests |
| `make lint` | Run `staticcheck` (`make vet` runs `go vet`) |
| `make install` | Install to `$GOPATH/bin` |
| `make clean` | Remove build artifacts |

```bash
git clone https://github.com/otfabric/sparkplugbctl.git
cd sparkplugbctl
make build
make test
```

---

## License

MIT — see [LICENSE](LICENSE).

## When CI runs

| Event | Workflow | What runs |
|---|---|---|
| Pull request | `pr.yml` | `docs.yml` (docsync, otfabric-policy) always; `ci.yaml` unless every changed file is documentation; then `OT Fabric Required Checks` |
| Push to a branch | none | nothing; dispatch `ci.yaml` to test a branch without a pull request |
| Push to `main` | `docs.yml` | the light checks; the merged commit was tested as the pull request's merge commit |
| Release | `release.yaml` | the release workflow tests the release commit again |

Documentation means an added or modified `*.md` file outside `.github/`, `testdata/` and `vendor/`, other than `AGENTS.md` and `CLAUDE.md`. A deleted or renamed document, or any other file, runs everything. `OT Fabric Required Checks` fails unless every job that applies succeeded; its summary lists them.
