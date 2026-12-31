# dots-rtx
Application that installs and necessary tools, frameworks, SDK, NVIDIA Stack, and libraries, for RTX Spark running Windows 11 and WSL 2 (Ubuntu)

A terminal app that installs and uninstalls applications on an RTX Spark
ProArt P16, in Windows 11 on Arm and in Ubuntu under WSL 2. Native ARM64
applications go first, then emulated ones, then those nobody has verified.

## Run it

Copy `dots-rtx.exe` to the ProArt P16 and open it in Windows Terminal. Open it
as administrator, because many installers need that. The file is not signed, so
Windows may ask you to confirm the first time.

    dots-rtx.exe               open the app
    dots-rtx.exe --simulate    try the interface; nothing is installed or removed
    dots-rtx.exe --plan        print what the recommended selection installs
    dots-rtx.exe --list        print the whole catalog
    dots-rtx.exe --version

## What the keys do

| Where | Keys |
| --- | --- |
| Lists | Space selects, Enter reviews, `a` selects all shown, `n` none, `d` recommended, `f` filters, `/` searches, Tab switches between Install and Installed |
| While it runs | `p` pauses and resumes, `c` cancels, `c` again offers to force a stop |
| At the end | `r` tries the rest again, `o` opens the page of an application you finish by hand, `l` opens the log |

- **Pause:** a download stops where it is. An installer that is already
  changing Windows finishes first, then the run holds.
- **Cancel:** what is installed stays. The next start offers to resume.
- **Restart:** if a native application needs a Windows restart, the app asks
  before it goes on with the emulated ones.

## Safety

- Applications come from winget, the Microsoft Store, vendor sites, GitHub
  releases, language package managers, Ubuntu repositories and NVIDIA's
  container registry.
- A direct installer download runs only if it matches its published checksum
  or has a valid signature. ZIP downloads and install scripts come from the
  vendor over HTTPS without that check.
- The app does not remove Ubuntu, your Ubuntu account or the NVIDIA driver.
- Runs and logs are kept in `%LOCALAPPDATA%\DotsRTX`.

## Build

    GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dots-rtx.exe .
    go test ./...

The tests run on Linux or macOS with stand-ins for the Windows tools. The
catalog is `internal/catalog/catalog.json`.

`web/` is the download page. Vercel builds it, together with the program, from
`vercel.json`.
