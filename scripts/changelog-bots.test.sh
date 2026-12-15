#!/usr/bin/env bash
set -euo pipefail

# Offline tests for changelog-bots.sh — builds throwaway git repos with real
# merge commits, no network. Run by `make changelog-bots-test`.

here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
failures=0

new_repo() { # new_repo <name>: repo with a tagged v1.0.0 and a CHANGELOG
	local d="$tmp/$1"
	mkdir -p "$d" && cd "$d"
	git init -q -b main .
	git config user.email t@example.com && git config user.name t && git config core.autocrlf false
	git config commit.gpgsign false && git config core.autocrlf false
	printf '# Changelog\n\nIntro.\n\n## [1.0.0] - January 1, 2026\n\n### Changed\n\n- old entry ([#1](https://example.invalid/pull/1))\n' > CHANGELOG.md
	git add . && git commit -q -m "init"
	git tag v1.0.0
}

merge_pr() { # merge_pr <number> <branch> <title>
	git checkout -q -b "$2" main
	echo "$1" >> "file-$1.txt" && git add . && git commit -q -m "wip $1"
	git checkout -q main
	git merge -q --no-ff -m "Merge pull request #$1 from djryanj/$2" -m "$3" "$2"
}

squash_pr() { # squash_pr <number> <author> <title>: a one-parent squash commit, as GitHub makes
	echo "$1" >> "file-$1.txt" && git add .
	git commit -q --author="$2 <1+$2@users.noreply.github.com>" -m "$3 (#$1)" -m "body line that is not the title"
}

run() { REPO_URL=https://example.invalid bash "$here/changelog-bots.sh" "$@" >/dev/null; }

check() { # check <label> <command...>: pass when the command succeeds
	local label="$1"
	shift
	if ! "$@"; then
		echo "FAIL: $label"
		failures=$((failures + 1))
	fi
}
has() { grep -qF -- "$1" CHANGELOG.md; }
lacks() { ! grep -qF -- "$1" CHANGELOG.md; }

# 1. No open section: one is created, headed with the version being cut.
new_repo create
merge_pr 10 dependabot/npm_and_yarn/foo "chore(frontend): bump foo from 1 to 2 in /frontend"
merge_pr 11 renovate/bar "chore(deps): update bar to v3"
run 1.0.1
check "creates the Unreleased section" has "## [1.0.1] - Unreleased"
check "lists the dependabot PR" has "- chore(frontend): bump foo from 1 to 2 in /frontend ([#10](https://example.invalid/pull/10))"
check "lists the renovate PR" has "- chore(deps): update bar to v3 ([#11](https://example.invalid/pull/11))"
check "puts the new section above the old one" test "$(grep -n 'Unreleased' CHANGELOG.md | cut -d: -f1)" -lt "$(grep -n '1.0.0' CHANGELOG.md | cut -d: -f1)"

# 2. Idempotent: a second run changes nothing.
before="$(cat CHANGELOG.md)"
run 1.0.1
check "second run is a no-op" test "$before" = "$(cat CHANGELOG.md)"

# 3. An existing Unreleased/Changed section is added to, not duplicated.
new_repo existing
printf '# Changelog\n\n## [1.0.1] - Unreleased\n\n### Added\n\n- a hand entry\n\n## [1.0.0] - January 1, 2026\n\n### Changed\n\n- old\n' > CHANGELOG.md
git commit -q -am "hand entry"
merge_pr 20 dependabot/go_modules/x "chore(backend): bump x"
run 1.0.1
check "reuses the open section" test "$(grep -c 'Unreleased' CHANGELOG.md)" -eq 1
check "adds a Changed subsection when missing" has "### Changed"
check "keeps the hand entry" has "- a hand entry"
check "adds the bot entry" has "[#20](https://example.invalid/pull/20)"

# 4. An existing Changed list gets the entry on top.
new_repo changed
printf '# Changelog\n\n## [1.0.1] - Unreleased\n\n### Changed\n\n- a hand entry\n\n## [1.0.0] - January 1, 2026\n' > CHANGELOG.md
git commit -q -am "hand entry"
merge_pr 30 dependabot/docker/y "chore(devcontainer): bump y"
run 1.0.1
check "hand entry leads, bot line trails" test "$(grep -n 'a hand entry' CHANGELOG.md | cut -d: -f1)" -lt "$(grep -n 'bump y' CHANGELOG.md | cut -d: -f1)"
check "does not add a second Changed heading" test "$(grep -c '^### Changed' CHANGELOG.md)" -eq 1

# 5. Human PRs, release PRs, merges before the last tag and PRs already in the
#    file are all left alone.
new_repo skip
merge_pr 40 dependabot/old/z "chore: bump z (before the tag)"
git tag -f v1.0.1 >/dev/null
printf '%s\n' "- chore: bump z (before the tag) ([#40](https://example.invalid/pull/40))" >> CHANGELOG.md
git commit -q -am "tag follow-up" && git tag -f v1.0.1 >/dev/null
merge_pr 41 feat/human-change "feat: a human change"
merge_pr 42 release/v1.0.2 "chore(release): prepare v1.0.2"
merge_pr 43 dependabot/already/here "chore: already listed"
printf '%s\n' "- chore: already listed ([#43](https://example.invalid/pull/43))" >> CHANGELOG.md
git commit -q -am "listed by hand"
before="$(cat CHANGELOG.md)"
run 1.0.2
check "no bot PRs to add: file unchanged" test "$before" = "$(cat CHANGELOG.md)"
check "did not list the human PR" lacks "a human change"
check "did not list the release PR" lacks "prepare v1.0.2"

# 6. No tag at all: the whole history is scanned.
rm -rf "$tmp/notag" && mkdir "$tmp/notag" && cd "$tmp/notag"
git init -q -b main . && git config user.email t@example.com && git config user.name t && git config commit.gpgsign false && git config core.autocrlf false
printf '# Changelog\n\n## [0.1.0] - January 1, 2026\n' > CHANGELOG.md
git add . && git commit -q -m init
merge_pr 50 dependabot/a/b "chore: bump b"
run 0.1.1
check "works with no release tag" has "[#50](https://example.invalid/pull/50)"

# 7. Squash-merged PRs (the current style): bots are listed, humans are not.
new_repo squash
squash_pr 60 "dependabot[bot]" "chore(frontend): bump q from 1 to 2 in /frontend"
squash_pr 61 "renovate[bot]" "chore(deps): update r"
squash_pr 62 "djryanj" "fix: a human squash"
squash_pr 63 "github-actions[bot]" "chore: not a dependency bot"
run 1.0.1
check "lists a dependabot squash" has "- chore(frontend): bump q from 1 to 2 in /frontend ([#60](https://example.invalid/pull/60))"
check "lists a renovate squash" has "- chore(deps): update r ([#61](https://example.invalid/pull/61))"
check "ignores a human squash" lacks "a human squash"
check "ignores other bots" lacks "not a dependency bot"
check "keeps the title only, not the body" lacks "body line that is not the title"

# line <text>: the line number of the first line containing text
line() { grep -nF -- "$1" CHANGELOG.md | head -1 | cut -d: -f1; }

# 8. Hand-written work entries are collected alongside the bot lines.
# 8a. Added + Fixed but no Changed: Changed is created between them (Keep a
#     Changelog order), and every hand entry is untouched.
new_repo order
printf '# Changelog\n\n## [1.0.1] - Unreleased\n\n### Added\n\n- hand added feature\n\n### Fixed\n\n- hand fix\n\n## [1.0.0] - January 1, 2026\n\n### Changed\n\n- old\n' > CHANGELOG.md
git commit -q -am "hand entries"
merge_pr 70 dependabot/go_modules/p "chore(backend): bump p"
run 1.0.1
check "Added stays first" test "$(line '### Added')" -lt "$(line '### Changed')"
check "Changed lands between Added and Fixed" test "$(line '### Changed')" -lt "$(line '### Fixed')"
check "bot line is under the new Changed" test "$(line 'bump p')" -gt "$(line '### Changed')" -a "$(line 'bump p')" -lt "$(line '### Fixed')"
check "hand Added entry kept" has "- hand added feature"
check "hand Fixed entry kept" has "- hand fix"
check "exactly one open section" test "$(grep -c 'Unreleased' CHANGELOG.md)" -eq 1

# 8b. Only Fixed: Changed goes above it. Only Added: Changed goes after it.
new_repo onlyfixed
printf '# Changelog\n\n## [1.0.1] - Unreleased\n\n### Fixed\n\n- hand fix\n\n## [1.0.0] - January 1, 2026\n' > CHANGELOG.md
git commit -q -am "hand entry"
merge_pr 71 dependabot/a/a "chore: bump a"
run 1.0.1
check "Changed goes above a lone Fixed" test "$(line '### Changed')" -lt "$(line '### Fixed')"
new_repo onlyadded
printf '# Changelog\n\n## [1.0.1] - Unreleased\n\n### Added\n\n- hand added\n\n## [1.0.0] - January 1, 2026\n' > CHANGELOG.md
git commit -q -am "hand entry"
merge_pr 72 dependabot/b/b "chore: bump b"
run 1.0.1
check "Changed goes below a lone Added" test "$(line '### Added')" -lt "$(line '### Changed')"
check "Changed stays inside the open section" test "$(line '### Changed')" -lt "$(line '## [1.0.0]')"

# 8c. A multi-line hand bullet in Changed is left whole, with the bot lines after it.
new_repo multiline
printf '# Changelog\n\n## [1.0.1] - Unreleased\n\n### Changed\n\n- **A real change.** First line of prose\n  that wraps onto a second line, and a third\n  ([c32f8d8](https://example.invalid/commit/c32f8d8)).\n- another hand entry\n\n### Security\n\n- hand security note\n\n## [1.0.0] - January 1, 2026\n' > CHANGELOG.md
git commit -q -am "hand entries"
merge_pr 73 renovate/c "chore(deps): update c"
run 1.0.1
check "wrapped bullet kept whole" has "  that wraps onto a second line, and a third"
check "both hand bullets precede the bot line" test "$(line 'another hand entry')" -lt "$(line 'update c')"
check "bot line stays above Security" test "$(line 'update c')" -lt "$(line '### Security')"
check "Security entry kept" has "- hand security note"

# 8d. A CRLF changelog keeps its line endings and still finds the heading.
new_repo crlf
printf '# Changelog\r\n\r\n## [1.0.1] - Unreleased\r\n\r\n### Changed\r\n\r\n- hand entry\r\n\r\n## [1.0.0] - January 1, 2026\r\n' > CHANGELOG.md
git commit -q -am "crlf" 2>/dev/null
merge_pr 74 dependabot/d/d "chore: bump d"
run 1.0.1
check "CRLF: one open section" test "$(grep -c Unreleased CHANGELOG.md)" -eq 1
check "CRLF: every line still ends in CR" test "$(tr -cd "\r" < CHANGELOG.md | wc -c)" -eq "$(wc -l < CHANGELOG.md)"
check "CRLF: bot line added" has "bump d"

# 8e. End to end with prepare-release's own stamp: hand entries and bot lines end up
#     under one dated heading, and release's "has a dated entry" check passes.
new_repo stamp
printf '# Changelog\n\n## [1.0.1] - Unreleased\n\n### Fixed\n\n- hand fix\n\n## [1.0.0] - January 1, 2026\n' > CHANGELOG.md
git commit -q -am "hand entry"
merge_pr 75 dependabot/e/e "chore: bump e"
run 1.0.1
RELEASE_VERSION=1.0.1
sed -i -E "0,/^## \[[^]]*\] - Unreleased[[:space:]]*\$|^## \[Unreleased\][[:space:]]*\$/s//## [$RELEASE_VERSION] - December 14, 2026/" CHANGELOG.md
check "stamped heading is dated" has "## [1.0.1] - December 14, 2026"
check "nothing is left Unreleased" lacks "Unreleased"
check "release gate would pass" bash -c "grep -E \"^## \\[$RELEASE_VERSION\\] - \" CHANGELOG.md | grep -vq Unreleased"
check "stamped section holds the hand fix and the bot line" test "$(line 'hand fix')" -gt "$(line '## [1.0.1]')" -a "$(line 'bump e')" -gt "$(line '## [1.0.1]')" -a "$(line 'bump e')" -lt "$(line '## [1.0.0]')"

# 9. Usage errors.
if bash "$here/changelog-bots.sh" >/dev/null 2>&1; then
	echo "FAIL: missing version should be an error"
	failures=$((failures + 1))
fi

if [[ $failures -gt 0 ]]; then
	echo "$failures check(s) failed"
	exit 1
fi
echo "changelog-bots: all checks passed"
