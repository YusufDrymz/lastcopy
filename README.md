# lastcopy

**Can I erase this drive?**

You have an old drive in a drawer. You are fairly sure everything on it was copied somewhere, years ago. Fairly sure is why it is still in the drawer.

lastcopy compares every file on that drive with the places you name, and shows the ones that exist nowhere else.

![lastcopy finding the files that exist only on an old drive](docs/demo.gif)

[Türkçe](README.tr.md)

## What it does

1. Pick the drive (or folder) you want to erase.
2. Pick where copies could be: this computer, other drives, a NAS, a Google Takeout download, or a drive you had connected before.
3. Get an answer: **safe to erase**, or the exact list of files that would be gone.
4. Copy those files somewhere safe with one click. Each copy is read back and verified.

Duplicate finders tell you what you have twice. This tells you what you have once.

lastcopy never deletes anything, on any drive. It works offline: no account, no network requests, no telemetry.

## Install

macOS and Linux:

```sh
brew install yusufdrymz/tap/lastcopy
```

Windows, or without Homebrew: download the file for your system from the [releases page](https://github.com/YusufDrymz/lastcopy/releases) and unpack it. The files are not signed. Windows may show a SmartScreen warning, and macOS blocks the first start until you allow it under System Settings, Privacy & Security.

With Go 1.26 or newer:

```sh
go install github.com/YusufDrymz/lastcopy/cmd/lastcopy@latest
```

Then run `lastcopy`. It opens in your browser and only listens on your own machine.

## When it says "safe"

Being wrong here would cost somebody their photos, so "safe" has a strict meaning: every file on the drive was read from start to end, and a file with the same SHA-256 was read from start to end somewhere else. Right before answering, it checks again that nothing on either side has moved or changed. Names, dates and sizes are never enough.

It will not say safe when:

- a single file or folder could not be read, or changed during the check
- the copy is on another partition or APFS volume of **the same physical disk**
- the only copy is on a drive that is not connected right now. You get "probably safe" and the name of the drive to plug in
- it cannot tell whether two volumes share hardware
- you used the quick look, which skips full reads

These do not count as copies:

- files in the trash
- hard links and symbolic links
- iCloud and OneDrive files that are not downloaded
- an earlier catalog of the same drive
- a smaller or recompressed version of a photo. It is shown next to the original as a hint, so you can decide

## Remembered drives

`lastcopy` can read a drive once and keep a list of its contents. Next time it can tell you "this one is also on Blue WD" while Blue WD stays in its box.

## Command line

```sh
lastcopy check /Volumes/OldDrive ~ /Volumes/Backup
lastcopy check /Volumes/OldDrive ~ --photos --rescue-to ~/Documents
lastcopy remember /Volumes/BlueWD --name "Blue WD"
lastcopy check /Volumes/OldDrive ~ --remembered all --csv files.csv
```

`check` exits with 0 when it is safe, 1 when files exist only there, 2 when it could not be confirmed and 3 on errors.

## Good to know

- **Speed** is limited by your slower drive, because likely copies are read in full. Files with no possible match are found within the first moments and shown while the rest is still being read. Stopping is fine: hashes of unchanged files are kept for a day, so the next run continues where you left off.
- **macOS** may ask for permission to read your Pictures or Documents folder. If a folder stays unreadable, give your terminal Full Disk Access.
- **Not covered:** file metadata such as Finder tags, extended attributes, resource forks and NTFS alternate streams, Time Machine backups as a place, HEIC and RAW photos in the "smaller version" search (exact copies of them are found like any other file), and `.tar.gz` files that are not named `takeout-*` unless you add them yourself.
- The trash on the drive and the system's own index files are skipped, and the result says so.

## Where things are stored

One SQLite file: `~/Library/Application Support/lastcopy` on macOS, `~/.config/lastcopy` on Linux, `%AppData%\lastcopy` on Windows. Set `LASTCOPY_DATA` to move it. Delete the folder to forget everything.

## Development

```sh
go test ./...
node --test "web/test/*.mjs"
go run ./cmd/lastcopy
```

The web side is plain JavaScript without a build step.

## License

MIT
