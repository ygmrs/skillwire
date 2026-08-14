# Public benchmark review record

Each row records the exact repository revision and the two root-level expectations reviewed for the v0.1 Tier 1 benchmark. Expectations intentionally include supported and unsupported outcomes; unsupported cases are evidence, not exclusions. The manifest is the machine-readable source of truth.

| Repository | Exact commit | Reviewed evidence | Expectations |
|---|---|---|---|
| flask | `22d924701a6ae2e4cd01e9a15bbaf3946094af65` | [pyproject.toml](https://github.com/pallets/flask/blob/22d924701a6ae2e4cd01e9a15bbaf3946094af65/pyproject.toml) | `deps.install` → **resolved** (`uv sync`); `test.all` → **resolved** (`uv run pytest`) |
| fastapi | `95f8322ee1dcda7ceace7b1c4f6c9915b36d748f` | [pyproject.toml](https://github.com/fastapi/fastapi/blob/95f8322ee1dcda7ceace7b1c4f6c9915b36d748f/pyproject.toml) | `deps.install` → **resolved** (`uv sync`); `test.all` → **resolved** (`uv run pytest`) |
| httpx | `26d48e0634e6ee9cdc0533996db289ce4b430177` | [pyproject.toml](https://github.com/encode/httpx/blob/26d48e0634e6ee9cdc0533996db289ce4b430177/pyproject.toml) | `deps.install` → **unsupported**; `test.all` → **resolved** (`pytest`) |
| pydantic | `cf67d4b3193c3fe43ede18612ed62785eee11382` | [pyproject.toml](https://github.com/pydantic/pydantic/blob/cf67d4b3193c3fe43ede18612ed62785eee11382/pyproject.toml) | `deps.install` → **resolved** (`uv sync`); `test.all` → **resolved** (`uv run pytest`) |
| requests | `6e83187b8feb273ed4c6cdab5efd8d54901dfab3` | [pyproject.toml](https://github.com/psf/requests/blob/6e83187b8feb273ed4c6cdab5efd8d54901dfab3/pyproject.toml) | `deps.install` → **unsupported**; `test.all` → **resolved** (`pytest`) |
| django | `fe0a859f537d4238cf49fca39073513206f83122` | [pyproject.toml](https://github.com/django/django/blob/fe0a859f537d4238cf49fca39073513206f83122/pyproject.toml) | `deps.install` → **unsupported**; `test.all` → **unsupported** |
| pytest | `cf470ec0bf7eb89cd97dd56df4859eae5db46447` | [pyproject.toml](https://github.com/pytest-dev/pytest/blob/cf470ec0bf7eb89cd97dd56df4859eae5db46447/pyproject.toml) | `deps.install` → **unsupported**; `test.all` → **resolved** (`pytest`) |
| black | `87928e6d6761a4a6d22250e1fee5601b3998086e` | [pyproject.toml](https://github.com/psf/black/blob/87928e6d6761a4a6d22250e1fee5601b3998086e/pyproject.toml) | `deps.install` → **unsupported**; `test.all` → **resolved** (`pytest`) |
| typer | `fe2aa0e2f9c853de378e60ca24ec3b256144decf` | [pyproject.toml](https://github.com/fastapi/typer/blob/fe2aa0e2f9c853de378e60ca24ec3b256144decf/pyproject.toml) | `deps.install` → **resolved** (`uv sync`); `test.all` → **resolved** (`uv run pytest`) |
| rich | `6ac483cbea39cab124dfd3483bba70ffafb71050` | [pyproject.toml](https://github.com/Textualize/rich/blob/6ac483cbea39cab124dfd3483bba70ffafb71050/pyproject.toml) | `deps.install` → **resolved** (`poetry install`); `test.all` → **resolved** (`poetry run pytest`) |
| vite | `421615865dad3ed39137d17281814fc78a41246c` | [package.json](https://github.com/vitejs/vite/blob/421615865dad3ed39137d17281814fc78a41246c/package.json) | `deps.install` → **resolved** (`pnpm install`); `test.all` → **resolved** (`pnpm test`) |
| vitest | `db616d227b6e0cb07a94f5d1bba262ee95db7e46` | [package.json](https://github.com/vitest-dev/vitest/blob/db616d227b6e0cb07a94f5d1bba262ee95db7e46/package.json) | `deps.install` → **resolved** (`pnpm install`); `test.all` → **resolved** (`pnpm test`) |
| eslint | `c049dc3c4294da7afe3d920a1a5fdeba388f4983` | [package.json](https://github.com/eslint/eslint/blob/c049dc3c4294da7afe3d920a1a5fdeba388f4983/package.json) | `deps.install` → **resolved** (`npm install`); `test.all` → **resolved** (`npm test`) |
| typescript | `5be33469d551655d878876faa9e30aa3b49f8ee9` | [package.json](https://github.com/microsoft/TypeScript/blob/5be33469d551655d878876faa9e30aa3b49f8ee9/package.json) | `deps.install` → **resolved** (`npm install`); `test.all` → **resolved** (`npm test`) |
| prettier | `8f0c95057cc91d5836409466cd9d9af3bb901e84` | [package.json](https://github.com/prettier/prettier/blob/8f0c95057cc91d5836409466cd9d9af3bb901e84/package.json) | `deps.install` → **unsupported**; `test.all` → **unsupported** |
| pnpm | `8adb97ed05fe0c1a3863c3ef26d2df42115bdbc0` | [package.json](https://github.com/pnpm/pnpm/blob/8adb97ed05fe0c1a3863c3ef26d2df42115bdbc0/package.json) | `deps.install` → **resolved** (`pnpm install`); `lint` → **resolved** (`pnpm lint`) |
| nextjs | `c91fd53e712bad0eb19ab6ee21d0e228bd40eeec` | [package.json](https://github.com/vercel/next.js/blob/c91fd53e712bad0eb19ab6ee21d0e228bd40eeec/package.json) | `deps.install` → **resolved** (`pnpm install`); `test.all` → **resolved** (`pnpm test`) |
| zod | `d05f026e9e6eae0e1e6c2efbf11c89007ca40494` | [package.json](https://github.com/colinhacks/zod/blob/d05f026e9e6eae0e1e6c2efbf11c89007ca40494/package.json) | `deps.install` → **resolved** (`pnpm install`); `test.all` → **resolved** (`pnpm test`) |
| nestjs | `03587a112ebbbb53a6bc3875afb5a9205aa5a5f1` | [package.json](https://github.com/nestjs/nest/blob/03587a112ebbbb53a6bc3875afb5a9205aa5a5f1/package.json) | `deps.install` → **resolved** (`npm install`); `test.all` → **resolved** (`npm test`) |
| trpc | `2713275631db358f17f2fec71a7f7e04b3db4add` | [package.json](https://github.com/trpc/trpc/blob/2713275631db358f17f2fec71a7f7e04b3db4add/package.json) | `deps.install` → **resolved** (`pnpm install`); `test.all` → **resolved** (`pnpm test`) |

## Review rules

- Root project/component identity is reviewed against the exact pinned manifest, not the repository default branch at a later date.
- Commands are compared as executable/argument vectors, not shell strings.
- An omitted command means the reviewed expectation concerns status only (for example `unsupported`).
- Package managers outside the v0.1 support contract (notably Yarn/Bun) are expected to remain `unsupported`, not silently translated to npm.
- Benchmark failures remain visible in raw result artifacts; repositories are not removed after the fact to improve metrics.
