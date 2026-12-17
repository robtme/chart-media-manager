# CLAUDE.md

Chart Media Manager: desktop app for managing Clone Hero song libraries. Go backend + [Wails v3](https://wails.io) + React/TypeScript frontend.

## Commands

```shell
make dev      # Wails hot-reload dev app (cmd/cmm)
make          # fast CLI build into bin/cli (default)
make app      # desktop app build into bin/
make prod     # struct-aligned desktop app + CLI (betteralign runs on a copy in build/)
make prod-cli # struct-aligned CLI only, no wails/npm (used by the Dockerfile)
make test     # go test -v -short ./...
make lint     # golangci-lint (config: .golangci.yml)
make format   # gofumpt -w . (required, not plain gofmt)
```

Frontend (in `cmd/cmm/frontend/`): `npm run dev`, `npm run build` (TypeScript 7 `tsc -b` from `node_modules/typescript-go`, then `vite`; `typescript` stays on 6 for typescript-eslint), `npm run lint`, `npm run format` (prettier via `prettier.config.cjs`: single quotes, no semicolons, 4 spaces), `npm test` (`vitest run`; tests sit beside the module as `*.test.ts`).

Go 1.27. Struct field alignment via `betteralign` happens only during `make prod`; the working tree is never rewritten.

## Layout

- `cmd/cmm/`: Wails desktop app, one file per domain (`library.go`, `song.go`, `sharing.go`...). Methods are thin wrappers over `domain.Logic` taking `ctx context.Context` first: Wails injects it per call (hidden from JS) and cancels it on the JS promise's `.cancel()`. `App.ctx` is app-lifetime, only for work outliving a call (sharing servers). Events emitted to the UI are registered in `app.go`'s `init` (`application.RegisterEvent`) so their payloads are typed.
- `cmd/cmm/frontend/`: React app: `components/{common,forms}`, `context/<name>/index.tsx` (provider only; the context and its hook live in `context.ts` so fast refresh works), `pages/<name>/index.tsx` plus page-local pieces, `utils/`, `layouts/`. Imports use aliases (`@components/*`, `@wails/*`...). `bindings/` is generated (tracked): run `wails3 generate bindings -ts` in `cmd/cmm` after changing a binding (builds regenerate it too). Wrap `[]*T` results in `items()` (`@utils/bindings`): v3 types them `(T | null)[]`.
- `cmd/cli/`, `internal/cli/`: headless CLI/server over the same logic.
- `internal/domain/`: `Logic` and DB interfaces the app, CLI and HTTP server depend on.
- `internal/logic/`: core service (`logic.New`), split by concern (`library_*.go`, `scan.go`, `cleanup.go`, `search.go`, `download.go`, `file_host.go`, `fs.go`...).
- `internal/sqlite/`: DB layer (litex). Read/write via `db.CommitRead` / `db.CommitWrite`; the schema is the single `migrations/1.sql`.
- `internal/http/`: server for shared/remote libraries and the admin API; `client/` talks to other instances.
- `pkg/`: standalone packages: `notes` (notes.chart/notes.mid: reading, generating difficulties), `chorus`/`rhythmverse` (song sources), `sng`/`archive` (extraction), `mega`/`mediafire`/`gdrive`/`httpclient` (downloads), `deezer`/`lastfm`/`spotify`/`youtube` (metadata lookups), `audio`, `onyx`, `model` (shared types).

## Concepts

- **Library**: `local` (a folder), `remote` (another CMM's share, read-only here) or `server` (a library on a connected server, administered over the admin API; `SyncServerLibraries` gives each its row). Every library has a row, and its ID is the one reference to it: `internal/logic/backend.go` resolves it to a local, remote or server `libraryBackend`, so no caller (UI, CLI, admin API) branches on type. Unsupported actions return `model.ErrLibraryUnsupported`; the UI reads `Library.capabilities` (`AddSongs`, `Archive`, `Cleanup`, `DeleteSongs`, `Download`...). Remote and server libraries optionally sync into a folder (`Path`), which must not already contain songs (`checkLibraryFolder`, `model.ErrLibraryPathHasSongs`). Songs store `directory` **relative to the library path**.
- **Indexing**: scans for `song.ini`, parses metadata + chart/midi difficulties into the DB.
- **Ingestion**: every inbound song (download, drop, CLI/admin upload, remote download/sync) goes through `ingest` (`internal/logic/ingest.go`): stage per source, Onyx-convert if there's no chart, delete video/crowd per settings, then move into the folder the organization pattern gives (`moveIntoLibrary`), index and archive what a cleanup would (`archiveIngested`; remote libraries skipped). Into a server library it uploads instead, and the server judges by the client's `CleanupSettings` sent with the upload (a server reporting Onyx in `LibrariesResponse` gets Rock Band packages unconverted: `deliverUploadRaw`). A new inbound path adds an `ingestSource`, never its own staging or delivery.
- **Manifests** (`internal/logic/library_manifest.go`): a share's catalog as a file. A remote library URL without `?token=` is a hosted manifest: songs come from their origins only, so the catalog lists only songs with one, and an origin that turns out to be a pack is skipped by later syncs until restart (`failedOrigins`). Importing a manifest file queues its new songs on the download queue.
- **Cleanup / archiving**: songs failing requirements, with invalid difficulties, or that are duplicates are moved under the library's archive root and flagged archived. Archived songs are hidden from the default library view (pick "Archived" in the song status dropdown). Duplicate ranking uses `iconRankings`/`charterRankings` settings.
- **Allowlist / blocklist**: allowlisted songs are never archived (a server library's flag lives on the server; toggling a downloaded copy updates both). Archiving for `invalidDifficultyReason` records the chart in `blocklist` (keyed by `model.SongKey`, the one song identity duplicates and searches match on too); searches mark matches `blocked` and the UI hides them. Searches also apply each connected server's blocklist (admin API, cached `serverBlocklistTTL`). Restoring the song or removing it in Settings → Cleanup unblocks it.
- **Identical-notes detection** (`findIdenticalNotes` in `internal/logic/scan.go`, over `notes.Sequences`): flags a song only when **more than two** difficulties of an instrument share identical notes (two matching difficulties is normal for official charts). Sections without notes are uncharted, never "identical". The scan only records `Song.IdenticalNotes`; `invalidReason` judges it at cleanup, skipping instruments in the `identicalNotesIgnored` cleanup setting.
- **Generated difficulties** (`pkg/notes/reduce*.go`, `internal/logic/difficulty.go`): `notes.Reduce` generates the Hard/Medium/Easy parts a 5-fret part lacks with one reducer (`reduce.go`): appended `.chart` sections (`reduce_chart.go`), or gems added to a `.mid` track through `midiFile`, opens as Phase Shift sysex (`reduce_midi.go`). song.ini's `cmm_generated` lists them as `.chart` section names for both (indexed into `Song.Generated`), so removal strips exactly those and regenerating replaces them. Removal must restore the original bytes (`ChartHash`); `reduceMIDI` skips a track it can't. Ingest generates when `generateDifficulties` is on; they satisfy requirements but `isBetter` prefers a hand-charted copy. Sync replaces a local copy only when its source charts difficulties it lacks, except that a copy from a remote library's origin takes the owner's generated sections exactly (`matchGenerated`) so its `ChartHash` matches.
- **Frontend calls**: a fetch where only the newest result counts goes through `useLatest` (`utils/use-latest.ts`), which cancels the superseded Wails call; actions use `useRun`, modal forms `useSubmit`.
- **Onyx** (`internal/logic/onyx.go`, `pkg/onyx`): installed in the background at startup (app and `serve`) as the release `onyx.Version` pins, verified by SHA-256; never configured by the user. A conversion installs it on demand. `CMM_ONYX_PATH` overrides it (Docker). Bump `onyx.Version` with the Dockerfile's `ONYX_VERSION` and `ONYX_SHA256`.
- **Settings**: defaults in `pkg/model/settings.go` `DefaultSettings()`; persisted per-key in the `settings` table via the `settingFields` table in `internal/logic/setting.go`.

## Gotchas

- Song `directory` is library-relative; archived songs are relative to the archive root. Resolve with `songAbsDir`. `getArchivePath` defaults to `~/.config/chart-media-manager/archived/{libraryID}` (outside the library) unless `library.ArchivePath` is set.
- Huma caps request bodies at 1 MB read within 5 s; an operation taking uploads must set `MaxBodyBytes`/`BodyReadTimeout`.
- With cgo on, `cmd/cmm` needs the GTK4/WebKitGTK dev packages to build or typecheck on Linux, even with Wails' `server` tag; CI installs them.
- song.ini keys vary in case; read and write them through `iniKey`/`iniValue`, never `section.Key`, or edits add a duplicate key reads never see.
- The UI branches on a Go error by its code, never its message: tag it in `errorCodes` (`cmd/cmm/app.go`) and `ErrorCode` (`utils/errors.ts`); `useRun`'s `onError` receives it.
- When a lookup can miss, return `model.ErrNoResult`; never `(nil, nil)`, callers dereference the result. The HTTP layer maps it to a 400.
- `cmd/cmm/frontend/dist/.gitkeep` is tracked so `//go:embed all:frontend/dist` compiles on a fresh clone; `vite.config.ts` recreates it after each build.
- `cmd/cmm` builds go through its Taskfile (`wails3 task ...`; Taskfiles in `cmd/cmm/build/`). The production `BUILD_FLAGS` carry `-X main.version={{.VERSION}}`; keep it when regenerating them from a Wails template.
- In-app updates (`cmd/cmm/update.go`) read GitHub releases: `matchReleaseAsset` matches the asset names `app-build.yml` publishes (`-macOS.zip`, `-Windows.zip`, `-Linux.zip`, `.AppImage`) plus `checksums.txt`; change both together. Each zip must hold exactly one top-level entry. Only `vX.Y.Z` and `vX.Y.Z-<prerelease>` builds enable the updater.
- Wails v3 bindings: Go string types with consts become TS enums (compare with `model.LibraryType.LibraryLocal`, not `"local"`), and maps become `{ [k: string]: T | undefined }`.
- Interface methods in `internal/domain` and `libraryBackend` name their results (`(value string, err error)`); implementations do not.
- Logic owns network policy: `pkg/` functions take the caller's `*http.Client` and context, and never build a client or set a deadline. Deadlines (`searchTimeout`, `searchSourcesTimeout`, `redirectTimeout`) and the redirect-guarded `hostClient` live in `internal/logic`; `file_host.go` picks the host package for a download link, which only fetches into the folder it's given; logic stages and unpacks.
- SQLite row queries always go through `litex.BuildQuery`, never a plain SQL string. A list function takes a filter (`FindLibraries(ctx, filter *model.LibraryFilter)`) whose fields add where clauses, and `FindXByID` calls it with the ID, as `aide` does.
- Binary-format parsers (`pkg/audio`, `pkg/notes/midi*.go`, `pkg/sng`) are exempt from `mnd`/G115 in `.golangci.yml`; everywhere else, name the constant.
