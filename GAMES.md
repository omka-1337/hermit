# Compatibility

Hermit works wherever BepInEx works. It does not load anything into a game itself: it installs the BepInEx pack and
the mods into a profile and links that profile into the game for the length of a session. Whether a given game can be
modded at all is BepInEx's question, and BepInEx answers it in its own
[platform compatibility chart](https://github.com/BepInEx/BepInEx#platform-compatibility-chart) — Unity Mono, Unity
IL2CPP and .NET Framework games, per platform.

BepInEx itself is a package like any other. Games with a Thunderstore community have their own pack there, and every
mod on Thunderstore lists it as a dependency, so installing the first mod brings it into the profile along the way.
Not every game has such a page, and mods from Nexus Mods or an archive on disk carry no dependencies at all — there
Hermit installs BepInEx from its own [GitHub releases](https://github.com/BepInEx/BepInEx/releases). A profile
without a loader says so and offers to install the build the game needs; until one is there Hermit links nothing
into the game and it starts vanilla.

What Hermit does around it:

- it reads the scripting backend from the game's files, which is what picks the build: Mono games get BepInEx 5,
  IL2CPP games BepInEx 6, and how the game runs picks Windows or Linux files;
- for games that run through Proton it sets the `winhttp` override for the session instead of writing it into the
  prefix;
- for native Linux builds it starts the game through the pack's own `run_bepinex.sh`. That path is implemented but
  has not been run against a real game yet — everything tried so far ran through Proton.

Used in practice on Lethal Company, PEAK, Content Warning (Unity 6000.0.67), R.E.P.O. (Unity 2022.3.67), Easy
Delivery Co. and MiSide (Unity 2021.3.35, IL2CPP): installing mods, enabling and disabling them, modpacks, and
launching through Steam or, outside Steam, through PortProton.

## Other engines

Games that do not use BepInEx have mods that are files laid out as the game's own. For these Hermit keeps each mod
in a folder of its own inside the profile, in an order that decides which of two mods with the same file wins, as
Mod Organizer 2 does, and links their files into the game for the length of a session. Files the game writes into
its folder meanwhile are kept in the profile's overwrite folder. Mods come from archives (zip, 7z, rar, with FOMOD
installers) or from Nexus Mods: browsed in Hermit and downloaded through a browser inside its window, or through the
"Mod Manager Download" button on the website.

- Creation Engine: Skyrim (Special Edition, VR, Legendary), Fallout 4 (and VR), Starfield. Mods go into Data, those
  in a mod's Root folder into the game folder; the profile's load order of plugins, and its INI files and saves if it
  keeps its own, are given to the game for the session, and the script extender starts in place of the launcher.
  Profiles can be imported from MO2. Used in practice on Skyrim Special Edition.
- REDengine 4: Cyberpunk 2077. Mods go into the game folder and may take the place of its files for the session;
  DLLs mods put beside the game's executable, as Cyber Engine Tweaks' `version.dll` and RED4ext's `winmm.dll`, are
  loaded through Wine's native overrides. REDmod mods go into `mods`, and Hermit has REDmod, which comes with the
  game, deploy them before the game starts, with `-modded`; not through PortProton. A profile can keep saves of its own.
  Hermit warns when a mod's files are for a framework the profile lacks — RED4ext, redscript, Cyber Engine Tweaks,
  ArchiveXL, TweakXL, Input Loader, Audioware: one script made for a missing one keeps those of every mod from loading.
  Cyber Engine Tweaks and RED4ext need a newer Visual C++ runtime than the game installs into its Proton prefix,
  without which their plugins do not load: `protontricks 1091500 vcrun2022 d3dcompiler_47` puts it there.
- Unreal Engine 3: Batman: Arkham Knight. Mods go into the game folder, packages taking the place of the game's own
  in `BmGame/CookedPCConsole`, which are set aside and put back after the session. Skins and suits are downloadable
  content of their own, a folder with `CookedPCConsole` and `Config/BmGame.ini`: each goes, under its own name, into
  the first of the game's DLC folders, as their authors say to. A mod's changes to the game's own configuration and
  localisation (`.ini`, `.int` and the other languages) hold only the lines it adds: for the session the game reads
  its own file with the mods' merged into it. Mods made for TFC Installer (with a `GameProfile.xml`, `.PackagePatch`
  or `.TFCMapping`) are not installed: TFC Installer writes them into the game's own packages, which Hermit leaves
  as they are.

- The Sims 4. Its mods go not into the game folder but into `Documents/Electronic Arts/The Sims 4/Mods` in the
  Wine prefix the game runs in: Steam's for the game, PortProton's for it, or one chosen in the game's settings. Sims
  made ready to place (`.trayitem` and the files beside it) go into `Tray` there. They are linked in for the session, next to what the player keeps there, and taken out after it. Custom
  content (`.package`) and scripts (`.ts4script`) install on their own or from archives. Not tried with real mods
  yet.

The Witcher 3 (REDengine 3) and Unreal Engine 4 and 5 games are not supported.

## Old modpacks

A modpack pins the exact version of every mod in it, the versions it was put together with. That is what makes it
reproducible, and also what makes it age: once the game updates, mods from before the update may call code that no
longer exists. This is not specific to any game or to Hermit — r2modman installs the same versions — but it is the
most common reason a modpack "does not work". It shows up in two ways:

- the game hangs or goes black while mods are loading, and BepInEx never finishes;
- the game starts, but the log fills with errors such as `MissingMethodException`.

Both were seen in practice: a Content Warning modpack from 2024 hung after the game moved to Unity 6, and a R.E.P.O.
modpack from May 2025 logged over a thousand errors.

Hermit warns before installing a modpack whose last update is more than half a year old. If one does not start,
**Update all** in its profile is the first thing to try: it moves every mod to its latest version. After each launch
the profile shows how many mods BepInEx loaded, which it never got to, where loading stopped and how many errors the
log has — enough to tell an outdated modpack from a broken setup.

## Reporting a game

A game BepInEx supports but Hermit does not handle is a bug worth hearing about — an unusual layout, a pack Hermit
installs wrongly, or something in the launch path. Open a
[game report](https://github.com/omka-1337/hermit/issues/new?template=game_report.yml) with the game, how it runs
(Proton or a native build), what you installed and what happened. Anything BepInEx wrote after a failed session helps
too — Hermit shows it in the profile after the game exits.
