# ENB Licensing

The default license for this repository and the ENB Head code is
MIT + NO CLAUDE License (MITNC-1.0), as stated in the root `LICENSE` file.

## Exceptions and third-party components

These components are distributed separately or retain their own upstream
license terms:

| Component | Location or repository | License boundary |
| --- | --- | --- |
| ENB Head | `head/backend/`, `head/frontend/` | MITNC-1.0 under the explicit ENB Head authorization |
| ENB-authored deployment, docs and theme material | `deploy/`, `docs/`, `scripts/`, `enb-theme/` | MITNC-1.0 |
| Standalone ENB Node | [EasyNetworkBuilder-Node](https://github.com/NodokaQwQ/EasyNetworkBuilder-Node) | GPLv3; distributed separately |
| sing-box | Node repository and Node distributions | GPLv3-or-later, as applicable to upstream code |
| Xray-core | Node repository and Node distributions | MPL-2.0, as applicable to upstream code |
| EasyTier and other dependencies | Their respective source/distribution notices | Their own licenses |

MITNC-1.0 applies to the Head source under the explicit authorization for the
current ENB Head codebase. It does not relicense code that is only present in a
separately distributed dependency or the standalone Node repository.
