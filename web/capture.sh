#!/bin/bash
# Records the screens shown on the site from simulation mode. Needs tmux and Go.
# Run it after a change to the interface: bash web/capture.sh
set -euo pipefail
cd "$(dirname "$0")/.."
out=$PWD/web/screens
work=$(mktemp -d)
go build -o "$work/dots-rtx" .

record() { # size name, columns, rows
  local size=$1 t="tmux -L dots-$1"
  mkdir -p "$work/$size"
  start() {
    $t new-session -d -s d -x "$1" -y "$2" "HOME=$work/$size COLORTERM=truecolor $work/dots-rtx --simulate"
    seen "Look again" && sleep 2
  }
  key() { $t send-keys -t d "$@"; sleep .4; }
  seen() { for _ in $(seq 400); do $t capture-pane -t d -p | tr '\n' ' ' | grep -qE "$1" && return; sleep .1; done; echo "$size: never saw $1" >&2; return 1; }
  shot() { $t capture-pane -t d -e -p > "$out/$1-$size.ansi"; }

  start "$2" "$3"
  key Enter; for _ in $(seq 23); do $t send-keys -t d Down; done; sleep .5; shot choose
  key Enter; shot review
  key Enter; seen 'TensorRT for RTX 1.8.2 +ARM64.*Downloading +[0-9]{2,3} MB'; shot install
  key p; sleep 1; shot pause
  $t kill-server; sleep .5
  start "$2" "$3"
  key Down; key Enter; key Down; key Down; key Space; key Down; key Space; shot uninstall
  $t kill-server; sleep .5
  start "$2" "$3"
  key Down; key Down; key Down; key Down; key Enter; key Down; key Down; key Down; key Enter; shot edit
  $t kill-server; sleep .5
  start "$2" "$3"
  key Down; key Down; key Enter; seen "1.0 → 1.1"; key Down; key Space; shot update
  $t kill-server
}
record wide 104 36 & a=$!
record narrow 60 32 & b=$!
wait $a; wait $b
rm -rf "$work"
