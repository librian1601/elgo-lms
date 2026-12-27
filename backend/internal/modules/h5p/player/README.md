# H5P player

An `.h5p` file does not contain the script that runs it. This folder does, so
that H5P activities work without a content delivery network or any other host.

## `core/`: the H5P core

Unmodified files of [h5p-php-library](https://github.com/h5p/h5p-php-library),
tag `moodle-1.28.2`, commit `1edc95dc65581be53fe83f772fb2767249876fb0`.

- H5P core, © Joubel AS: GPL-3.0, see `core/LICENSE.txt`. Version 3 of the GPL
  may be combined with the AGPL-3.0 of this repository (section 13 of either).
- jQuery 3.5.1, © JS Foundation and other contributors: MIT.
- Inter and Open Sans: SIL Open Font License 1.1, see `core/fonts/*/`.

Only what shows content is here, not the editor, the hub or the administration
pages. To update, copy the same files from a newer tag, compare the lists in
`../player.go` with `H5PCore::$scripts` and `H5PCore::$styles`, and run the
tests: they check that every file is there and every text is translated.

Do not edit these files. What this application needs differently belongs in
`bridge.js` or in the `H5PIntegration` object made by `../player.go`.

## The rest

- `bridge.js` runs before the core. It provides what the sandbox takes away, and
  passes xAPI statements on to the application.
- `texts.json` has the texts of the core in English and Indonesian.
