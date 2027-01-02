# Security policy

Dots RTX runs as administrator and installs other software, so we take
security reports seriously.

## Supported versions

Only the [latest release](https://github.com/cordya-ai/dots-rtx/releases/latest)
gets security fixes. If you use an older version, update first and check
whether the problem is still there.

## Report a vulnerability

Use GitHub's private form:
[report a vulnerability](https://github.com/cordya-ai/dots-rtx/security/advisories/new).
Only the maintainers can read it. If you have no GitHub account, write to
[contacts@cordya.ai](mailto:contacts@cordya.ai) with "Dots RTX security" in the
subject.

Please do not open a public issue, pull request or discussion about it.

Include what you can of this:

- The version, from `dots-rtx.exe --version`, and your Windows version.
- What an attacker could do, and what they need to do it.
- The steps to repeat it, in `--simulate` mode if it shows there.
- The part of the log that matters, from `%LOCALAPPDATA%\DotsRTX\logs`. Logs
  can hold your user name, folder names and the output of installers, so
  remove anything private first.

We will work on a fix with you, and publish it in a new release. Please give us
the time to do that before you share the details. Tell us if you want to be
named in the release notes.

## What to report here

- A way to make Dots RTX run a command, or install or delete something, that
  the person did not choose.
- A download that runs although its checksum or signature is wrong.
- An entry in the built-in list that points to the wrong or an unsafe source.
- A way for someone without administrator rights to gain them through Dots RTX
  or its files.
- A problem with [cordya.ai/dots-rtx](https://cordya.ai/dots-rtx) or the file it
  offers.

A vulnerability in an application that Dots RTX installs belongs to its maker.
Tell us too if the built-in list should stop offering it.

## Known limits

- `dots-rtx.exe` is not signed yet. Compare its SHA-256 with the one on
  [the site](https://cordya.ai/dots-rtx), under **Check the file you
  downloaded**.
- A direct installer download runs only if it matches its published checksum or
  has a valid signature. ZIP downloads and install scripts come from the vendor
  over HTTPS without that check.
- `apps.json` holds commands that Dots RTX runs as administrator. Use a list
  from someone else only after you have read it.
