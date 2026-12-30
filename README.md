# Ugeplanen

> [!NOTE]
> This is a "vibecoded" project! Use at your own risk.

[![CI](https://github.com/baqqer/Ugeplanen/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/baqqer/Ugeplanen/actions/workflows/ci.yml)
[![Release](https://github.com/baqqer/Ugeplanen/actions/workflows/release.yml/badge.svg)](https://github.com/baqqer/Ugeplanen/actions/workflows/release.yml)

A self-hosted week planner for the family tablet. The name is Danish for "the week plan".

Each day has a short list of small tasks: make the bed, feed the cat, homework, read for 20 minutes. Tap a task when it's done and it turns green. It is not a calendar. There are no appointments or reminders, just a checklist for each day that the kids (or you) tick off on a tablet in the kitchen or on the wall.

> [!WARNING]
> Ugeplanen is made for a small home network or homelab. It keeps one shared plan in a single `plan.json` file. There are no user accounts, no login and no separate plans per person or household, so anyone who can reach it can see and change everything. Never expose it to the internet.

> [!NOTE]
> Need high availability, user logins or something else this doesn't do? Pull requests are welcome, or [open a feature request](https://github.com/baqqer/Ugeplanen/issues/new).

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/tablet-dark.png">
  <img src="docs/screenshots/tablet-light.png" alt="Tablet view">
</picture>

*Tablet view (iPad, landscape)*

## What you get

- A template week of recurring tasks that fills in this week and next week automatically.
- One-off tasks for a single day, added right from the dashboard.
- Built for touch. Tablets come first, phones work well, and desktop browsers are fine too.
- Optional progress circles for today and short motivational messages in the header.
- Danish and English, light and dark theme.
- A small Go server with no third-party dependencies. All data lives in one JSON file, with daily backups.
- No accounts and no login. Anyone on your LAN can use it.

<p>
  <img src="docs/screenshots/phone-light.png" alt="Mobile view, light theme" width="32%">
  <img src="docs/screenshots/phone-dark.png" alt="Mobile view, dark theme" width="32%">
</p>

*Mobile view (iPhone), light and dark theme*

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/desktop-dark.png">
  <img src="docs/screenshots/desktop-light.png" alt="Desktop view">
</picture>

*Desktop view*

## Run it with Docker

Images for amd64, arm64 and armv7 (so a Raspberry Pi works) are on `ghcr.io/baqqer/ugeplanen`. Use `:latest` (newest release) or a release number such as `:0.0.4`. `:dev` follows `main` and is unstable; only the newest 10 dev builds are kept.

```bash
mkdir -p ~/ugeplanen/data && cd ~/ugeplanen
docker run -d \
  --name ugeplanen \
  --user "$(id -u):$(id -g)" \
  -p 9000:9000 \
  -e PLAN_PATH=/data/plan.json \
  -v "$(pwd)/data:/data" \
  --restart unless-stopped \
  ghcr.io/baqqer/ugeplanen:latest
```

Then open `http://<your-server>:9000`. On first start the plan is empty and the interface is in English. Switch to Danish with the gear icon if you like, then add your recurring tasks with the pencil icon in the header.

The container runs as a non-root user, so `--user` is needed for it to write to your folder. Without it, the container stops with `permission denied`.

Or with Compose:

```yaml
services:
  ugeplanen:
    image: ghcr.io/baqqer/ugeplanen:latest
    user: "1000:1000"          # your uid:gid, see `id`
    ports:
      - "9000:9000"
    environment:
      PLAN_PATH: /data/plan.json
    volumes:
      - ./data:/data
    restart: unless-stopped
```

To update, pull the new image and recreate the container (`docker compose pull && docker compose up -d`). Your data stays in the folder.

### Mounting only plan.json

You can mount the file instead of a folder. Create it first, or Docker makes a directory named `plan.json`. It must be writable by the container's user, so either run with `--user "$(id -u):$(id -g)"` as above or `chmod 666 plan.json`.

```bash
touch plan.json
docker run -d --name ugeplanen --user "$(id -u):$(id -g)" -p 9000:9000 \
  -v "$(pwd)/plan.json:/app/plan.json" --restart unless-stopped \
  ghcr.io/baqqer/ugeplanen:latest
```

The folder mount is better. With a single file Ugeplanen can't save by writing a temp file and renaming it, so a crash during a save can damage the file, and it can't keep its daily backups next to it.

### Podman

The same commands work with `podman`. For rootless Podman, use `--userns=keep-id` instead of `--user`, and add `:Z` to the volume on SELinux systems (`-v "$(pwd)/data:/data:Z"`). To start it after a reboot, use `--restart always` and run `systemctl --user enable podman-restart.service` once, or use a [Quadlet](https://docs.podman.io/en/latest/markdown/podman-systemd.unit.5.html) file.

## Run it without Docker

Download a binary for Linux, Windows or macOS from [Releases](https://github.com/baqqer/Ugeplanen/releases), or build it with Go 1.26.12 or newer:

```bash
go build -o ugeplanen .
./ugeplanen
```

Run it from a folder that has `templates/` and `static/` next to the binary. It listens on port 9000.

## Configuration

| | |
| --- | --- |
| `PLAN_PATH` | Where to keep `plan.json`. Defaults to the working directory (`/app/plan.json` in the container). |
| Port | Always 9000 inside the container. Map it to another port with `-p 8080:9000`. |
| `ALLOWED_HOSTS` | Extra host names that may open Ugeplanen, separated by commas, e.g. `plan.example.com` behind a reverse proxy. Not needed for an IP address, `localhost`, a name without dots (`nas`) or a home-network name ending in `.local`, `.lan`, `.home`, `.home.arpa` or `.internal`. Any other name gets "Unknown host name". `*` allows every name. |
| `LOG_LEVEL` | How much goes in the log: `debug`, `info` (the default), `warn` or `error`. `info` logs every request and startup; `debug` adds what each change did (task done, added, edited or deleted, settings and template changes), each save and backup, and the motivational message the dashboard opened with. The browser moves on to the next message itself, so those changes aren't logged. `warn` and `error` log only problems. |

Everything else (language, theme, layout, progress circles, messages) is set on the settings page in the app.

Image tags: `latest` is the newest release, `0.0.4` or `0.0` pin a version, and `dev` is the latest build of `main`, which may be broken.

## Your data

Everything is in `plan.json`. When it sits in a folder you mount, Ugeplanen also keeps one backup per day for the last 7 days (`plan.json.backup-<date>`). If `plan.json` is empty or broken at startup, it restores the newest backup and shows a notice on the dashboard. To roll back by hand, stop the container and copy a backup over `plan.json`.

The file format is described in [docs/plan-json.md](docs/plan-json.md).

Ugeplanen has no login, so keep it on your LAN (see the warning at the top). It does refuse requests from other websites, so a web page open on a device at home can't read or change the plan: changes must come from Ugeplanen's own pages, and only the host names above are answered (against DNS rebinding). Pages can't be embedded in other sites, a task title is at most 200 characters and a day holds at most 100 tasks.

Each release archive has a `.sha256` file next to it; check a download with `sha256sum -c <archive>.sha256`.

## Known issues / TODO

- The GitHub Actions in the workflows are pinned by version tag, not by commit SHA, so a moved tag would run new code in the release job. Pin them to full SHAs (Dependabot keeps SHA pins up to date).

Found a bug or have an idea? [Open an issue](https://github.com/baqqer/Ugeplanen/issues).

## Development

It is a small Go program using only the standard library, with server-rendered HTML and plain CSS and JavaScript. No build step for the frontend.

```bash
go run .              # http://localhost:9000
go test -race ./...
```

[AGENTS.md](AGENTS.md) explains how the code is laid out and the conventions to follow.

## License

[Apache 2.0](LICENSE)

The GitHub icon in the page footer is the `mark-github` icon from [Octicons](https://github.com/primer/octicons), © GitHub Inc., used under the [MIT License](https://github.com/primer/octicons/blob/main/LICENSE).

The fallback emoji font `static/fonts/noto-color-emoji.woff2` is [Noto Color Emoji](https://github.com/googlefonts/noto-emoji), © Google Inc., used under the [SIL Open Font License 1.1](static/fonts/OFL.txt).
