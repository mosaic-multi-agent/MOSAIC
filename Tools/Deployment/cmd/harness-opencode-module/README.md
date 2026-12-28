# OpenCode External Harness Module

`harness-opencode-module` is the reference implementation of the [external module protocol](../../docs/external-protocol.md). It offers the OpenCode harness as an external module with the id `opencode-external`. It is built from the same source as the built-in OpenCode harness, so both deploy the same content. Use it to check that external modules work on your machine, or as an example for your own.

> To write your own module, start with the
> [ownership rule](../../docs/external-protocol.md#ownership-the-module-supplies-everything-harness-specific):
> the module supplies everything harness-specific and decides where it comes from.

The steps below use PowerShell on Windows.

## 1. Build

```powershell
cd C:\path\to\MOSAIC\Tools\Deployment
go build -o harness-exec.exe .\cmd\harness-opencode-module
```

## 2. Install

The module needs its own folder with the executable in it. The folder name is up to you; the file name is not: only `harness-exec.exe` and `harness-exec.bat` are recognised on Windows, `harness-exec` elsewhere.

```powershell
New-Item -ItemType Directory -Force "C:\path\to\MOSAIC\MosaicDeploy\harnesses\opencode-external"
Move-Item harness-exec.exe "C:\path\to\MOSAIC\MosaicDeploy\harnesses\opencode-external\"
```

The harness description is built into the module. It reads the injections from `HarnessInjections.md` and `HarnessInjectionsOrchestrator.md` in its own folder, so copy both there, for example from the catalog:

```powershell
Copy-Item "C:\path\to\MOSAIC\Catalog\HarnessInjections\OpenCode\HarnessInjections*.md" `
  "C:\path\to\MOSAIC\MosaicDeploy\harnesses\opencode-external\"
```

`MosaicDeploy/` is git-ignored, so repeat this step after a fresh clone.

## 3. Allow external modules

Pass `--allow-external` for a single run, or set this in `MosaicDeploy\config\tool-config.yaml`:

```yaml
allow_external_modules: true
```

## 4. Try it

```powershell
mosaic-deploy.exe deploy `
  --harness opencode-external `
  --workspace "C:\scratch\workspace" `
  --mosaic-root "C:\path\to\MOSAIC" `
  --allow-external --dry-run --auto-confirm --output json
```

`"Tier": "external"` and `"Usable": true` in the `Harness` section of the output confirm that the module is in use.

## Differences from the built-in OpenCode in `transform`

Deploy ties two behaviours of `transform` to the built-in ids `opencode` and `opencode-v2`, so `opencode-external` does not get them:

- **MCP tool names, OpenCode as source.** With the built-in, MOSAIC reads the MCP servers declared in OpenCode's configuration to split ambiguous tool names. With `opencode-external` it asks you which server is meant, and leaves the tool unmapped when you skip the question.
- **Moving to or from OpenCode V2.** Between `opencode` and `opencode-v2`, the files are replaced in place and old plugins are removed. Between `opencode-external` and either of them, `transform` works as between any two harnesses.

## Troubleshooting

| Problem | Check |
|---------|-------|
| The module is not listed | The folder is directly under `MosaicDeploy\harnesses\` of the MOSAIC root in use, and the executable has the exact name |
| It is listed as not allowed | Step 3 |
| It is listed as unavailable | The reason shown next to it comes from the module |
| `harness not found` | `--harness` takes the id `opencode-external`, not the folder name or a path. The error lists modules that are unavailable |
