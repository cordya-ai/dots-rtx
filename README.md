<h1 align="center">
  <img src="docs/banner.svg" alt="Dots RTX" width="860">
</h1>

**The Ultimate Tool to install and update AI and Game Development environments for RTX Spark machines.**

Choose from a built-in list of applications, and Dots RTX sets them up in
Windows 11 on Arm and in Ubuntu under WSL 2, native ARM64 builds first. It runs
in the terminal, and it is free and open source.

**[Download for Windows on Arm](https://github.com/cordya-ai/dots-rtx/releases/latest/download/dots-rtx.exe)** ·
[Website](https://cordya.ai/dots-rtx) ·
[Releases](https://github.com/cordya-ai/dots-rtx/releases) ·
[Contact](mailto:contacts@cordya.ai)

> [!WARNING]
> **Dots RTX is an early version.** Its first runs on a real RTX Spark found
> installs that failed, and later releases address them. Updates were tested
> with stand-ins for the Windows tools, not yet on a real machine. Begin with
> two or three small applications before a long list.

## Contents

- [Why Dots RTX](#why-dots-rtx)
- [Features](#features)
- [Get started](#get-started)
- [Install your applications](#install-your-applications)
- [Update applications](#update-applications)
- [Uninstall applications](#uninstall-applications)
- [Change the list of applications](#change-the-list-of-applications)
- [Keys and options](#keys-and-options)
- [Log level](#log-level)
- [If something goes wrong](#if-something-goes-wrong)
- [Safety](#safety)
- [All applications](#all-applications)
- [Build it yourself](#build-it-yourself)
- [The website](#the-website)
- [Contact](#contact)
- [License](#license)

## Why Dots RTX

RTX Spark is new, and setting it up by hand is slow. It runs Windows on Arm.
Some software has a native ARM64 build, some only runs through emulation, and
the AI tools are split between Windows and Linux. Dots RTX keeps track of which
is which, so you don't have to.

| What it takes | By hand | With Dots RTX |
| --- | --- | --- |
| Get the right build | Look for an ARM64 version on every download page | Every application in the list is already labeled native, emulated or not verified |
| Install in the right order | Find out what was missing when something fails | It adds what your selection needs and puts that first |
| Set up Windows and Ubuntu | Switch between two systems and several package managers | One list covers both, and it sets up WSL 2 for you |
| Trust the files | Check signatures and checksums yourself, or skip it | An installer it downloads directly runs only with a matching checksum or a valid signature |
| Keep it up to date | Ask winget, pip, npm, Cargo and Ubuntu, one after the other | It asks all of them at once and updates what you pick |
| Undo it | Remember what you installed, and from where | It shows what is on the computer and uninstalls what you pick |

## Features

- **Two environments on one machine.** For AI development: CUDA and PyTorch,
  models that run on your own machine, notebooks, coding agents and NVIDIA's
  containers. For game development: engines and 3D tools, compilers, graphics
  SDKs and profilers. See [all applications](#all-applications).
- **Choose what you want.** Filter by native, emulated, Windows or Ubuntu, or
  search by name. What you already have is marked with a green dot.
- **See the plan before it runs.** You get the exact order, and a note on
  anything added because your selection needs it.
- **Pause, cancel, pick it up later.** If you cancel, the next start offers to
  resume.
- **Bring it all up to date.** It shows the old and new version side by side,
  in Windows and in Ubuntu, and you pick what to update.
- **Remove what you don't need.** Before it uninstalls, it names every folder
  it will delete and every application that may stop working.
- **Make the list your own.** Add, change or remove applications in the
  built-in editor. The list is one JSON file, so you can keep it in a
  repository and use the same one on every machine.

## Get started

You need:

- An RTX Spark machine with Windows 11 on Arm. Dots RTX does not start on Intel
  or AMD computers.
- An administrator account and an internet connection.
- Plenty of free disk space for a long list. The home screen warns you below
  100 GB.
- winget, which comes with Windows 11. If `winget --version` fails in Windows
  Terminal, install **App Installer** from the Microsoft Store.

Install all Windows updates and restart first.

1. **Download it.** Get
   [dots-rtx.exe](https://github.com/cordya-ai/dots-rtx/releases/latest/download/dots-rtx.exe).
   Dots RTX is one file, with no setup program.
2. **Check the file (optional).** Open Windows Terminal, run this, and compare
   the result with the SHA-256 on [the site](https://cordya.ai/dots-rtx), under
   **Check the file you downloaded**.

   ```powershell
   Get-FileHash $HOME\Downloads\dots-rtx.exe
   ```

3. **Try the simulation.** It shows the whole interface and changes nothing.

   ```powershell
   & $HOME\Downloads\dots-rtx.exe --simulate
   ```

   The file is not signed yet. If Windows shows "Windows protected your PC",
   select **More info**, then **Run anyway**.
4. **Run it for real.** Right-click Start, open **Terminal (Admin)**, and run it
   without the option.

   ```powershell
   & $HOME\Downloads\dots-rtx.exe
   ```

   A window of at least 90 columns by 32 lines shows the full layout.

To update Dots RTX itself, download the new file over the old one. If the new
version brings a newer list of applications, it offers to update your
`apps.json`: applications you added stay, and built-in ones get their fixes.

To remove Dots RTX, delete `dots-rtx.exe` and `%LOCALAPPDATA%\DotsRTX`, which
holds its settings, list and logs. The applications it installed stay.

## Install your applications

![Dots RTX installing applications, with overall progress, the current download and the log](docs/install.png)

1. On the home screen, wait until **Installed applications** shows a number.
   Then choose **Install applications**. What you already have is marked with
   a green dot.
2. Pick what you want. The recommended applications are selected at first. For
   a small first run, press `n` to clear them and select two or three with
   Space.
3. Press Enter to review. You see the exact order, and anything added because
   your selection needs it.
4. Press Enter again to start. Leave the window open. The computer does not go
   to sleep while it works.
5. **If you selected Ubuntu applications,** a window opens the first time and
   asks for a new Ubuntu username and password. Dots RTX waits for you there.
6. **If Windows needs a restart,** Dots RTX asks before it goes on with the
   emulated applications. To keep the native ones first, stop with `c`, restart
   Windows, open Dots RTX as administrator again and choose **Resume the last
   install**.
7. At the end, go through **Left to do**. Some applications need you to sign in
   or download them yourself. Select one and press `o` to open its page.

## Update applications

![The Update screen, with the installed and the new version of each application](docs/update.png)

1. Choose **Update applications** on the home screen. Dots RTX asks winget,
   pip, npm, uv, Cargo, RubyGems, GitHub and Ubuntu what has a newer version.
   That takes a moment and changes no application.
2. Everything it found is selected, with the old and the new version. Clear
   what you want to keep as it is with Space, or `n` for all, and press Enter.
3. Close the applications you are about to update, then press Enter to start.
   Pause, cancel and resume work as they do for an install.

To look again later, choose **Look again** first.

Some applications do not appear there:

- **Versions fixed in the list,** such as the CUDA Toolkit, cuDNN, TensorRT for
  RTX, llama.cpp and the AI containers. PyTorch is fixed too, but Dots RTX
  offers its update when a newer list asks for a newer version.
- **Tools that do not say what is new,** such as vcpkg, VS Code extensions, the
  fonts and a few Ubuntu tools.
- **Applications whose installed version winget cannot tell.**

## Uninstall applications

1. Choose **Installed applications** on the home screen.
2. Select what you want to remove with Space and press Enter.
3. Read the review. It names every folder that will be deleted and every
   application that may stop working. Press Enter to start.

Only applications from the list below appear here. Dots RTX does not remove
Ubuntu, your Ubuntu account or the NVIDIA driver.

## Change the list of applications

The applications and their install commands are in a file, `apps.json`, in
`%LOCALAPPDATA%\DotsRTX`. Dots RTX writes it the first time it starts, from the
list built into it, and reads it at every start. You can add, change or remove
applications without a new version of Dots RTX.

1. Choose **Edit the application list** on the home screen.
2. Press `a` to add an application, Enter to change the one under the cursor,
   or `d` to remove it. `/` searches.
3. In an application, move between the settings with ↑↓ and change a choice
   with ←→. **Install steps** and **Remove steps** open with Enter. Each step
   has a kind (winget, download, GitHub release, PowerShell, Ubuntu shell,
   Docker image, open a page and others) and the settings that kind needs.
   Scripts open in a text area. Press Esc when you are done with it.
4. Press Ctrl+S to save. Dots RTX checks the application before it writes the
   file, and keeps the previous file as `apps.json.bak`.

Before it uses the file, Dots RTX checks that it is readable JSON, that every
application has a unique id, a group from the list of groups, a place to run
(Windows or Ubuntu) and install steps with what they need, that every
application it needs exists, and that there are no settings it does not know.
If something is wrong, it shows:

> Error in parsing the configuration file. Do you want to edit it or quit?

**Edit** opens the editor with the problems at the top. `p` jumps to the next
application with a problem. If the file is not readable JSON at all, the editor
shows the line and offers to restore the built-in list. Your file is then kept
as `apps.json.broken`.

You can also edit `apps.json` in any text editor. When a new version of Dots
RTX brings a newer built-in list, it asks once whether to update your file.
Applications you added stay; built-in applications you changed come back as
they are built in. **R** in the editor replaces the whole file with the
built-in list.

## Keys and options

| Where | Keys |
| --- | --- |
| Lists | Space selects, Enter reviews, `a` selects all shown, `n` none, `d` recommended, `f` filters, `/` searches, Tab switches between Install and Installed. In Update, everything found is selected at first |
| While it runs | `p` pauses and resumes, `c` cancels, `c` again offers to force a stop |
| At the end | `r` tries the rest again, `o` opens the page of an application you finish by hand, `l` opens the log |
| During and after a run | `v` changes the log level |
| Application list | Enter edits, `a` adds, `d` removes, `/` searches, `p` next problem, `R` restores the built-in list |
| An application or a step | ↑↓ moves, ←→ changes a choice, Space switches yes or no, Enter opens steps and scripts, Ctrl+S saves, Esc cancels |

- **Pause:** a download stops where it is. An installer that is already
  changing Windows finishes first, then the run holds.
- **Cancel:** what is installed stays. The next start offers to resume.

Options for the command line:

    dots-rtx.exe --simulate    try the interface; nothing is installed, updated or removed, and it edits a fresh copy of the list
    dots-rtx.exe --plan        print what the recommended selection installs
    dots-rtx.exe --list        print the whole catalog
    dots-rtx.exe --log-level errors    full, warning or errors, for this session
    dots-rtx.exe --config D:\my-apps.json    use another list of applications
    dots-rtx.exe --version

## Log level

Choose **Log level** on the home screen and press Enter to change it, or press
`v` during a run. Dots RTX remembers your choice.

| Level | What it logs |
| --- | --- |
| `full` | All output, including everything the installers print. This is the default |
| `warning` | Warnings and errors: retries, applications that need you or could not run, restarts, and failures |
| `errors` | Failures only |

At `warning` and `errors`, a failed application also logs the last lines it
printed, because the reason is usually there. The level applies to the log file
and to the log on the run screen. A change during a run affects the file from
that moment on.

## If something goes wrong

| What you see | What to do |
| --- | --- |
| "Needs administrator rights" | Close Dots RTX and open it from Terminal (Admin), or choose **Reopen as administrator** on the home screen |
| "Its installer refuses administrator mode" | Open Dots RTX in a normal Terminal window and install only that application |
| "winget found no update that fits this installation" | The application was installed another way. Update it from its own menu or its site |
| "winget is missing" | Install **App Installer** from the Microsoft Store |
| "Waits for a restart" | Restart Windows, then choose **Resume the last install** |
| "Docker Desktop is not running" | Open Docker Desktop once, accept its terms, then press `r` |
| "The download does not match the checksum" | The maker changed the file after winget recorded it, so it was not run. Retry in a few days |
| "vcpkg found none of the Visual Studio instances" | Open **Visual Studio Installer**, choose **Modify** on Visual Studio Community, and add the MSVC ARM64 build tools |
| "Visual Studio has no ARM64 C++ compiler" | Open **Visual Studio Installer**, choose **Modify**, and add the MSVC ARM64 build tools |
| "Error in parsing the configuration file" | Choose **Edit** and fix what is listed, or restore the built-in list |
| "Failed" | Press `r` to try again. Press `l` to read the log |

Logs are in `%LOCALAPPDATA%\DotsRTX\logs`. For a problem you want to look into,
set the [log level](#log-level) to `full` first.

## Safety

- Applications come from winget, the Microsoft Store, vendor sites, GitHub
  releases, language package managers, Ubuntu repositories and NVIDIA's
  container registry.
- A direct installer download runs only if it matches its published checksum
  or has a valid signature. ZIP downloads and install scripts come from the
  vendor over HTTPS without that check.

## All applications

<!-- applications:start -->

289 entries: 260 for Windows and 29 for Ubuntu.

| Status | Meaning | Entries |
| --- | --- | ---: |
| ✅ Native ARM64 | Built for ARM64. Runs at full speed. Installed first | 212 |
| 🟡 Emulated | Built for Intel or AMD. Windows translates it, so it can be slower. Installed second | 52 |
| ⚪ Not verified | Nobody has confirmed how it runs on ARM64. Installed last | 25 |

**Recommended** means selected at first. **By hand** means Dots RTX opens the
page and you finish it.

### System and developer tools

| Application | Status | Runs in | Recommended | By hand |
| --- | --- | --- | :---: | :---: |
| Windows and ASUS firmware updates | ✅ Native ARM64 | Windows |  | Yes |
| NVIDIA RTX Spark driver | ✅ Native ARM64 | Windows | Yes |  |
| NVIDIA app | ✅ Native ARM64 | Windows | Yes | Yes |
| PowerShell 7 | ✅ Native ARM64 | Windows | Yes |  |
| Visual Studio 2026 Build Tools | ✅ Native ARM64 | Windows | Yes |  |
| Visual Studio Code | ✅ Native ARM64 | Windows | Yes |  |
| Git | ✅ Native ARM64 | Windows | Yes |  |
| Git LFS | ✅ Native ARM64 | Windows | Yes |  |
| GitHub CLI | ✅ Native ARM64 | Windows | Yes |  |
| CMake | ✅ Native ARM64 | Windows | Yes |  |
| Ninja | ✅ Native ARM64 | Windows | Yes |  |
| Python 3.13 | ✅ Native ARM64 | Windows | Yes |  |
| uv | ✅ Native ARM64 | Windows | Yes |  |
| 7-Zip | ✅ Native ARM64 | Windows | Yes |  |
| Node.js LTS | ✅ Native ARM64 | Windows | Yes |  |
| Rust | ✅ Native ARM64 | Windows |  |  |
| LLVM and Clang | ✅ Native ARM64 | Windows |  |  |
| .NET SDK 10 | ✅ Native ARM64 | Windows |  |  |
| WinDbg | ✅ Native ARM64 | Windows |  |  |
| Sysinternals Suite | ✅ Native ARM64 | Windows |  |  |
| vcpkg | ✅ Native ARM64 | Windows |  |  |
| Scoop | ✅ Native ARM64 | Windows |  |  |

### NVIDIA SDKs and profilers

| Application | Status | Runs in | Recommended | By hand |
| --- | --- | --- | :---: | :---: |
| CUDA Toolkit 13.5.1 | ✅ Native ARM64 | Windows | Yes |  |
| cuDNN 9.29.0 | ✅ Native ARM64 | Windows | Yes |  |
| TensorRT for RTX 1.8.2 | ✅ Native ARM64 | Windows | Yes |  |
| TensorRT RTX Execution Provider 0.5.1 | ✅ Native ARM64 | Windows |  | Yes |
| Nsight Graphics 2026.4.1 | ✅ Native ARM64 | Windows |  |  |
| Nsight Aftermath SDK | ✅ Native ARM64 | Windows |  | Yes |
| Vulkan SDK 1.4.370 | ✅ Native ARM64 | Windows |  |  |
| PIX on Windows | ✅ Native ARM64 | Windows |  |  |
| DirectX Shader Compiler | ✅ Native ARM64 | Windows |  |  |
| DLSS SDK | ⚪ Not verified | Windows |  |  |
| Streamline | ⚪ Not verified | Windows |  |  |
| OptiX SDK | ⚪ Not verified | Windows |  | Yes |

### Python and AI libraries

| Application | Status | Runs in | Recommended | By hand |
| --- | --- | --- | :---: | :---: |
| PyTorch, TorchVision and TorchAudio (CUDA) | ✅ Native ARM64 | Windows | Yes |  |
| CUDA Python | ✅ Native ARM64 | Windows | Yes |  |
| CuPy | ✅ Native ARM64 | Windows | Yes |  |
| NumPy, SciPy, pandas, scikit-learn, Matplotlib | ✅ Native ARM64 | Windows | Yes |  |
| JupyterLab (AI environment) | ✅ Native ARM64 | Windows | Yes |  |
| Transformers, Accelerate, PEFT, Safetensors, HF Hub | ✅ Native ARM64 | Windows | Yes |  |
| ONNX and ONNX Runtime for Windows ML | ✅ Native ARM64 | Windows | Yes |  |
| pytest, Ruff, pybind11, nanobind, Cython | ✅ Native ARM64 | Windows | Yes |  |
| NVML bindings | ✅ Native ARM64 | Windows | Yes |  |
| Warp | ✅ Native ARM64 | Windows |  |  |
| nvmath-python | ✅ Native ARM64 | Windows |  |  |
| Numba | ✅ Native ARM64 | Windows |  |  |
| Diffusers | ✅ Native ARM64 | Windows |  |  |
| bitsandbytes | ✅ Native ARM64 | Windows |  |  |
| Model Optimizer | ✅ Native ARM64 | Windows |  |  |
| OpenCV (CPU) | ✅ Native ARM64 | Windows |  |  |
| PyNvVideoCodec | ✅ Native ARM64 | Windows |  |  |
| Weights & Biases | ✅ Native ARM64 | Windows |  |  |
| Miniconda | ✅ Native ARM64 | Windows |  |  |

### Local AI and agents

| Application | Status | Runs in | Recommended | By hand |
| --- | --- | --- | :---: | :---: |
| llama.cpp (CUDA) | ✅ Native ARM64 | Windows | Yes |  |
| Ollama | ✅ Native ARM64 | Windows | Yes |  |
| LM Studio | ✅ Native ARM64 | Windows | Yes |  |
| Foundry Local | ✅ Native ARM64 | Windows |  |  |
| Pi coding agent | ✅ Native ARM64 | Windows |  |  |
| OpenCode (terminal) | ✅ Native ARM64 | Windows | Yes |  |
| NVIDIA Skills | ✅ Native ARM64 | Windows |  |  |

### DGX Spark connection

| Application | Status | Runs in | Recommended | By hand |
| --- | --- | --- | :---: | :---: |
| NVIDIA Sync | ⚪ Not verified | Windows | Yes | Yes |
| OpenSSH client | ✅ Native ARM64 | Windows | Yes |  |
| VS Code Remote SSH | ✅ Native ARM64 | Windows | Yes |  |
| Tailscale | ✅ Native ARM64 | Windows | Yes |  |
| NVIDIA Personal AI Router (PAIR) | ✅ Native ARM64 | Windows | Yes |  |

### Desktop apps

| Application | Status | Runs in | Recommended | By hand |
| --- | --- | --- | :---: | :---: |
| 1Password | ✅ Native ARM64 | Windows | Yes |  |
| 1Password browser extension | ✅ Native ARM64 | Windows |  | Yes |
| Abacus AI Desktop | ⚪ Not verified | Windows |  | Yes |
| Adobe Acrobat Pro | 🟡 Emulated | Windows | Yes |  |
| SumatraPDF | ✅ Native ARM64 | Windows |  |  |
| Adobe Creative Cloud | 🟡 Emulated | Windows | Yes |  |
| Affinity | ✅ Native ARM64 | Windows | Yes |  |
| AnythingLLM Desktop | ✅ Native ARM64 | Windows | Yes |  |
| Rufus | ✅ Native ARM64 | Windows | Yes |  |
| balenaEtcher | 🟡 Emulated | Windows |  |  |
| Bambu Studio | 🟡 Emulated | Windows | Yes |  |
| OrcaSlicer | ✅ Native ARM64 | Windows |  |  |
| Bionic | 🟡 Emulated | Windows | Yes |  |
| Blackmagic Proxy Generator | ⚪ Not verified | Windows |  | Yes |
| Blackmagic RAW | ⚪ Not verified | Windows |  | Yes |
| Blender | ✅ Native ARM64 | Windows | Yes |  |
| Canva | 🟡 Emulated | Windows | Yes |  |
| Claude | ✅ Native ARM64 | Windows | Yes |  |
| Claude Code | ✅ Native ARM64 | Windows | Yes |  |
| BleachBit | 🟡 Emulated | Windows |  |  |
| HandBrake | ✅ Native ARM64 | Windows | Yes |  |
| Cua Driver | ✅ Native ARM64 | Windows | Yes |  |
| DaVinci Resolve | ✅ Native ARM64 | Windows | Yes | Yes |
| DeepSeek Harness | 🟡 Emulated | Windows | Yes |  |
| OpenCode | ✅ Native ARM64 | Windows |  |  |
| Discord | ✅ Native ARM64 | Windows | Yes |  |
| Duet Display | ⚪ Not verified | Windows |  |  |
| Epic Games Launcher | 🟡 Emulated | Windows | Yes |  |
| Heroic Games Launcher | ✅ Native ARM64 | Windows |  |  |
| Figma | ✅ Native ARM64 | Windows | Yes |  |
| Firefox | ✅ Native ARM64 | Windows | Yes |  |
| REAPER | ✅ Native ARM64 | Windows | Yes |  |
| Cakewalk Sonar | ⚪ Not verified | Windows |  | Yes |
| Gemini | ✅ Native ARM64 | Windows | Yes |  |
| GitHub Copilot | ✅ Native ARM64 | Windows | Yes |  |
| Syncthing | ✅ Native ARM64 | Windows |  |  |
| Google Chrome | ✅ Native ARM64 | Windows | Yes |  |
| Google Drive shortcut | ✅ Native ARM64 | Windows | Yes |  |
| Grammarly for Windows | 🟡 Emulated | Windows | Yes |  |
| Grammarly browser extension | ✅ Native ARM64 | Windows |  | Yes |
| Cursor | ✅ Native ARM64 | Windows | Yes |  |
| JupyterLab | ✅ Native ARM64 | Windows | Yes |  |
| PowerToys (Keyboard Manager) | ✅ Native ARM64 | Windows | Yes |  |
| Microsoft PowerPoint | ✅ Native ARM64 | Windows | Yes |  |
| Langflow | 🟡 Emulated | Windows | Yes |  |
| Linear | ✅ Native ARM64 | Windows | Yes |  |
| Logi Options+ | ⚪ Not verified | Windows |  |  |
| Lore Desktop | 🟡 Emulated | Windows | Yes |  |
| Microsoft Teams | ✅ Native ARM64 | Windows | Yes |  |
| Navicat Premium Lite | 🟡 Emulated | Windows | Yes |  |
| DBeaver Community | ✅ Native ARM64 | Windows |  |  |
| NordVPN | ✅ Native ARM64 | Windows | Yes | Yes |
| Notion | ✅ Native ARM64 | Windows | Yes |  |
| Notion Calendar | 🟡 Emulated | Windows | Yes |  |
| Obsidian | ✅ Native ARM64 | Windows | Yes |  |
| Typora | ✅ Native ARM64 | Windows | Yes |  |
| OneDrive | ✅ Native ARM64 | Windows | Yes |  |
| PandaCode | ✅ Native ARM64 | Windows | Yes |  |
| Parallels Client | ✅ Native ARM64 | Windows | Yes |  |
| Pinokio | ⚪ Not verified | Windows |  |  |
| Postman | ✅ Native ARM64 | Windows | Yes |  |
| Prime Video for Windows | ⚪ Not verified | Windows |  |  |
| Proton Drive | ✅ Native ARM64 | Windows | Yes |  |
| Python 3.14 | ✅ Native ARM64 | Windows | Yes |  |
| Raindrop.io | 🟡 Emulated | Windows | Yes |  |
| Read AI | 🟡 Emulated | Windows | Yes |  |
| MarkText | ✅ Native ARM64 | Windows | Yes |  |
| Signal | ✅ Native ARM64 | Windows | Yes |  |
| Singlebox | 🟡 Emulated | Windows | Yes |  |
| Ferdium | ✅ Native ARM64 | Windows |  |  |
| SketchUp 2026 | ⚪ Not verified | Windows |  |  |
| Slack | ✅ Native ARM64 | Windows | Yes |  |
| Snagit 2026 | 🟡 Emulated | Windows | Yes |  |
| Spark Desktop | 🟡 Emulated | Windows | Yes |  |
| Outlook | ✅ Native ARM64 | Windows |  |  |
| Speedtest | 🟡 Emulated | Windows | Yes |  |
| Spotify | ✅ Native ARM64 | Windows | Yes |  |
| Steam | 🟡 Emulated | Windows | Yes |  |
| Sublime Text | 🟡 Emulated | Windows | Yes |  |
| Zed | ✅ Native ARM64 | Windows |  |  |
| Switchbar | 🟡 Emulated | Windows | Yes |  |
| Telegram Desktop | ✅ Native ARM64 | Windows | Yes |  |
| Hyper-V | ⚪ Not verified | Windows |  |  |
| Typeless | 🟡 Emulated | Windows | Yes |  |
| superwhisper | ✅ Native ARM64 | Windows |  |  |
| UGREEN NAS | 🟡 Emulated | Windows | Yes |  |
| Vivaldi | ✅ Native ARM64 | Windows | Yes |  |
| VLC | ✅ Native ARM64 | Windows | Yes |  |
| Web Banking C6 Bank | ⚪ Not verified | Windows |  | Yes |
| Web PKI | ⚪ Not verified | Windows |  |  |
| WezTerm | 🟡 Emulated | Windows | Yes |  |
| WhatsApp | ✅ Native ARM64 | Windows | Yes |  |
| WinBox | ✅ Native ARM64 | Windows | Yes |  |
| Windows App | ✅ Native ARM64 | Windows | Yes |  |
| Wireshark | ✅ Native ARM64 | Windows | Yes |  |
| Visual Studio Community | ✅ Native ARM64 | Windows | Yes |  |
| Zotero | ✅ Native ARM64 | Windows | Yes |  |
| AirPort Utility for Windows | ⚪ Not verified | Windows |  |  |
| Power Automate | 🟡 Emulated | Windows | Yes |  |
| Thorium Reader | ✅ Native ARM64 | Windows | Yes |  |
| calibre | ✅ Native ARM64 | Windows |  |  |
| GoldenDict-ng | 🟡 Emulated | Windows | Yes |  |
| GeoGebra Classic | 🟡 Emulated | Windows | Yes |  |
| Apple Music | ⚪ Not verified | Windows |  |  |
| iCloud for Windows | ⚪ Not verified | Windows |  |  |
| Microsoft To Do | ⚪ Not verified | Windows |  |  |
| Microsoft Copilot | ✅ Native ARM64 | Windows | Yes |  |
| Apple TV | ⚪ Not verified | Windows |  |  |
| Godot Engine | ✅ Native ARM64 | Windows | Yes |  |

### Command-line tools

| Application | Status | Runs in | Recommended | By hand |
| --- | --- | --- | :---: | :---: |
| Oh My Posh | ✅ Native ARM64 | Windows |  |  |
| 1Password CLI | 🟡 Emulated | Windows | Yes |  |
| Android CLI | 🟡 Emulated | Windows | Yes |  |
| Android SDK Platform-Tools (adb) | 🟡 Emulated | Windows | Yes |  |
| Azure CLI | 🟡 Emulated | Windows | Yes |  |
| Cursor CLI | ✅ Native ARM64 | Windows | Yes |  |
| Google Cloud CLI | 🟡 Emulated | Windows | Yes |  |
| Slack CLI | ⚪ Not verified | Windows |  |  |
| Temurin JDK 27 | 🟡 Emulated | Windows | Yes |  |
| Microsoft OpenJDK 25 | ✅ Native ARM64 | Windows |  |  |
| Vercel CLI | ✅ Native ARM64 | Windows | Yes |  |
| AWS CDK | ✅ Native ARM64 | Windows | Yes |  |
| AWS CLI | 🟡 Emulated | Windows | Yes |  |
| AWS SAM CLI | 🟡 Emulated | Windows | Yes |  |
| bat | ✅ Native ARM64 | Windows | Yes |  |
| WinFlexBison | 🟡 Emulated | Windows |  |  |
| boost | ✅ Native ARM64 | Windows |  |  |
| bottom | ✅ Native ARM64 | Windows | Yes |  |
| btop4win | 🟡 Emulated | Windows |  |  |
| Bun | ✅ Native ARM64 | Windows | Yes |  |
| cppcheck | 🟡 Emulated | Windows | Yes |  |
| diff-so-fancy | ✅ Native ARM64 | Windows | Yes |  |
| Docker CLI | ✅ Native ARM64 | Windows |  |  |
| doxygen | 🟡 Emulated | Windows | Yes |  |
| duf | ✅ Native ARM64 | Windows | Yes |  |
| dust | ✅ Native ARM64 | Windows | Yes |  |
| eza | ✅ Native ARM64 | Windows | Yes |  |
| Fabric | ✅ Native ARM64 | Windows | Yes |  |
| fastfetch | ✅ Native ARM64 | Windows | Yes |  |
| fastlane | ✅ Native ARM64 | Windows | Yes |  |
| fd | ✅ Native ARM64 | Windows | Yes |  |
| FFmpeg | ✅ Native ARM64 | Windows | Yes |  |
| GnuWin32 FindUtils | 🟡 Emulated | Windows |  |  |
| Firebase CLI | ✅ Native ARM64 | Windows | Yes |  |
| FireFly CLI | ✅ Native ARM64 | Windows | Yes |  |
| fzf | ✅ Native ARM64 | Windows | Yes |  |
| git-crypt | 🟡 Emulated | Windows | Yes |  |
| git-delta | ✅ Native ARM64 | Windows | Yes |  |
| git-filter-repo | ✅ Native ARM64 | Windows | Yes |  |
| git-interactive-rebase-tool | ✅ Native ARM64 | Windows | Yes |  |
| git-secrets | ✅ Native ARM64 | Windows | Yes |  |
| glances | ✅ Native ARM64 | Windows | Yes |  |
| Go | ✅ Native ARM64 | Windows | Yes |  |
| go-task | ✅ Native ARM64 | Windows | Yes |  |
| Google Workspace CLI | ⚪ Not verified | Windows |  |  |
| Gradle | ✅ Native ARM64 | Windows | Yes |  |
| Helm | ✅ Native ARM64 | Windows | Yes |  |
| herdr | 🟡 Emulated | Windows | Yes |  |
| hf | ✅ Native ARM64 | Windows | Yes |  |
| HTTPie | ✅ Native ARM64 | Windows | Yes |  |
| jq | ✅ Native ARM64 | Windows | Yes |  |
| Kotlin compiler | ✅ Native ARM64 | Windows | Yes |  |
| kubectl | ✅ Native ARM64 | Windows | Yes |  |
| IPFS Desktop | 🟡 Emulated | Windows | Yes |  |
| lazygit | ✅ Native ARM64 | Windows | Yes |  |
| Lua for Windows (includes LuaRocks) | 🟡 Emulated | Windows | Yes |  |
| make | 🟡 Emulated | Windows | Yes |  |
| dua | ✅ Native ARM64 | Windows | Yes |  |
| gdu | 🟡 Emulated | Windows |  |  |
| Neovim | ✅ Native ARM64 | Windows | Yes |  |
| ncat (part of Nmap) | 🟡 Emulated | Windows | Yes |  |
| Netlify CLI | ✅ Native ARM64 | Windows | Yes |  |
| Newman | ✅ Native ARM64 | Windows | Yes |  |
| Microsoft Build of OpenJDK 17 | ✅ Native ARM64 | Windows | Yes |  |
| pnpm | ✅ Native ARM64 | Windows | Yes |  |
| pre-commit | ✅ Native ARM64 | Windows | Yes |  |
| procs | ✅ Native ARM64 | Windows | Yes |  |
| RubyInstaller | ✅ Native ARM64 | Windows | Yes |  |
| signal-cli | ⚪ Not verified | Windows |  | Yes |
| Starship | ✅ Native ARM64 | Windows | Yes |  |
| steamguard-cli | ✅ Native ARM64 | Windows | Yes |  |
| SwiftFormat | ⚪ Not verified | Windows |  | Yes |
| Symfony CLI | 🟡 Emulated | Windows | Yes |  |
| Terraform | 🟡 Emulated | Windows | Yes |  |
| OpenTofu | ✅ Native ARM64 | Windows |  |  |
| tree-sitter CLI | ✅ Native ARM64 | Windows | Yes |  |
| wget | 🟡 Emulated | Windows |  |  |
| yt-dlp | ✅ Native ARM64 | Windows | Yes |  |
| zlib | ✅ Native ARM64 | Windows | Yes |  |
| zoxide | ✅ Native ARM64 | Windows | Yes |  |

### Fonts

| Application | Status | Runs in | Recommended | By hand |
| --- | --- | --- | :---: | :---: |
| CaskaydiaCove Nerd Font | ✅ Native ARM64 | Windows | Yes |  |
| Hack Nerd Font | ✅ Native ARM64 | Windows | Yes |  |
| JetBrainsMono Nerd Font | ✅ Native ARM64 | Windows | Yes |  |
| Symbols Nerd Font | ✅ Native ARM64 | Windows | Yes |  |

### WSL 2 Ubuntu

| Application | Status | Runs in | Recommended | By hand |
| --- | --- | --- | :---: | :---: |
| WSL 2 with Ubuntu | ✅ Native ARM64 | Ubuntu | Yes |  |
| Ubuntu account | ✅ Native ARM64 | Ubuntu | Yes |  |
| Build tools, git and curl | ✅ Native ARM64 | Ubuntu | Yes |  |
| uv (Ubuntu) | ✅ Native ARM64 | Ubuntu | Yes |  |
| bison | ✅ Native ARM64 | Ubuntu | Yes |  |
| Elixir | ✅ Native ARM64 | Ubuntu | Yes |  |
| automake | ✅ Native ARM64 | Ubuntu | Yes |  |
| fpart | ✅ Native ARM64 | Ubuntu | Yes |  |
| gdb | ✅ Native ARM64 | Ubuntu | Yes |  |
| GNU Stow | ✅ Native ARM64 | Ubuntu | Yes |  |
| tmux and tpm | ✅ Native ARM64 | Ubuntu | Yes |  |
| NVIDIA Brev CLI | ✅ Native ARM64 | Ubuntu | Yes |  |
| CUDA Toolkit for Linux | ✅ Native ARM64 | Ubuntu |  |  |
| NVIDIA Container Toolkit | ✅ Native ARM64 | Ubuntu |  |  |
| Fine-tuning environment | ✅ Native ARM64 | Ubuntu |  |  |
| TensorBoard, MLflow, tiktoken, gRPC and nvitop | ✅ Native ARM64 | Ubuntu |  |  |
| Docker Desktop | ✅ Native ARM64 | Windows | Yes |  |
| doxygen (Ubuntu) | ✅ Native ARM64 | Ubuntu |  |  |
| Nmap (Ubuntu) | ✅ Native ARM64 | Ubuntu |  |  |
| netcat (Ubuntu) | ✅ Native ARM64 | Ubuntu |  |  |
| git-crypt (Ubuntu) | ✅ Native ARM64 | Ubuntu |  |  |
| LuaRocks (Ubuntu) | ✅ Native ARM64 | Ubuntu |  |  |
| AWS CLI (Ubuntu) | ✅ Native ARM64 | Ubuntu |  |  |
| Google Cloud CLI (Ubuntu) | ✅ Native ARM64 | Ubuntu |  |  |
| Azure CLI (Ubuntu) | ✅ Native ARM64 | Ubuntu |  |  |
| Langflow (Ubuntu) | ✅ Native ARM64 | Ubuntu |  |  |

### AI containers

| Application | Status | Runs in | Recommended | By hand |
| --- | --- | --- | :---: | :---: |
| NGC account and API key | ✅ Native ARM64 | Windows |  | Yes |
| PyTorch container | ✅ Native ARM64 | Ubuntu |  |  |
| vLLM container | ✅ Native ARM64 | Ubuntu |  |  |
| TensorRT-LLM container | ✅ Native ARM64 | Ubuntu |  |  |
| SGLang container | ✅ Native ARM64 | Ubuntu |  |  |

<!-- applications:end -->

## Build it yourself

You need Go 1.27.

    GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o dots-rtx.exe .
    go test ./...

The tests run on Linux or macOS with stand-ins for the Windows tools. The
catalog is `internal/catalog/catalog.json`. After a change to it, update the
list above with `go test . -update`. After a change to the version or the logo,
update the banner with `go test ./internal/ui -update`.

## The website

`web/` is [cordya.ai/dots-rtx](https://cordya.ai/dots-rtx), also at
[dots-rtx.vercel.app](https://dots-rtx.vercel.app). Vercel builds it on every
push. To build it yourself you need Node 22 or later:

    node web/build.mjs                          writes web/public
    python3 -m http.server -d web/public        serves it

- The list of applications and its numbers come from `catalog.json`.
- The download, its version and its checksum come from the latest GitHub
  release. Attach `dots-rtx.exe` to every release, or the build stops. Deploy
  the site again after a release, because it only looks when it is built.
- The screens are recorded from simulation mode. After a change to the
  interface, run `bash web/capture.sh` (needs tmux).
- Colors, type and components follow Anima, the design system of Cordya AI.

`docs/install.png` and `docs/update.png` in this README are pictures of the
site's screens.

## Contact

Questions, ideas, or a fleet of RTX Spark machines to set up? Write to
[contacts@cordya.ai](mailto:contacts@cordya.ai). To report a problem, open an
[issue](https://github.com/cordya-ai/dots-rtx/issues). For a security problem,
follow the [security policy](SECURITY.md) instead.

## License

Copyright (C) 2027, [Cordya AI](https://cordya.ai). Released under the
[MIT License](LICENSE).

NVIDIA, RTX and CUDA are trademarks of NVIDIA Corporation. Other names belong to
their owners.
