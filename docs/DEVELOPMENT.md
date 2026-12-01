# Development

Go (standard library only). The interface is plain HTML/CSS/JS in `internal/web/static`, built into the binary.

```
go test ./...
go run ./cmd/modelproof            # app window (Edge/Chrome)
go run ./cmd/modelproof serve      # in a browser tab
go run ./cmd/modelproof help       # command line
```

UI check (headless Chromium, fake backends): `PLAYWRIGHT_MODULE=/path/to/node_modules/playwright dev/e2e.sh [screenshot-dir]`.

## Baselines

`internal/baseline/data/<model>.json` is each official model's measured profile, built from runs in `runs/`:

| Script | What it does |
|---|---|
| `dev/fill-runs.sh` | full and fingerprint-only runs against the official channel |
| `dev/calib-runs.sh` | every level of every hard question kind (intelligence) |
| `dev/rebuild-baselines.sh` | rebuilds the baseline files from `runs/` |
| `go run ./cmd/calibpick` | ranks question levels by how well they separate the models |
| `go run ./cmd/loo` | leave-one-out check: honest runs pass, swaps are caught |

Keys come from the environment only (`OTM_KEY`, `DEEPSEEK_KEY`). Runs with errors go to `runs/bad/`.

## Release

`packaging/build.sh <version>` builds the Windows installer (NSIS) and portable zip, macOS and Linux binaries, and `SHA256SUMS` in `dist/`.
