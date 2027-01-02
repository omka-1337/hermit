<p align="center">
  <img src="docs/header.png" alt="Hermit — a mod manager for Linux" width="100%">
</p>

<p align="center">
  <a href="https://github.com/omka-1337/hermit/actions/workflows/ci.yml"><img src="https://github.com/omka-1337/hermit/actions/workflows/ci.yml/badge.svg?branch=dev" alt="CI"></a>
  <a href="https://github.com/omka-1337/hermit/releases/latest"><img src="https://img.shields.io/github/v/release/omka-1337/hermit?color=43b5a4" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-43b5a4" alt="License: GPL-3.0"></a>
  <img src="https://img.shields.io/badge/platform-Linux%20%7C%20Steam%20Deck-43b5a4" alt="Platform: Linux and Steam Deck">
</p>

Like a hermit crab changing shells, the game stays untouched while mod profiles are swapped around it: mods live in
Hermit's profiles and are linked into the game only while it runs. Close the game and its folder is exactly what Steam
installed.

## Features

**Unity games, through BepInEx**

- Thunderstore browser with dependencies, updates and conflict detection
- BepInEx installed for you: the pack from Thunderstore, or the right build from BepInEx's own releases for games
  without one (Mono or IL2CPP, Windows or Linux files)
- Config editor for the mods' settings
- Profile export and import compatible with r2modman (`.r2z` files and profile codes)

**Skyrim, Fallout 4, Starfield, Cyberpunk 2077, Batman: Arkham Knight, The Sims 4**

- A load order of mods, as in Mod Organizer 2: drag mods into place, group them under separators, and see at a click
  which mods a mod overwrites and which overwrite it
- Browse Nexus Mods from Hermit; a mod's file downloads through a browser inside Hermit's window, or through "Mod
  Manager Download" on the website, and installs into the game's active profile
- Install from archives — zip, 7z, rar — with FOMOD installers in a window of their own, several archives at once
- A warning when mods need others the profile lacks, by what their pages on Nexus Mods list and, for Cyberpunk 2077,
  by the files they are made of
- A preview of the game folder as the mods will make it, with the mod each file comes from
- Creation Engine games get their plugins ordered beside the mods, INI files and saves per profile if you like, start
  through their script extender, and can bring in a Mod Organizer 2 instance whole
- Cyberpunk 2077 profiles can keep their own saves too
- Tools that come with mods, such as BodySlide or Pandora, run in the game's Proton prefix with the profile in place

**Everywhere**

- Several profiles per game, each with its own mods, switched with a click
- One list of downloads, from Thunderstore and Nexus Mods alike, with a speed limit they share
- Launch from Hermit, or straight from Steam through the game's launch options — Proton and native Linux games
- A Steam Deck layout driven by the controller, next to the regular desktop one

Built with [Wails v3](https://v3.wails.io): Go and React with TypeScript.

## Screenshots

![Skyrim's mods in their load order, grouped under separators](docs/screenshots/desktop-gamescreen.png)

<details>
<summary>More screenshots</summary>

The desktop layout keeps the games in a sidebar and fits more on screen; the mod browser can be shown as cards or as
a list in either layout.

![Browsing Thunderstore as a list](docs/screenshots/desktop-browsescreen.png)

The Steam Deck layout is built for a controller: games sit in a bar along the top and are switched with the shoulder
buttons, the d-pad moves the focus and B steps back out.

![A game and its profiles in the Steam Deck layout](docs/screenshots/deck-gamescreen.png)

![Installed mods of a profile](docs/screenshots/deck-managerscreen.png)

![Browsing Thunderstore as cards](docs/screenshots/deck-browsescreen.png)

</details>

## Install

Download the AppImage from the [releases page](https://github.com/omka-1337/hermit/releases), make it executable
(`chmod +x Hermit-*.AppImage`) and run it. It needs FUSE; on SteamOS and most distributions it is already there. To
use it from Game Mode on a Steam Deck, add it to Steam as a non-Steam game: Settings → Steam does that for you.

An AUR package, and Windows and macOS builds, are planned before 1.0; for now the AppImage is the only build. What
changed in each release is in [CHANGELOG.md](CHANGELOG.md).

## Compatibility

### Systems

The AppImage carries GTK and WebKit inside, so the distribution does not have to provide them. What it does need is a
recent enough C library, which is the only thing that decides whether it starts at all:

- **glibc 2.38 or newer** — check yours with `ldd --version`
- **FUSE** (2 or 3) to mount the AppImage; without it, run it as `./Hermit-*.AppImage --appimage-extract-and-run`
- **x86_64**, and **Steam**, because games are found through Steam libraries

That makes the table below a statement about glibc versions rather than about distributions. Only the rows marked
*tested* were actually run; the rest is what the glibc requirement implies.

| System | glibc | Status |
| --- | --- | --- |
| Arch, EndeavourOS, Manjaro | rolling | Tested — Hermit is developed here |
| SteamOS 3.6, 3.7+ (Steam Deck) | 2.39, 2.41 | Expected to work, not yet tested on a Deck |
| SteamOS 3.5 | 2.37 | Will not start — glibc too old |
| Ubuntu 24.04+, Mint 22+, Pop!_OS 24.04 | 2.39+ | Expected to work |
| Debian 13+ | 2.41 | Expected to work |
| Fedora 39+, Bazzite | 2.38+ | Expected to work |
| openSUSE Leap 15.6, Tumbleweed | 2.38+ | Expected to work |
| Ubuntu 22.04, Mint 21, Debian 12 | 2.35, 2.36 | Will not start — glibc too old |
| Windows | — | Not supported yet, planned before 1.0 |
| macOS | — | Not supported yet, planned before 1.0 if the Steam and Proton parts can be made to fit |

Wayland and X11 both work; the window draws its own frame instead of the desktop's.

There are no Windows or macOS builds yet. The parts that are missing are not the interface but the platform ones:
mods reach the game through symlinks and hard links, Proton prefixes and Steam launch options are handled the Linux way, and the
launch wrapper runs the game through the shell.

### Games

| Engine | Games | Mods from | Status |
| --- | --- | --- | --- |
| Unity (BepInEx) | Lethal Company, PEAK, R.E.P.O., Content Warning, MiSide and any other BepInEx game | Thunderstore, GitHub, archives | Supported |
| Creation Engine | Skyrim (SE, VR, Legendary), Fallout 4 (and VR), Starfield | Nexus Mods, archives, MO2 | Supported |
| REDengine 4 | Cyberpunk 2077 | Nexus Mods, archives | Supported |
| Unreal Engine 3 | Batman: Arkham Knight | Nexus Mods, archives | Supported |
| The Sims 4 | The Sims 4, from Steam or elsewhere | Nexus Mods, archives, `.package` and `.ts4script` files | Supported |

For Unity games Hermit works wherever BepInEx works, and BepInEx keeps its own
[platform compatibility chart](https://github.com/BepInEx/BepInEx#platform-compatibility-chart).
[GAMES.md](GAMES.md) says how mods reach each engine's games, what has been used in practice, and what to do about a
modpack that no longer starts.

## Building from source

On Arch Linux:

```sh
sudo pacman -S go nodejs npm gtk4 webkitgtk-6.0
go install github.com/wailsapp/wails/v3/cmd/wails3@latest
```

Make sure `~/go/bin` is in your `PATH`, and run `wails3 doctor` to check the setup. Then:

```sh
wails3 dev      # run with hot reload
wails3 build    # production build -> bin/
wails3 package  # AppImage / deb / rpm / arch packages
go test ./internal/...
```

After changing Go services, the bindings in `frontend/bindings` are regenerated by `wails3 dev` and `wails3 build`, or
by hand with `wails3 generate bindings -ts -i`.

Work happens on `dev`; `releases` is protected and only updated through pull requests with passing checks.

### Layout

```
main.go                  entry point: the GUI, the Steam launch wrapper (`hermit run -- %command%`)
                         and `hermit install` for mod archives
internal/app/            services exposed to the frontend
internal/library/        games and profiles on disk, and which engine a game is on
internal/launch/         launch wrapper, profile linking, BepInEx log reports
internal/modinstall/     installing, enabling and updating BepInEx mods
internal/thunderstore/   Thunderstore API client
internal/profileshare/   r2modman-compatible profile export/import
internal/configs/        config file editing
internal/deploy/         mod folders linked into a game for a session, for the engines below
internal/creation/       Creation Engine games: Data, load order of plugins, INI files and saves, MO2 import
internal/redengine/      REDengine games: Cyberpunk 2077
internal/unreal/         Unreal Engine games: Batman: Arkham Knight
internal/archive/        zip, 7z and rar archives, without tools from the system
internal/fomod/          FOMOD installers
internal/nexus/          Nexus Mods API: searching mods, their pages and files, downloads, nxm:// links
internal/steam/          Steam libraries, launch options, icons
internal/platform/       the desktop: window, desktop entries, nxm:// handler, the browser inside the window
internal/throttle/       the speed limit downloads share
frontend/                React + TypeScript + Tailwind (Vite)
build/                   Wails build and packaging config
```

## Disclaimer

The project was created with significant help from an AI assistant (Claude Code). However, the concept itself, as well as the entire design and functionality were conceived and tested by me.

## License

Hermit is free software: you can redistribute it and/or modify it under the terms of the GNU General Public License
as published by the Free Software Foundation, either version 3 of the License, or (at your option) any later version.
See [LICENSE](LICENSE) for the full text.

Copyright (C) 2026 Omka

Dependencies and the libraries bundled into the AppImage keep their own licenses; they are listed in
[THIRD-PARTY.md](THIRD-PARTY.md), regenerated with `wails3 task third-party` after dependency changes.
