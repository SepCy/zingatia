#!/bin/sh
# Prints the data folder of zingd: $ZING_DATA, or .data of the checkout that holds this script, or
# the standard folder of an installed zingd.
repo=$(cd "$(dirname "$0")/.." && pwd)
case ${XDG_DATA_HOME:-} in
/*) standard=$XDG_DATA_HOME/zingatia ;;
*) standard=$HOME/.local/share/zingatia ;;
esac
if [ -n "${ZING_DATA:-}" ]; then
	printf '%s\n' "$ZING_DATA"
elif [ -d "$repo/.data" ]; then
	printf '%s\n' "$repo/.data"
else
	printf '%s\n' "$standard"
fi
