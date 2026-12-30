#!/bin/sh
# Prints a status line badge, for example "⚑ Mira · API-2 +1 ✉ #1234 · Ana ".
# The apricot part names the urgent items. The rest names the new items for you.
# Prints nothing when urgent.tsv and new.tsv are both missing or empty.
# Prints nothing when status.txt is missing or older than 2 minutes: then zingd stopped, and the items are old.
here=$(dirname "$0")
dir=$(sh "$here/../zing-data.sh")
[ -n "$(find "$dir/status.txt" -prune -mmin -2 2>/dev/null)" ] || exit 0
set --
[ -s "$dir/urgent.tsv" ] && set -- "$@" "$dir/urgent.tsv"
[ -s "$dir/new.tsv" ] && set -- "$@" "$dir/new.tsv"
[ $# -gt 0 ] || exit 0
LC_ALL=C awk -f "$here/zing-items.awk" -f "$here/zing-badge.awk" "$@" 2>/dev/null
exit 0
