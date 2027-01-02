#!/bin/sh
# A false zing program for the tests. It writes each call to $ZING_LOG, with each argument in brackets.
for arg in "$@"; do
	printf '[%s]' "$arg" >> "$ZING_LOG"
done
printf '\n' >> "$ZING_LOG"
if [ -n "$ZING_FAIL" ]; then
	printf 'zing: %s\n' "$ZING_FAIL" >&2
	exit 1
fi
# A zing of version 0.2.0 does not know --owner.
if [ -n "$ZING_OLD" ] && [ "$*" = "--json --all --owner" ]; then
	printf 'zing: zing --json does not know "--all --owner". Use zing --json or zing --json --all.\n' >&2
	exit 1
fi
case "$1" in
--json) cat "$ZING_JSON" ;;
--version) printf 'zing 0.2.0 linux/amd64 go1.27\n' ;;
count) printf '%s\n' "${ZING_COUNT:-⚑1 ●1 ○1}" ;;
done) printf 'zing marked %s as done.\n' "$2" ;;
explain) printf '%s  A title\nThe rules read these fields:\n  source  gitlab\nThe rule "reviews" (/home/ana/rules.yaml, line 4) gives the priority for_you.\n' "$2" ;;
open) printf 'zing opened %s in the browser.\n' "$2" ;;
snooze) printf '%s stays hidden until Sat 03:00.\n' "$2" ;;
undo) printf 'zing has no action to undo.\n' ;;
esac
