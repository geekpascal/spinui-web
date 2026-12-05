# Vendored front-end libraries for the plan page

The plan page is served from the binary, so it works offline and makes no
requests outside localhost except for the web fonts a plan names.

| File | Library | Version | License | Source |
|---|---|---|---|---|
| `mermaid.min.js` | Mermaid | 12.4.1 | MIT | https://cdn.jsdelivr.net/npm/mermaid@12.4.1/dist/mermaid.min.js |

`mermaid.min.js` is byte for byte the published build. Its SHA-512 matches
cdnjs's SRI for the same version:
`sha512-emFFPYePijlf582lkUxroFFhHkTnsz9HvemlDA4i1TS2G+LX12HVNMoCOnEP2x/Quu8rtcXXKNOnFLWoyI2Uyw==`
(https://api.cdnjs.com/libraries/mermaid/12.4.1?fields=sri).

To update it, download the new `dist/mermaid.min.js`, check it against
`https://api.cdnjs.com/libraries/mermaid/<version>?fields=sri`, and change
the version here.
