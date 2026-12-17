<p align="center">
  <img src="cmd/cmm/build/appicon.png" alt="Chart Media Manager" width="128">
</p>

<h1 align="center">Chart Media Manager</h1>

<p align="center">
  Manage your Clone Hero song library: find charts, clean up duplicates, and share your library with friends or host it on a server.<br>
  A desktop app, plus a headless CLI and server.
</p>

<p align="center">
  <a href="https://github.com/robtme/chart-media-manager/releases/latest"><img src="https://img.shields.io/github/v/release/robtme/chart-media-manager" alt="Release"></a>
  <a href="https://github.com/robtme/chart-media-manager/releases"><img src="https://img.shields.io/github/downloads/robtme/chart-media-manager/total" alt="Downloads"></a>
  <a href="https://github.com/robtme/chart-media-manager/actions/workflows/go-tests-unit.yml"><img src="https://img.shields.io/github/actions/workflow/status/robtme/chart-media-manager/go-tests-unit.yml?label=tests" alt="Tests"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/robtme/chart-media-manager" alt="License"></a>
</p>

<table>
  <tr>
    <td><img src="docs/screenshots/dashboard.png" alt="Dashboard with new charts and library stats"></td>
    <td><img src="docs/screenshots/find-charts.png" alt="Find Charts with the latest uploads"></td>
  </tr>
  <tr>
    <td><img src="docs/screenshots/library.png" alt="A library with instruments and charters"></td>
    <td><img src="docs/screenshots/settings.png" alt="Cleanup rules and generated difficulties settings"></td>
  </tr>
</table>

## Features

- **Libraries**: any number of local song folders, plus remote libraries synced from another CMM instance or a headless server.
- **Find charts**: search [Chorus Encore](https://enchor.us) and [RhythmVerse](https://rhythmverse.co) and download straight into a library. Direct links, Google Drive, MediaFire and MEGA are supported.
- **Previews**: hover album art in search results or your library and click it to hear a preview of the song.
- **Music discovery**: find charts for the artists in your library, a public Spotify or YouTube playlist or a Last.fm user's library.
- **Cleanup**: archives duplicates (ranked by your icon and charter priorities), charts missing instruments or difficulties, and low-bitrate audio. Archived songs are moved aside, never deleted.
- **Identical-difficulty pruning**: charts that copy the same notes across several difficulties of an instrument are archived and blocklisted, so Find Charts hides them from future searches. Only more than two matching difficulties counts, since two is normal for official charts, and you can skip the check for instruments you don't play.
- **Organize**: renames song folders from a pattern such as `{artist}/{album}/{name}`.
- **Generated difficulties**: fills in missing Hard, Medium and Easy parts from the Expert chart.
- **Library sharing**: share a library over HTTP so friends running CMM can add it as a remote library and sync it.
- **Server hosting**: run the headless server (`cmm serve`) on a Linux box or in [Docker](#docker) to host a library, and manage it from the desktop app through its admin API.
- **CLI**: everything also runs headless. Index, clean up, organize, generate difficulties, sync and share libraries from the [command line](#cli).
- **Rock Band songs**: CON and PKG packages are converted to Clone Hero songs with [Onyx](#onyx).
- **Archives**: ZIP, RAR, 7z, tar (gzip, xz, zstd) and SNG.

## Install

Download your platform's build from [Releases](https://github.com/robtme/chart-media-manager/releases): `-macOS.zip`, `-Windows.zip`, `-Linux.zip` or the `.AppImage`. Release builds update themselves.

> **macOS:** the app isn't notarized, so the first launch is blocked. Open System Settings > Privacy & Security, find the "Chart Media Manager was blocked to protect your Mac" message and click Open Anyway, or run `xattr -dr com.apple.quarantine "Chart Media Manager.app"`.

## Onyx

Rock Band conversion is handled by [Onyx](https://github.com/mtolly/onyx), the toolkit by [Melody Tolly](https://onyxite.org) for converting and building songs for Rock Band, Guitar Hero, Clone Hero and similar games. CMM downloads it in the background on first launch and keeps it updated; a banner appears if that fails. Set `CMM_ONYX_PATH` to use an existing install instead.

Onyx is GPL-3.0 and CMM runs it unmodified. Its source is in the Onyx repository. If it saves you time, star it and check out Melody's [custom songs](https://onyxite.org).

## Docker

The image runs the headless server with Onyx bundled. The database (`/data/.config/chart-media-manager/data.db`), logs and default archive folders live under `/data`, so mount a volume there to keep them.

```shell
docker run -p 3344:3344 -v /path/to/data:/data -v /path/to/songs:/songs ghcr.io/robtme/chart-media-manager:latest
```

- The admin token is printed on first start and saved as the `serverToken` setting. Set `SERVER_TOKEN` to choose your own.
- The container runs as UID 1000, so the mounted data and song folders must be writable by it.
- Stop it with `docker stop -t 90` (or compose `stop_grace_period: 90s`) so in-flight requests can drain.
- Put an internet-facing server behind a TLS reverse proxy.

## CLI

```shell
cmm serve                         # Serve shared libraries and the admin API
cmm library list|create|update|delete
cmm library index|organize|sync|difficulties <id>
cmm library scan|cleanup [id...]  # Without an id, every library
cmm library share enable|disable|info <id>
cmm song list|add
cmm settings list|set|import|export
```

| Flag | Env | Default |
|---|---|---|
| `--dbPath` | `DB_PATH` | `~/.config/chart-media-manager/data.db` |
| `--logPath` | `LOG_PATH` | `~/.config/chart-media-manager/chart-media-manager.log` |
| `--debug` | `DEBUG` | `false` |
| `--prettyLog` | `PRETTY_LOG` | `true` |
| `serve --ip` | `IP` | all interfaces |
| `serve --port` | `PORT` | `3344` |
| `serve --token` | `SERVER_TOKEN` | generated and persisted |

The `library share` commands read `IP` and `PORT` from the environment.

Default Clone Hero song folders: `Documents\Clone Hero\Songs` (Windows), `Downloads/Clone Hero/Songs` (macOS), `~/.clonehero/Songs` (Linux).

## Build

Needs Go 1.27+, Node.js and the [Wails v3](https://wails.io) CLI (`make setup-app`). Linux desktop builds also need `libgtk-4-dev` and `libwebkitgtk-6.0-dev`.

```shell
make dev      # Desktop app with hot reload
make          # CLI build: bin/cli
make app      # Desktop app build: bin/
make prod     # Production desktop app + CLI
make help     # All targets
```

Pass `VERSION=v1.2.3` to stamp a build; unversioned builds report `vDEV`. Run `make setup` to install the dev tools, then `make test`, `make lint` and `make format`. Layout and conventions are in [CLAUDE.md](CLAUDE.md).

## Credits

Built with Go, [Wails v3](https://wails.io), React, TypeScript, Tailwind and SQLite. Chorus Encore and RhythmVerse logos belong to their projects and only label search results.

## License

Apache License 2.0. See [LICENSE](LICENSE). Some dependencies are licensed differently.
