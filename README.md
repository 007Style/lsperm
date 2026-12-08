<div align="center">

# 🔐 lsperm

### *Which apps have which privacy permissions?*

![Version](https://img.shields.io/badge/version-1.0.0-blue)
![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-lightgrey)
![License](https://img.shields.io/badge/license-MIT-green)
![Go](https://img.shields.io/badge/built%20with-Go-00ADD8)
[![Download](https://img.shields.io/badge/%E2%AC%87%EF%B8%8F%20Download-latest%20release-brightgreen)](https://github.com/007Style/lsperm/releases/latest)

**Who can see your screen, hear your mic, and read your whole disk? Let's ask. 🔍**

</div>

---

## ✨ What is lsperm?

`lsperm` makes your operating system's privacy permissions **readable and auditable**. On macOS it reads the TCC database that backs *System Settings → Privacy & Security*, so you can see — in one table — every app that can use your camera, microphone, screen, keystrokes or whole disk, and **when that grant last changed**.

- One table instead of clicking through a dozen Settings panes
- `-r` **risky mode**: only allowed screen-recording, keystroke, accessibility, full-disk, camera and microphone grants
- Group by app or by permission (`-p`); filter by app (`-a`) or permission (`-s`)
- Shows **when each grant last changed**, so stale grants stand out
- macOS (TCC), Windows (ConsentStore registry) and Linux (Flatpak portals)

---

## 🖥️ Platform support

| Platform | Support | Notes |
|---|---|---|
| macOS | ✅ Full | Reads TCC.db with the system sqlite3. Your terminal needs **Full Disk Access** to read it |
| Linux | 🟡 Partial | Flatpak portal permissions only — native Linux apps have no central permission store |
| Windows | 🟡 Partial | Camera / microphone / location etc. from the ConsentStore registry; other categories are not covered |

> Honest status: each build is cross-compiled for all six targets (macOS / Linux / Windows × amd64 / arm64), but it is **only run live on the platform marked as tested** in the release notes. Platforms marked Partial/n/a say so at runtime instead of failing mysteriously.

## 🎭 When you would reach for it

| Situation | What happens |
|---|---|
| 🧹 Spring cleaning your Mac. | `lsperm -r` lists only the scary grants: screen recording, keystrokes, accessibility, full disk, camera, microphone. |
| 📹 "Which app turned my camera light on?" | `lsperm -s camera` shows who is even allowed to. |
| 🗓️ You granted something two years ago and forgot. | The CHANGED column shows when each grant last moved, so stale permissions stand out. |

---

## ⚡ Install

**Download** a prebuilt binary from the [latest release](https://github.com/007Style/lsperm/releases/latest) — no runtime required:

| Platform | File |
|---|---|
| macOS (Apple Silicon) | `lsperm-1.0.0-darwin-arm64.tar.gz` |
| macOS (Intel) | `lsperm-1.0.0-darwin-amd64.tar.gz` |
| Linux (x86-64) | `lsperm-1.0.0-linux-amd64.tar.gz` |
| Linux (ARM64) | `lsperm-1.0.0-linux-arm64.tar.gz` |
| Windows (x86-64) | `lsperm-1.0.0-windows-amd64.zip` |
| Windows (ARM64) | `lsperm-1.0.0-windows-arm64.zip` |

```sh
# macOS / Linux example
tar -xzf lsperm-1.0.0-darwin-arm64.tar.gz
sudo mv lsperm-1.0.0-darwin-arm64/lsperm /usr/local/bin/
```

**Or build from source** (Go 1.21+):

```sh
git clone https://github.com/007Style/lsperm.git
cd lsperm && go build -o lsperm .
```

Verify downloads against `SHA256SUMS.txt` in the release.

---

## 🛠️ Usage

```
lsperm [-a APP] [-s PERMISSION] [-p] [-r] [-d] [-db FILE]
```

| Flag | Description |
|---|---|
| `-a TEXT` | Only apps whose name contains TEXT |
| `-s TEXT` | Only permissions whose name contains TEXT (e.g. `camera`) |
| `-p` | Group by permission instead of by app |
| `-r` | Risky only — allowed high-risk grants |
| `-d` | Include denied entries (default: allowed only) |
| `-db FILE` | macOS: read a specific TCC.db (for example a copy) |
| `-V / -h` | Version / help |

---

## 📋 Examples

**Who can see my screen, record my keystrokes or read my whole disk?**

```sh
lsperm -r
```
```
APP          PERMISSION        STATUS   CHANGED
rec          Screen Recording  allowed  2024-03-09
us.zoom.xos  Camera            allowed  2023-11-14

2 grant(s)  (red = high-risk)
```

**Everything one app can do**

```sh
lsperm -a zoom
```

**Who has the camera?**

```sh
lsperm -s camera -p
```

**Audit a copy of the database**

```sh
cp ~/Library/Application\ Support/com.apple.TCC/TCC.db /tmp/ && lsperm -db /tmp/TCC.db -r
```

---

## 🔍 How it works

```
lsperm
  │
  ├─ macOS    sqlite3 -readonly TCC.db  (user DB + system DB)
  │             select service, client, client_type, auth_value, last_modified from access
  │             kTCCServiceCamera → "Camera", auth_value 2 → allowed
  ├─ Windows  reg query ...\CapabilityAccessManager\ConsentStore /s
  └─ Linux    flatpak permissions
        │
        ▼
  filter → sort → table   (risky permissions in red)
```

---

## ⚠️ Limits (read these)

- **macOS needs Full Disk Access.** Without it the database is unreadable and `lsperm` says exactly how to grant it. It never tries to bypass this.
- **Read-only.** `lsperm` never changes a permission — use System Settings or `tccutil reset` for that.
- macOS shows bundle ids (`us.zoom.xos`) as stored by the OS, not marketing names.
- Linux covers Flatpak apps only. Windows covers the ConsentStore categories only.
- **Test coverage:** parsers are unit-tested on fixtures, and the macOS path was also run against a real sqlite database built with TCC's schema. A live read of your actual TCC.db was **not** possible in the build environment (no Full Disk Access). The Windows registry and Linux Flatpak parsers are fixture-tested only.

---

## 🧪 Testing

```sh
go vet ./...
go test ./...      # parser tests run on fixtures — no special OS needed
go build -o lsperm .
./lsperm -h
```

---

## 📁 Project structure

```
lsperm/
├── main.go          ← the tool
├── common.go        ← shared helpers (tables, colour, exec)
├── main_test.go     ← parser tests
├── build.sh         ← cross-compile + package for 6 targets
├── LICENSE          ← MIT
└── README.md        ← you are here
```

---

## 🎉 Fun fact

On macOS this whole system is called **TCC** — *Transparency, Consent, and Control*. Every time an app asks for the camera and you click Allow, a row is written to a small SQLite database. `lsperm` simply reads that database and gives it a table you can actually read.

---

## 🔗 See also

| Tool | What it does |
|---|---|
| [`lsboot`](https://github.com/007Style/lsboot) | Audit everything that starts automatically |
| [`lssign`](https://github.com/007Style/lssign) | Code-signing and notarization status of running processes |
| [`lsawake`](https://github.com/007Style/lsawake) | What is stopping your computer from sleeping? |
| [`lsfd`](https://github.com/007Style/lsfd) | List open files and file descriptors per process |

---

## 📄 License

MIT © 2026 Daneyand. See [LICENSE](LICENSE).

---

<div align="center">

> *From the minds of IBM Bob & Daneyand*

</div>
