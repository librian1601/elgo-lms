# Third-party notices

`elgo-lms` is licensed under the [GNU AGPL-3.0](LICENSE). The released program also contains the work of others, listed here with its licenses. All of them may be combined with the AGPL-3.0.

## Files in this repository

| Component | Where | License |
| :--- | :--- | :--- |
| H5P core (`h5p-php-library`, tag `moodle-1.28.2`), © Joubel AS | [`backend/internal/modules/h5p/player/core/`](backend/internal/modules/h5p/player/) | GPL-3.0, [text](backend/internal/modules/h5p/player/core/LICENSE.txt). Section 13 of the GPL-3.0 and of the AGPL-3.0 allows the combination |
| jQuery 3.5.1, © JS Foundation and other contributors | `core/js/jquery.js` in the same folder | MIT |
| Inter, © The Inter Project Authors | `core/fonts/inter/` in the same folder | SIL OFL 1.1, [text](backend/internal/modules/h5p/player/core/fonts/inter/LICENSE.txt) |
| Open Sans, © The Open Sans Project Authors | `core/fonts/open-sans/` in the same folder | SIL OFL 1.1, [text](backend/internal/modules/h5p/player/core/fonts/open-sans/OFL.txt) |

The H5P files are unmodified. H5P content that users upload has its own licenses.

## Fonts

- **PDF files** (certificates and exam reports) embed the Go fonts, © Bigelow & Holmes Inc., from `golang.org/x/image/font/gofont`, under the BSD 3-Clause license of the Go project.
- **The web interface** names Newsreader, Source Sans 3 and IBM Plex Mono, and the fonts of the other theme presets, all under the SIL OFL 1.1. Browsers load them from Google Fonts; they are not part of the program, and system fonts take their place where Google Fonts cannot be reached.

## Go modules in the program

| License | Modules |
| :--- | :--- |
| MIT | `chi`, `chi/cors`, `pgx`, `pgpassfile`, `pgservicefile`, `puddle`, `goose`, `interpolate`, `go-ldap`, `asn1-ber`, `go-ntlmssp`, `golang-jwt`, `godotenv`, `go-pdf/fpdf`, `go-qrcode`, `go-deepcopy`, `go-jsonmerge`, `douceur`, `xxhash`, `go.uber.org/atomic`, `go.uber.org/multierr` |
| Apache-2.0 | `aws-sdk-go-v2`, `smithy-go`, `oapi-codegen/runtime`, `oapi-codegen/nullable`, `mscfb`, `msoleps`, `go.yaml.in/yaml/v3` (also MIT) |
| BSD-3-Clause | The Go standard library, `golang.org/x/*`, `google/uuid`, `bluemonday`, `gorilla/css`, `excelize`, `efp`, `nfp` |
| BSD-2-Clause | `go-redis` |
| ISC | `coder/websocket` |

Versions are in [`backend/go.mod`](backend/go.mod).

## npm packages in the web interface

| License | Packages |
| :--- | :--- |
| MIT | `react`, `react-dom`, `react-router`, `@tanstack/react-query`, `zustand`, `@dnd-kit/*`, `@tiptap/*`, `prosemirror-*`, `@floating-ui/*`, `linkifyjs`, `marked` and small helpers |
| MPL-2.0 or Apache-2.0 | `dompurify` |
| ISC | `lucide-react` |
| 0BSD | `tslib` |

Versions are in [`frontend/package-lock.json`](frontend/package-lock.json).
