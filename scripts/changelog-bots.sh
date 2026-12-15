#!/usr/bin/env bash
set -euo pipefail

# Adds one CHANGELOG.md line for every Dependabot/Renovate PR merged since the
# last release tag. Run by `make prepare-release` (via `make changelog-bots`),
# so the entries are written once, on the release branch, by one process.
#
# Why this exists, and why it replaced per-PR entries: .github/workflows/
# auto-changelog.yml used to commit an entry onto every bot PR branch. Every
# one of those entries went in at the same line of CHANGELOG.md, so merging
# the first PR left every other one conflicting, and the only way out was
# `@dependabot recreate` (a force-push that takes hours) followed by
# re-running the workflow. The bot's own `[skip ci]` commit also left the
# PR head with no checks. Bot PRs now touch no changelog at all.
#
# Source of truth is git, not the GitHub API. A bot PR is recognised on the
# first-parent history in either of the two ways this repo has merged them:
#   - squash merge (current): the commit is authored by dependabot[bot] or
#     renovate[bot] and its subject ends in " (#N)"; the title is the subject.
#   - merge commit (older): "Merge pull request #N from djryanj/dependabot/..."
#     (or renovate/), whose body's first line is the PR title.
# Everything else (human PRs, release PRs) is changelogged by hand.
#
# Usage: scripts/changelog-bots.sh X.Y.Z
#   VERSION   heading to create ("## [X.Y.Z] - Unreleased") if there is no
#             open section yet; the caller stamps the date afterwards.
# Environment (for tests):
#   CHANGELOG  file to edit (default: CHANGELOG.md in the repo root)
#   TARGET     ref to read history from (default: HEAD)
#   SINCE      ref to start after (default: the newest vN.N.N tag reachable
#              from TARGET; with no tag, all of history)
#
# Idempotent: a PR whose "[#N](" link is already in the file is skipped, which
# also covers the entries the old workflow wrote into already-merged PRs.

version="${1:-}"
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[A-Za-z0-9][A-Za-z0-9.-]*)?$ ]] || {
	echo "usage: $0 X.Y.Z[-pre]" >&2
	exit 2
}

repo_root="$(git rev-parse --show-toplevel)"
changelog="${CHANGELOG:-$repo_root/CHANGELOG.md}"
target="${TARGET:-HEAD}"
[[ -f "$changelog" ]] || {
	echo "changelog-bots: $changelog not found" >&2
	exit 1
}

since="${SINCE:-$(git describe --tags --abbrev=0 --match 'v[0-9]*.[0-9]*.[0-9]*' "$target" 2>/dev/null || true)}"
range="$target"
[[ -n "$since" ]] && range="$since..$target"

repo_url="${REPO_URL:-https://github.com/djryanj/media-viewer}"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# One "number<TAB>title" line per bot merge, newest first. Records are split
# on \x1e and fields on \x1f so a body with blank lines can't confuse it.
git -C "$repo_root" log --first-parent --format='%an%x1f%s%x1f%b%x1e' "$range" |
	awk 'BEGIN { RS = "\036"; FS = "\037" }
	{
		sub(/^\n+/, "", $0)
		author = $1; subject = $2; num = ""; title = ""
		if (match(subject, /^Merge pull request #[0-9]+ from [^\/]+\/(dependabot|renovate)\//)) {
			num = subject
			sub(/^Merge pull request #/, "", num)
			sub(/ from .*/, "", num)
			n = split($3, body, "\n")
			for (i = 1; i <= n; i++) if (body[i] ~ /[^ \t]/) { title = body[i]; break }
		} else if ((author == "dependabot[bot]" || author == "renovate[bot]") && match(subject, / \(#[0-9]+\)$/)) {
			num = substr(subject, RSTART + 3, RLENGTH - 4)
			title = substr(subject, 1, RSTART - 1)
		}
		sub(/^[ \t]+/, "", title); sub(/[ \t\r]+$/, "", title)
		if (num != "" && title != "") print num "\t" title
	}' > "$tmp/prs.tsv"

: > "$tmp/entries.txt"
while IFS=$'\t' read -r num title; do
	grep -qF "[#${num}](" "$changelog" && continue
	printf -- '- %s ([#%s](%s/pull/%s))\n' "$title" "$num" "$repo_url" "$num" >> "$tmp/entries.txt"
done < "$tmp/prs.tsv"

if [[ ! -s "$tmp/entries.txt" ]]; then
	echo "changelog-bots: no new bot PRs since ${since:-the beginning}; CHANGELOG.md unchanged."
	exit 0
fi

awk -v BINMODE=3 -v entries="$tmp/entries.txt" -v version="$version" '
	# Hand-written entries are never moved or edited: bot lines are appended to
	# the END of the open section, in its "### Changed" list (so real work leads and
	# dependency bumps trail), and a missing "### Changed" is created in Keep a
	# Changelog order (after "### Added", before Fixed/Security/etc).
	function out(s) { print s nl }
	function emit_entries(   l) {
		while ((getline l < entries) > 0) print l nl
		close(entries)
	}
	{ lines[NR] = $0 }
	END {
		n = NR
		nl = (n > 0 && lines[1] ~ /\r$/) ? "\r" : ""
		u = 0
		for (i = 1; i <= n; i++) {
			l = tolower(lines[i])
			if (l ~ /^## \[[^]]*\] - unreleased[ \t\r]*$/ || l ~ /^## \[unreleased\][ \t\r]*$/) { u = i; break }
		}
		if (u) {
			e = n + 1
			for (i = u + 1; i <= n; i++) if (lines[i] ~ /^## /) { e = i; break }
			c = 0
			for (i = u + 1; i < e; i++) if (!c && lines[i] ~ /^### Changed[ \t\r]*$/) { c = i }
			if (c) {
				# end of the Changed list: up to the next heading, minus trailing blanks
				ce = e
				for (i = c + 1; i < e; i++) if (lines[i] ~ /^### /) { ce = i; break }
				last = ce - 1
				while (last > c && lines[last] ~ /^[ \t\r]*$/) last--
				for (i = 1; i <= last; i++) print lines[i]
				if (last == c) out("")
				emit_entries()
				for (i = last + 1; i <= n; i++) print lines[i]
			} else {
				# new Changed subsection: before the first subsection that is not Added,
				# else at the end of the open section (after its last non-blank line)
				pos = 0
				for (i = u + 1; i < e; i++) if (lines[i] ~ /^### / && lines[i] !~ /^### Added[ \t\r]*$/) { pos = i; break }
				if (!pos) { pos = e; while (pos - 1 > u && lines[pos - 1] ~ /^[ \t\r]*$/) pos-- }
				for (i = 1; i < pos; i++) print lines[i]
				if (pos - 1 > u && lines[pos - 1] !~ /^[ \t\r]*$/) out("")
				else if (pos - 1 == u) out("")
				out("### Changed")
				out("")
				emit_entries()
				rest = pos
				while (rest <= n && lines[rest] ~ /^[ \t\r]*$/) rest++
				if (rest <= n) out("")
				for (i = rest; i <= n; i++) print lines[i]
			}
		} else {
			first = 0
			for (i = 1; i <= n; i++) if (lines[i] ~ /^## /) { first = i; break }
			if (!first) first = n + 1
			for (i = 1; i < first; i++) print lines[i]
			out("## [" version "] - Unreleased")
			out("")
			out("### Changed")
			out("")
			emit_entries()
			if (first <= n) out("")
			for (i = first; i <= n; i++) print lines[i]
		}
	}' "$changelog" > "$tmp/new.md"

cp "$tmp/new.md" "$changelog"
echo "changelog-bots: added $(wc -l < "$tmp/entries.txt" | tr -d ' ') entr(y/ies) to $(basename "$changelog"):"
sed 's/^/  /' "$tmp/entries.txt"
