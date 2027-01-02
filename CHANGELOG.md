# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.22.1] - 01-02-2027

### Added

- feat(ui): a spinner shows while a seek waits on a repackaged or transcoded video. ([#776](https://github.com/djryanj/media-viewer/issues/776))
- feat(transcoding): `PLAYBACK_DEBUG=true` turns on tools for investigating playback problems: an on-screen readout in the player, reports in the server log, and an imitated slow connection. ([#776](https://github.com/djryanj/media-viewer/issues/776))
- feat(transcoding): videos too heavy to play sped up (bit rate x speed over 40 Mbit/s) switch to a lighter stream, at most 720p and about 4 Mbit/s, and back again at lower speeds, keeping the position. ([#773](https://github.com/djryanj/media-viewer/issues/773))
- feat(transcoding): re-encoded videos show their full length immediately and can be sought anywhere, instead of the seek bar growing as they encode. The encoder stops when you leave the video. ([#773](https://github.com/djryanj/media-viewer/issues/773))

### Fixed

- fix(transcoding): H.264 MP4s whose audio and video are stored far apart are repackaged into a segmented stream as you watch, without re-encoding the video, so they no longer freeze when you seek. The copy is paced so that it does not flood slow cache storage. ([#776](https://github.com/djryanj/media-viewer/issues/776))
- fix(transcoding): NVENC transcodes are cut into 2 s segments as intended, and 29.97 fps sources no longer get broken timestamps in the NVIDIA image. ([#773](https://github.com/djryanj/media-viewer/issues/773))
- fix(ui): sped-up transcoded video buffers further ahead, so a slow segment is less likely to cause a skip. ([#773](https://github.com/djryanj/media-viewer/issues/773))
- fix(ui): the lightbox releases videos and images preloaded for items you have moved away from. ([#773](https://github.com/djryanj/media-viewer/issues/773))
- fix(indexer): walk and indexing progress logs report the current rate, with the average labelled beside it, instead of only an average that reads as the current speed. ([#775](https://github.com/djryanj/media-viewer/issues/775))

## [0.22.0] - 12-29-2026

### Added

- feat(ui): hide files and folders from gallery folders, search, and tag results, with a "Show hidden" toggle to bring them back. ([#730](https://github.com/djryanj/media-viewer/issues/730))
- feat(ui): video playback speed control (0.5x to 10x) in the lightbox and playlist player. The speed carries over to the next video, and each video recalls the speed it was last watched at. Pitch is preserved, and audio is switched off at 3x and above. ([#761](https://github.com/djryanj/media-viewer/issues/761))

### Changed

- refactor(ui): replace deprecated Svelte 5 APIs so the frontend builds without warnings: `class:` directives become `class` arrays, `{@const}` becomes `{const $derived}`, and `use:` actions become `{@attach}` attachments. No behavior change. ([#757](https://github.com/djryanj/media-viewer/issues/757))
- test(ui): the gallery load smoke test no longer fails when another test deletes a collection while it is loading. ([#765](https://github.com/djryanj/media-viewer/issues/765))
- test(ui): collection reorder tests use unique collection names, so parallel runs no longer collide. ([#768](https://github.com/djryanj/media-viewer/issues/768))
- chore(deps): update all non-major dependencies ([#760](https://github.com/djryanj/media-viewer/pull/760))
- chore(deps): update softprops/action-gh-release digest to 4b16ca3 ([#759](https://github.com/djryanj/media-viewer/pull/759))

### Fixed

- fix(ui): remove the ignored Vite `manualChunks` option (replaced with rolldown `codeSplitting`) and lazy-load `hls.js` only when a transcoded video is played, so the ~580 kB library is no longer part of the initial page load. ([#757](https://github.com/djryanj/media-viewer/issues/757))
- fix(ui): toggling loop (`L`) in the lightbox no longer restarts the current video. ([#763](https://github.com/djryanj/media-viewer/issues/763))
- fix(ui): one collection failing to load no longer drops the gallery ordering of all the other collections. ([#767](https://github.com/djryanj/media-viewer/issues/767))

## [0.21.2] - 12-21-2026

### Changed

- chore(deps): update github actions ([#746](https://github.com/djryanj/media-viewer/pull/746))
- chore(deps): update module github.com/golangci/golangci-lint to v2.16.0 ([#747](https://github.com/djryanj/media-viewer/pull/747))
- chore(deps): update all non-major dependencies ([#752](https://github.com/djryanj/media-viewer/pull/752))
- fix(deps): update module golang.org/x/crypto to v0.62.0 ([#754](https://github.com/djryanj/media-viewer/pull/754))
- chore(deps): update golangci/golangci-lint-action action to v10 ([#755](https://github.com/djryanj/media-viewer/pull/755))
- chore(deps): update node.js to v26.15.1 ([#753](https://github.com/djryanj/media-viewer/pull/753))
- build(deps): bump renovatebot/github-action from 48.0.1 to 48.0.2 ([#750](https://github.com/djryanj/media-viewer/pull/750))
- build(deps): bump softprops/action-gh-release from 3.0.5 to 3.0.6 ([#751](https://github.com/djryanj/media-viewer/pull/751))
- fix(deps): update go modules ([#744](https://github.com/djryanj/media-viewer/pull/744))
- chore(deps): update all non-major dependencies ([#745](https://github.com/djryanj/media-viewer/pull/745))
- build(deps): bump golang.org/x/sys from 0.50.0 to 0.51.0 ([#743](https://github.com/djryanj/media-viewer/pull/743))
- chore(deps): update node.js to v26.15.0 ([#748](https://github.com/djryanj/media-viewer/pull/748))

## [0.21.1] - 12-08-2026

### Changed

- build(deps): bump renovatebot/github-action from 46.3.15 to 48.0.1 ([#727](https://github.com/djryanj/media-viewer/pull/727))
- chore(deps): update github actions ([#736](https://github.com/djryanj/media-viewer/pull/736))
- chore(deps): update alpine docker tag to v3.25 ([#737](https://github.com/djryanj/media-viewer/pull/737))
- chore(deps): update node.js to v26.14.0 ([#738](https://github.com/djryanj/media-viewer/pull/738))
- fix(deps): update module golang.org/x/crypto to v0.60.0 ([#739](https://github.com/djryanj/media-viewer/pull/739))

### Fixed

- fix(ui): dragging the gallery scrubber (or scrolling during a jump) in a large folder no longer crashes the page with a 500 error. Overlapping jump / load-more / load-previous requests could merge a stale page into a newer one, duplicating rows and triggering Svelte's `each_key_duplicate`; the gallery store now discards responses from superseded requests. ([#740](https://github.com/djryanj/media-viewer/issues/740))

## [0.21.0] - 12-04-2026

### Added

- feat(ui): collections are reordered by dragging items in the grid itself, on mouse and touch (press and hold, then drag), replacing the separate Reorder / Save / Cancel list mode. The new order is saved automatically (saves are serialized; a failed save restores the previous order). **Reverse order** stays in the header. ([#729](https://github.com/djryanj/media-viewer/issues/729))
- feat(ui): removing items from a collection shows an **Undo** toast that restores them to their original positions. Toasts can now carry an action button. ([#729](https://github.com/djryanj/media-viewer/issues/729))
- feat(ui): the collection page now shows the selection toolbar, with a **Remove** button that takes the selected items out of the collection directly. Previously the only way was to select the items, open the collections menu and click the same collection again. ([#728](https://github.com/djryanj/media-viewer/issues/728))

### Fixed

- fix(ui): drag-to-reorder in the favorites strip now works on touch screens (press, hold, then drag); it previously used HTML5 drag-and-drop, which does not fire on touch. Quick successive reorders are no longer dropped while a save is in flight. ([#729](https://github.com/djryanj/media-viewer/issues/729))
- fix(ui): the collection page no longer shows the type-filter chips and sort menu, which reloaded the last-browsed folder into the gallery store instead of acting on the collection. ([#729](https://github.com/djryanj/media-viewer/issues/729))
- fix(ui): on the collection page, Select All, shift-range select, drag-select and bulk tag/favorite now operate on the collection's items; the page previously never handed its items to the gallery store. ([#728](https://github.com/djryanj/media-viewer/issues/728))
- fix(ui): items removed from a collection (via the collections panel, the lightbox or the new Remove button) now disappear from the open collection view immediately instead of staying until the page is reloaded. ([#728](https://github.com/djryanj/media-viewer/issues/728))

### Changed

- build(frontend): replaced SvelteKit's deprecated `config.alias` (`$lib`) with a `#lib/*` subpath import declared in `package.json`; all imports now use `#lib/...` with explicit module extensions as required by SvelteKit 3. ([#731](https://github.com/djryanj/media-viewer/issues/731))
- test(frontend): Vitest now uses `pool: 'vmThreads'`, creating the happy-dom environment once per worker instead of once per test file; the unit suite runs about 3x faster. ([#731](https://github.com/djryanj/media-viewer/issues/731))

## [0.20.4] - 11-28-2026

### Changed

- chore(deps): update github actions ([#706](https://github.com/djryanj/media-viewer/pull/706))
- build(deps): bump mikepenz/release-changelog-builder-action from 6.4.0 to 6.5.0 ([#711](https://github.com/djryanj/media-viewer/pull/711))
- chore(deps): update all non-major dependencies ([#718](https://github.com/djryanj/media-viewer/pull/718))
- build(deps): bump golang.org/x/crypto from 0.58.0 to 0.59.0 ([#721](https://github.com/djryanj/media-viewer/pull/721))
- build(deps): bump renovatebot/github-action from 46.3.11 to 46.3.15 ([#722](https://github.com/djryanj/media-viewer/pull/722))
- build(deps): bump actions/setup-go from 7.0.0 to 7.1.0 ([#723](https://github.com/djryanj/media-viewer/pull/723))
- build(deps): bump softprops/action-gh-release from 3.0.3 to 3.0.4 ([#714](https://github.com/djryanj/media-viewer/pull/714))
- build(deps): bump docker/login-action from 4.7.0 to 4.8.0 ([#715](https://github.com/djryanj/media-viewer/pull/715))
- chore(deps): update all non-major dependencies ([#707](https://github.com/djryanj/media-viewer/pull/707))
- chore(deps): update node.js to v26 ([#710](https://github.com/djryanj/media-viewer/pull/710))
- chore(deps): update node.js to v24.22.1 ([#704](https://github.com/djryanj/media-viewer/pull/704))
- chore(deps): update all non-major dependencies ([#691](https://github.com/djryanj/media-viewer/pull/691))
- chore(deps): update module github.com/golangci/golangci-lint to v2.15.0 ([#692](https://github.com/djryanj/media-viewer/pull/692))
- chore(deps): update tonistiigi/xx docker tag to v1.10.0 ([#693](https://github.com/djryanj/media-viewer/pull/693))
- build(deps): bump actions/upload-artifact from 7.0.1 to 7.0.2 ([#698](https://github.com/djryanj/media-viewer/pull/698))
- build(deps): bump github.com/davidbyttow/govips/v2 from 2.19.0 to 2.20.0 ([#699](https://github.com/djryanj/media-viewer/pull/699))
- chore(deps): bump go to v1.27.3.
- build(ci): ffmpeg is installed as a pinned static build (new local action `.github/actions/setup-ffmpeg`: SHA-256 verified, cached, download retried) instead of through apt in every CI/release job that needs it, avoiding apt's large dependency tree. ([#716](https://github.com/djryanj/media-viewer/issues/716))
- test(ci): the sample media cache is now keyed only on the generator script (no `restore-keys` fallback), so an old cache can no longer mask a changed generator, and `download-sample-media` is renamed `generate-sample-media` (the Make target remains as an alias). ([#716](https://github.com/djryanj/media-viewer/issues/716))

### Fixed

- test(transcoder): the HLS session integration tests now wait for their (asynchronous) mock ffmpeg process to exit before the temp directory is removed, fixing an intermittent `TempDir RemoveAll cleanup: directory not empty` failure under the race detector. ([#716](https://github.com/djryanj/media-viewer/issues/716))
- fix(ci): the "Prepare Sample Media" job ran until the 360-minute limit when picsum.photos stopped returning images (every download retried and failed), and 5 of the 7 default videos had started returning HTTP 403. Sample media is now generated locally with ffmpeg: no network, deterministic, and about a minute instead of 15. ([#716](https://github.com/djryanj/media-viewer/issues/716))
- test(ci): the generated library is deliberately varied instead of uniform: images from 32px to 10000x6000 (panoramas, tall strips, jpg/png/webp/gif/bmp/tiff, an animated gif, EXIF orientation) and videos from 160x120 to 4K, 1s to 2min, 10-60fps, portrait and landscape, with and without audio, in h264/HEVC/VP9/MPEG-4 across mp4/webm/mov/avi/mkv. The generator has its own test (`make test-sample-media`), which now runs in CI. ([#716](https://github.com/djryanj/media-viewer/issues/716))

## [0.20.3] - 10-22-2026

### Added

- feat(ui): a collection can now be deleted from its page (trash button in the header, with a confirmation; the files themselves are untouched) and you are returned to the collections list. ([#700](https://github.com/djryanj/media-viewer/issues/700))
- feat(ui): the collections menu (library item button, multi-select toolbar, lightbox) now has an "Open collection" link beside each collection, so you can jump to a collection straight from the menu. It closes the lightbox/menu first, and is a 44px touch target on phones. ([#700](https://github.com/djryanj/media-viewer/issues/700))
- feat(ui): the reorder view has a one-click "Reverse order" button (applied on Save like any other reorder). ([#700](https://github.com/djryanj/media-viewer/issues/700))

### Fixed

- fix(ui): the collection button on a library item now shows an "Add to collection" tooltip on hover. ([#700](https://github.com/djryanj/media-viewer/issues/700))
- fix(ui): on touch devices the collection page's header buttons and the reorder up/down buttons are larger touch targets. ([#700](https://github.com/djryanj/media-viewer/issues/700))

## [0.20.2] - 10-20-2026

### Fixed

- fix(ui): the media controls can now be dismissed with a tap, in the lightbox and on playlist pages, and stay dismissed. On touch, tapping a video toggles the player controls (play/pause stays on the centre button; mouse clicks still play/pause), and tapping an image toggles the lightbox toolbar and arrows. Previously a tap only ever showed the controls, and a paused video forced them to stay up. The dismissal is remembered while swiping or stepping to the next/previous item — it no longer re-appears on each new video — and resets when the lightbox is closed or the playlist is left. ([#695](https://github.com/djryanj/media-viewer/issues/695))

## [0.20.1] - 10-18-2026

### Fixed

- fix(tags): the lightbox tag panel is usable on phones. Opening it no longer focuses the tag field, so the on-screen keyboard and the auto-suggestion list no longer appear over (and hide) the item's tags; on touch the panel lists tags first, then the add field, with suggestions capped beneath it and a "Done" button to close it. The panel also scrolls now: the lightbox's page-level touch handling was cancelling native scrolling and treating drags inside the panel as swipe-to-close / swipe-to-navigate, so touches inside the panel are now left to the browser. Follow-up to #682. ([#682](https://github.com/djryanj/media-viewer/issues/682))

## [0.20.0] - 10-16-2026

### Fixed

- fix(ui): closing the lightbox with Escape (desktop) or the back button/gesture (mobile) no longer also navigates up a level. The lightbox's Escape handler now marks the keypress as handled so the gallery's "go to parent folder" shortcut ignores it, and a back press while the lightbox is open now only dismisses the lightbox instead of also popping the history entry. ([#681](https://github.com/djryanj/media-viewer/issues/681))

### Changed

- chore(deps): update SvelteKit to v3 together with `@sveltejs/adapter-static` v4, `svelte` 5.57, `vite` 8.3 and `typescript` 6 (SvelteKit 3's peer requirements). Migrated to the v3 APIs: configuration moved from `svelte.config.js` into the `sveltekit()` Vite plugin (now flat, with an explicit `$lib` alias), `$app/stores` replaced by `$app/state`, and `tsconfig.json` extends `$app/tsconfig`. ([#673](https://github.com/djryanj/media-viewer/pull/673))
- feat(tags): one tagging experience everywhere. The lightbox, the gallery context menu and the multi-select "Tag" panel now share a single `TagPanel` component instead of three separate implementations. Edits save through the per-tag add/remove endpoints (bulk endpoints for a selection) rather than overwriting a file's whole tag list, so a panel left open can no longer wipe tags added elsewhere (e.g. by the autotagger). Failed saves revert the display and show an error. ([#682](https://github.com/djryanj/media-viewer/issues/682))
- feat(tags): tagging several items now shows which tags are on _every_ selected item (solid chips) and which are on only some (dimmed chips with an `n/m` count). Tapping a partial tag offers "Add to all" or "Remove from all"; previously a union of all tags was shown as if every item had them, and removing one removed it from everything.
- feat(tags): tapping a tag chip opens an action menu (Search for tag, Exclude from search, Remove) instead of immediately leaving the lightbox for a search. The search page's tag-filter pills are now tappable as a whole: tap cycles include → exclude → off.
- feat(ui): tagging is usable on touch devices. On coarse-pointer devices chips, remove buttons, suggestion rows, clipboard buttons and the search-filter pills are 44px targets; the tag input takes its own row with suggestions listed beneath it in flow (so they can't be hidden by the on-screen keyboard); and the search filter bar scrolls horizontally rather than wrapping into a wall of tiny pills. Desktop layout is unchanged.
- refactor(tags): the gallery context menu no longer has its own duplicate Copy/Paste tag buttons (the editor's built-in ones are used), and the toolbar's "Paste tags to selected" now applies in a single request.
- chore(deps): update all non-major dependencies ([#664](https://github.com/djryanj/media-viewer/pull/664))
- chore(deps): update node.js to v24.22.0 ([#665](https://github.com/djryanj/media-viewer/pull/665))
- fix(deps): update go modules (govips 2.19, go-webauthn 0.18.2, prometheus client_golang 1.25, `golang.org/x/{crypto,image,sys,term}`) ([#666](https://github.com/djryanj/media-viewer/pull/666))
- chore(deps): update module github.com/golangci/golangci-lint to v2.14.0, and satisfy its `exhaustive` check on the `FileType` switches in the media handlers and thumbnailer ([#669](https://github.com/djryanj/media-viewer/pull/669))
- chore(deps): update dependency happy-dom to v21 ([#675](https://github.com/djryanj/media-viewer/pull/675))
- build(deps): bump anchore/sbom-action from 0.24.0 to 0.24.3 ([#649](https://github.com/djryanj/media-viewer/pull/649))
- build(deps): bump renovatebot/github-action from 46.3.1 to 46.3.8 ([#671](https://github.com/djryanj/media-viewer/pull/671))
- build(deps): bump mikepenz/release-changelog-builder-action from 6.3.0 to 6.4.0 ([#674](https://github.com/djryanj/media-viewer/pull/674))
- build(deps): bump actions/download-artifact from 8.0.1 to 8.0.2 ([#676](https://github.com/djryanj/media-viewer/pull/676))
- build(deps): bump actions/setup-node from 7.0.0 to 7.1.0 ([#680](https://github.com/djryanj/media-viewer/pull/680))

## [0.19.7] - 09-17-2026

### Fixed

- fix(tags): a tag manually removed from a file no longer reappears the next time the autotagger reprocesses it. Because the autotagger's EXIF/XMP tag merge is purely additive with no record of what a user had explicitly removed, a deleted `file_tags` row was indistinguishable from one that had simply never been created, so any full or manually-triggered autotagger pass would silently re-add it. Removals now record a tombstone that the autotagger's merge respects, and re-adding the same tag afterward (via single, bulk, or "set tags" actions) clears the tombstone again so it isn't stripped a second time. ([#661](https://github.com/djryanj/media-viewer/issues/661))

## [0.19.6] - 09-17-2026

### Fixed

- fix(indexer): WebM videos are no longer silently skipped during indexing. A copy-paste bug in the video format table listed `.webp` (an image extension) where `.webm` was meant to be, so `.webm` files were classified as unsupported and never appeared in the library, despite the transcoder already treating WebM as a browser-compatible container needing no re-encode. ([#658](https://github.com/djryanj/media-viewer/issues/658))
- fix(indexer): RealMedia files (`.rm`, `.ram`, `.rmvb`) are no longer silently skipped during indexing. The extension wasn't in the video format table, so the indexer classified them as unsupported and they never appeared in the library at all. The transcoder already re-encodes any codec/container it doesn't recognize as browser-compatible, so once indexed, RealVideo streams are transcoded to MP4 like any other legacy format. ([#652](https://github.com/djryanj/media-viewer/issues/652))
- fix(deps): patch high-severity `brace-expansion` DoS vulnerability ([GHSA-mh99-v99m-4gvg](https://github.com/advisories/GHSA-mh99-v99m-4gvg), [GHSA-rgw5-rvv9-x895](https://github.com/advisories/GHSA-rgw5-rvv9-x895)) pulled in transitively via eslint's `minimatch` dependency. A low-severity `cookie` advisory pinned by `@sveltejs/kit` remains and is tracked in [#655](https://github.com/djryanj/media-viewer/issues/655). ([#656](https://github.com/djryanj/media-viewer/pull/656))

### Changed

- chore(deps): update all non-major dependencies ([#635](https://github.com/djryanj/media-viewer/pull/635))
- fix(deps): update go modules ([#637](https://github.com/djryanj/media-viewer/pull/637))
- build(deps): bump golang from 1.26-bookworm to 1.27-bookworm ([#646](https://github.com/djryanj/media-viewer/pull/646))
- chore(deps): update github actions ([#634](https://github.com/djryanj/media-viewer/pull/634))
- chore(deps): update vitest monorepo to v5 ([#650](https://github.com/djryanj/media-viewer/pull/650))
- chore(devcontainer): bump `docker-in-docker` feature to v4 and add the `github-cli` feature ([#656](https://github.com/djryanj/media-viewer/pull/656))

## [0.19.5] - 08-05-2026

### Fixed

- fix(ui): one giant thumbnail per row on firefox, stacked, untappable sort bar, and pressing back didn't go back in the listing (e.g., to the previous folder). Pressing back twice rapidly anywhere in the app now closes it.

### Changed

- chore(deps): update all non-major dependencies ([#626](https://github.com/djryanj/media-viewer/pull/626))
- chore(deps): update node.js to v24.19.0 ([#627](https://github.com/djryanj/media-viewer/pull/627))
- fix(deps): update module github.com/mattn/go-sqlite3 to v1.14.49 ([#628](https://github.com/djryanj/media-viewer/pull/628))
- chore(deps): update github actions ([#629](https://github.com/djryanj/media-viewer/pull/629))
- chore(deps): update mcr.microsoft.com/devcontainers/javascript-node docker tag to v26 ([#630](https://github.com/djryanj/media-viewer/pull/630))
- chore(deps): update github actions to v7 ([#608](https://github.com/djryanj/media-viewer/pull/608))
- build(deps): bump actions/cache/restore from 5.1.0 to 6.1.0 ([#610](https://github.com/djryanj/media-viewer/pull/610))
- chore(deps): update github actions ([#605](https://github.com/djryanj/media-viewer/pull/605))
- chore(deps): update all non-major dependencies ([#606](https://github.com/djryanj/media-viewer/pull/606))
- build(deps): bump github.com/mattn/go-sqlite3 from 1.14.47 to 1.14.48 ([#616](https://github.com/djryanj/media-viewer/pull/616))
- build(deps): bump actions/setup-python from 6.2.0 to 7.0.0 ([#617](https://github.com/djryanj/media-viewer/pull/617))
- build(deps): bump actions/setup-go from 6.4.0 to 7.0.0 ([#618](https://github.com/djryanj/media-viewer/pull/618))
- chore(deps): update ghcr.io/devcontainers/features/docker-in-docker docker tag to v4 ([#619](https://github.com/djryanj/media-viewer/pull/619))
- build(deps): bump github.com/prometheus/client_golang from 1.23.2 to 1.24.1 ([#620](https://github.com/djryanj/media-viewer/pull/620))

## [0.19.4] - 07-26-2026

### Fixed

- fix(indexer): change detection no longer stats every top-level directory on every poll. With `POLL_INTERVAL` at its 30s default that was 2,880 stat calls per directory per day — a permanent background load on large libraries, and pure round-trip cost on network mounts. Each poll now sweeps a bounded window of 64 directories and the next one resumes where it left off, so the whole tree is still covered at a fraction of the rate. A newly appeared directory is also detected from its name alone, with no stat at all. ([#621](https://github.com/djryanj/media-viewer/issues/621))
- fix(indexer): a subdirectory that fails to stat during change detection is now logged and counted instead of being silently skipped. A dangling symlink, a removed directory, or a stale filehandle failed on every poll indefinitely with no trace in the logs or metrics, hiding a permanent source of filesystem errors. New counters: `media_viewer_indexer_poll_subdir_stats_total` and `media_viewer_indexer_poll_stat_errors_total`. ([#621](https://github.com/djryanj/media-viewer/issues/621))
- fix(indexer): image files are no longer re-opened on every index run to content-sniff them. The GIF-in-a-.jpg check required an `open()`+`read()` of every image in the library every `INDEX_INTERVAL` (30m by default); the result is now reused when a file's size and modification time are unchanged since the previous run. Files that have changed on disk are still sniffed. New counters: `media_viewer_indexer_sniff_cache_hits_total` and `media_viewer_indexer_sniff_opens_total`. Note that extending the sniff to recognise a new format now requires an index rebuild to reclassify existing files. ([#621](https://github.com/djryanj/media-viewer/issues/621))
- fix(thumbnails): serving a cached thumbnail no longer touches the media volume. Each request previously stat'd the source file twice — once in the HTTP handler and once inside the generator — both before the local cache was consulted, so a gallery of 100 cached thumbnails cost 200 filesystem round-trips. The cache is now read first and the source is validated only on a cache miss, where it has to be read anyway. Response codes are unchanged: missing files still return 404, and a path indexed as a file but present on disk as a directory still returns 400. ([#621](https://github.com/djryanj/media-viewer/issues/621))

## [0.19.3] - 07-09-2026

### Changed

- build(deps): bump golang.org/x/image from 0.43.0 to 0.44.0 ([#589](https://github.com/djryanj/media-viewer/pull/589))
- build(deps): bump actions/checkout from 6.0.3 to 7.0.0 ([#590](https://github.com/djryanj/media-viewer/pull/590))
- build(deps): bump renovatebot/github-action from 46.1.16 to 46.1.18 ([#593](https://github.com/djryanj/media-viewer/pull/593))
- chore(deps): update dependency eslint to v10 ([#595](https://github.com/djryanj/media-viewer/pull/595))
- chore(deps): update dependency globals to v17 ([#596](https://github.com/djryanj/media-viewer/pull/596))
- chore(deps): update dependency prettier-plugin-svelte to v4 ([#597](https://github.com/djryanj/media-viewer/pull/597))
- chore(deps): update vite to v8, @sveltejs/vite-plugin-svelte to v7, and svelte minimum to v5.46.4 ([#599](https://github.com/djryanj/media-viewer/pull/599))
- chore(deps): update node.js to v24.18.0 ([#586](https://github.com/djryanj/media-viewer/pull/586))
- chore(deps): update all non-major dependencies ([#585](https://github.com/djryanj/media-viewer/pull/585))
- chore(deps): update github actions ([#583](https://github.com/djryanj/media-viewer/pull/583))

### Fixed

- fix(build): convert `manualChunks` in vite.config.ts from object to function form (rolldown/vite 8 breaking change) ([#599](https://github.com/djryanj/media-viewer/pull/599))
- fix(ci): auto-changelog action now correctly targets the unreleased version block (`## [X.Y.Z] - Unreleased` format), creates one when none exists rather than appending to a released version, and no longer fails the workflow when PR comment permissions are denied ([#599](https://github.com/djryanj/media-viewer/pull/599))
- fix(ui): search results are now properly sortable and display the correct number of returned results in the footer. [#157](https://github.com/djryanj/media-viewer/issues/157)
- fix(ui): search suggestions now appear while typing on the search page on mobile, where the header search bar is hidden. [#601](https://github.com/djryanj/media-viewer/issues/601)

## [0.19.2] - 06-18-2026

- fix(ui): there are 2 "s"'s in the version display ([#577](https://github.com/djryanj/media-viewer/issues/577))
- fix(ui): when loading a video that needs transcoding on the server, there was just a long pause rather than some kind of notification that it was loading. ([#578](https://github.com/djryanj/media-viewer/issues/578))

## [0.19.1] - 06-18-2026

- build(deps): bump node from 22-bookworm-slim to 26-bookworm-slim ([#569](https://github.com/djryanj/media-viewer/pull/569))
- chore: clean up old legacy vanilla JS code ([#572](https://github.com/djryanj/media-viewer/issues/572))
- fix(ui): passkey authorization flow will auto-trigger if available ([#570](https://github.com/djryanj/media-viewer/issues/570))
- fix(ui): when exiting the lightbox, the gallery view should be centered on the last item viewed. [#571](https://github.com/djryanj/media-viewer/issues/571)

## [0.19.0] - 06-15-2026

### Changed

- build(deps): bump alpine from 3.23 to 3.24 ([#565](https://github.com/djryanj/media-viewer/pull/565))
- chore(deps): update dependency eslint-plugin-jsdoc to v63 ([#553](https://github.com/djryanj/media-viewer/pull/553))
- build(deps): bump mikepenz/release-changelog-builder-action from 6.2.1 to 6.2.2 ([#550](https://github.com/djryanj/media-viewer/pull/550))
- fix(deps): update go modules ([#551](https://github.com/djryanj/media-viewer/pull/551))
- fix(deps): update all non-major dependencies ([#549](https://github.com/djryanj/media-viewer/pull/549))
- chore(deps): update node.js to v24.16.0 ([#552](https://github.com/djryanj/media-viewer/pull/552))

### Added

- feat(admin): The footer and Settings → System tab now shows live status for indexing, thumbnail generation, and auto-tagging from one unified system status view, including whether each worker is running or idle plus progress details such as throughput, ETA, last-run information, and direct maintenance actions. This work also adds a single `/api/system/status` backend endpoint in place of the removed `/api/stats`, `/api/thumbnails/status`, and `/api/autotagger/status` endpoints. ([#526](https://github.com/djryanj/media-viewer/issues/526))

### Changed

- feat(frontend): Total rewrite of the frontend using SvelteKit (Svelte 5, TypeScript, Vite). Feature-parity with v0.18.2 with improved performance, accessibility, and maintainability.
- build(deps): bump golang.org/x/image from 0.39.0 to 0.40.0 ([#546](https://github.com/djryanj/media-viewer/pull/546))

## Older

Older changelog entries are in [CHANGELOG-1.md](CHANGELOG-1.md) (versions 0.0.0 – 0.18.2).
