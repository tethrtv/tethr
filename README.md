<img src="web/public/favicon.svg" width="36" height="36" alt="">

# Tethr

Tethr keeps a diary of what you watch. The players and media servers you already use tell it what you play, and it shows you the next episode of everything you're part-way through, new episodes coming up, your history, your stats by year, and a shelf of the films and box sets your household owns.

It's free and open source, with no paid tier and no ads. It runs at [tethr.tv](https://tethr.tv). Anyone can sign up, though only so many people a day for now.

## What it works with

- **[Zuno](https://apps.apple.com/app/id6759619793)**, a player for iPhone, iPad, Mac and Apple TV, has Tethr built in.
- **Jellyfin**, through [a plugin](https://github.com/tethrtv/jellyfin-plugin) that gives each person on the server their own Tethr profile.
- **Plex and Emby**, through a webhook address you paste into the server's settings. Plex needs Plex Pass, and Emby needs Emby Premiere.

Tethr is also compatible with the Trakt API, so a developer whose app already supports it can add Tethr by registering the app and changing its server address.

## Bringing your history

Tethr imports export files from Trakt, Simkl, Letterboxd and TV Time, and from MDBList with your API key. You check what was found before anything is saved, and you can undo an import for 30 days.

Everything you've logged can be downloaded from your account page.

## For app developers

The API reference is at [api.tethr.tv/docs](https://api.tethr.tv/docs). The spec behind it is `spec/tethr/openapi.yaml`, and the server and the website both generate their code from it. Sign in and register your app at [tethr.tv/developers](https://tethr.tv/developers) to get a client ID.

For iOS, tvOS, macOS and visionOS there's a Swift package, [tethr-swift](https://github.com/tethrtv/tethr-swift), which handles signing in and logging what people watch. It's MIT licensed.

The API returns IDs, numbers, titles and years, and people's own data, never artwork or descriptions. Apps fetch those from TMDB with their own keys.

## Running it locally

You need Go and Docker, and Node and pnpm for the website.

```
docker compose up -d
make migrate
make test
make run
```

The server listens on `localhost:8080`. The website is in `web/`: run `pnpm install` and `pnpm dev` there, and open `localhost:5173`. Signing in is by email, and locally those emails arrive in Mailpit at `localhost:8025`.

`make gen` regenerates the database and API code after a change to `migrations/`, `internal/store/queries/` or the spec in `spec/tethr/`.

To connect a player, register it with `go run ./cmd/tethr app "Player name"` (add redirect URIs after the name for apps that sign in through a browser), which prints its client ID and secret.

## Contributing

Every change, including the maintainer's, goes through a pull request and has to pass the checks before it's merged. Bug reports and ideas are welcome as issues. What's being worked on is on the [project board](https://github.com/orgs/tethrtv/projects/1), and `CONTRIBUTING.md` explains how to pick something up. To report a security problem, see `SECURITY.md`.

## Where the data comes from

Titles and years come from Wikidata. Air dates come from TVmaze where it has the show and from TMDB where it doesn't. Episode lists, posters and details come from TMDB. Tethr uses the TMDB API but isn't endorsed or certified by TMDB.

## Licences

The server is licensed under the GNU Affero General Public License v3.0. See `LICENSE`. If you run a modified copy for other people, you have to share your changes.

The API spec in `spec/tethr/` is MIT licensed, so any app can build against it.

Copyright © 2026 Ellisn Ltd and contributors.
