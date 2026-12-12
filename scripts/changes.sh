#!/bin/sh
# Changelog fragments (.changes/README.md): `scripts/changes.sh check` validates them,
# `scripts/changes.sh fold X.Y.Z [Name]` writes them into CHANGELOG.md and removes them (the release only).
set -eu
cd "$(dirname "$0")/.."

types='feat fix model docs chore'

check() {
	bad=0
	for f in .changes/*.md; do
		[ "$f" = ".changes/README.md" ] && continue
		[ -e "$f" ] || continue
		slug=${f#.changes/}; slug=${slug%.md}
		case "$slug" in *[!a-z0-9-]*|-*|*-) echo "$f: the name must be lowercase letters, digits and dashes"; bad=1; continue ;; esac
		l1=$(sed -n 1p "$f"); l2=$(sed -n 2p "$f"); l3=$(sed -n 3p "$f"); l4=$(sed -n 4p "$f"); rest=$(sed -n '5,$p' "$f")
		type=${l2#type: }
		if [ "$l1" != "---" ] || [ "$l3" != "---" ] || [ "$type" = "$l2" ] || ! echo " $types " | grep -q " $type "; then
			echo "$f: expected a front matter '---', 'type: feat|fix|model|docs|chore', '---'"; bad=1; continue
		fi
		case "$l4" in ""|"- "*) echo "$f: the text is one line, plain words, no leading '- '"; bad=1; continue ;; esac
		if [ -n "$rest" ]; then echo "$f: one line of text only"; bad=1; fi
	done
	[ "$bad" = 0 ] && echo "fragments ok"
	return $bad
}

fold() {
	version=${1:?usage: changes.sh fold X.Y.Z [Name]}
	name=${2:-}
	echo "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || { echo "version must be X.Y.Z"; exit 2; }
	check
	out=$(mktemp)
	{
		echo "## $version${name:+ \"$name\"} - $(date +%Y-%m-%d)"
		echo
		for t in feat model fix docs chore; do
			case $t in feat) h=Features ;; model) h=Models ;; fix) h=Fixes ;; docs) h=Docs ;; chore) h=Maintenance ;; esac
			items=""
			for f in .changes/*.md; do
				[ "$f" = ".changes/README.md" ] && continue
				[ -e "$f" ] || continue
				[ "$(sed -n 2p "$f")" = "type: $t" ] && items="$items
- $(sed -n 4p "$f")"
			done
			[ -n "$items" ] && { echo "### $h"; echo "$items" | sed '1{/^$/d}'; echo; }
		done
		[ -f CHANGELOG.md ] && cat CHANGELOG.md
	} > "$out"
	mv "$out" CHANGELOG.md
	for f in .changes/*.md; do [ "$f" = ".changes/README.md" ] || git rm -q "$f"; done
	echo "CHANGELOG.md written; fragments removed"
}

case "${1:-}" in
	check) check ;;
	fold) shift; fold "$@" ;;
	*) echo "usage: $0 check | fold X.Y.Z [Name]"; exit 2 ;;
esac
