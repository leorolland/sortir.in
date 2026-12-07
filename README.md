<div align="center">
  <img src="md/logo.png" width="220" alt="sortir.in logo" />
</div>

<div align="center">

![License](https://img.shields.io/badge/license-MIT-blue.svg)
![Go Version](https://img.shields.io/badge/go-1.27%2B-00ADD8.svg)
![Node Version](https://img.shields.io/badge/node-18%2B-brightgreen.svg)
[![total events](https://img.shields.io/badge/dynamic/json?url=https%3A%2F%2Fsortir.in%2Fapi%2Fcollections%2Fevents%2Frecords%3FperPage%3D1&query=%24.totalItems&label=total%20events&color=blue)](https://sortir.in/stats/)

</div>

<img src="md/nearby_events.png" alt="sortir.in — interactive map of events around you" width="100%">

Concert apps know concerts. Market sites know markets. Sortir answers one question, boringly well: what is there to do around here? Usually with [150,000 events](https://sortir.in/stats/) on the shelf, [+20,000](https://sortir.in/?quand=semaine) in France this week.

## Features

- 🟥 **Search anywhere in France** - today to next week
- ⬛ **List and map** - two views on the same events, both instant
- 🟥 **8 root sources → 596 sites catalogued** - deduplicated
- ⬛ **16 categories** - concerts, movies, theater, festivals, markets, flea markets, exhibitions, sports, parties, karaoke, food & drinks, wellness, workshops, circus, business, solidarity
- 🟥 **Open public API** - [the whole catalog as JSON](https://sortir.in/api/collections/events/records?perPage=5), no key needed

![One search, 15,925 events found: 54 ms, 17 kB](md/program-flame.png)

## Client and server
```mermaid
sequenceDiagram
   participant br as Browser

   participant pb as PocketBase (/cmd)
   Note over pb: BaaS server

   participant sk as SvelteKit (/ui)
   Note over sk: adapter-static

   sk->>pb: compiled SK app <br>(bundled with `go:embed`)
   pb->>br: serve SK app
   br->>pb: API calls
   pb->>pb: SQLite
   pb->>br: res
```

## Data collection
```mermaid
sequenceDiagram

   participant pb as PocketBase (/cmd)
   Note over pb: BaaS server

   participant cl as Collectors

   participant iw as Indexed website

   pb->>pb: CRON Job

loop for each collector
   pb->>cl: Collect()
   cl->>iw: Fetch API or webpages
   iw->>cl: Raw data
   cl->>cl: Clean and normalize<br>collected events
   cl->>pb: Upsert event
end
```

## Event categorization: Bayes, not AI

Sources don't all expose a category, so uncategorized events go through a
two-stage classifier in pure Go — no LLM, no embedding API, no GPU:

1. **Exact match** — ~90 curated keywords cover the 16 event kinds
   ("exposition" → exhibitions, "jazz" → concert, "theatre" → theater).
2. **Naive Bayes** — trained at startup on 1,808 labeled events embedded
   as JSON, it reads the title, place and source URL and picks the most
   probable kind; anything contested stays uncategorized, because a wrong
   kind hides an event from its real filter while a missing one merely
   skips every filter.

Measured on a 10% holdout: **94.9% precision at 86% coverage**. Around
Lyon, that moved openagenda's uncategorized share down to 5% — ~7,000
previously unknown events across the database now land in a kind.

## Public API

Everything you see on the site is readable over plain REST, no key needed. The API is unversioned and carries no stability guarantee: endpoints and fields can change at any time. Use it however you want.

## Getting started

### Prerequisites

- Go 1.27+
- Node.js 18+
- pnpm (invoked through `npx`, no global install required)

### Installation

To install all dependencies, run:

```bash
make install
```

This will:
- Download Go modules
- Install modd (Go-based file watcher for development)
- Install UI dependencies using pnpm

> [!NOTE]
> Since pnpm v11, dependency build scripts must be explicitly approved.
> The allowlist lives in [`ui/pnpm-workspace.yaml`](ui/pnpm-workspace.yaml) (`allowBuilds`).
> If a new dependency ships a build script, add it there.

### Building

To build the application, run:

```bash
make build
```

This command:
- Builds the UI (if needed)
- Embeds the UI into the Go binary
- Compiles the Go application

### Releases

Every push to `main` runs [semantic-release](https://semantic-release.gitbook.io), which derives the next version from the commit messages and publishes a `vX.Y.Z` GitHub release with the linux binaries attached (`sortir.linux-amd64`, `populate.linux-amd64`).
The version is baked at build time (`make release VERSION=x.y.z`) into both the binary (exposed as `GET /api/version`) and the UI, displayed as a badge on the map.

To simulate a release locally (dry-run, nothing is published):

```bash
pnpm install
pnpm release:dry
```

### Development

To run the application in development mode:

```bash
make dev
```

This command:
- Builds the UI if it doesn't exist
- Uses modd to watch for file changes and automatically rebuild/restart the application

For UI-only development:

```bash
make dev-ui
```

### Populating data

The populate tool collects events for cities (in the order defined by `NewEuropeCitiesIterator`) and upserts them into the running server.

First, start the server (in a separate terminal):

```bash
make dev
```

Then populate the first city (Annemasse):

```bash
go run ./cmd/populate 1
```

Or the first 10 cities:

```bash
go run ./cmd/populate 10
```

### Cleaning

To clean build artifacts:

```bash
make clean
```

### Testing CI locally

You can run the GitHub Actions workflow locally with [act](https://github.com/nektos/act) (needs Docker):

```bash
act            # whole workflow
act -j build   # one job
act -l         # list jobs
```

## Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

## License

This project is licensed under the MIT License - see the LICENSE file for details.
