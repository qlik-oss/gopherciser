# JSON schema for scripts

A gopherciser binary can print a JSON schema of its own registered actions, schedulers and config sections. Editors use it for completion, hover docs and validation in scripts. The schema is built from the binary that runs the command, so a binary with extra actions or schedulers outputs those too.

## Getting the schema

There are 3 ways to get the schema file:

1. **Release zip:** `gopherciser.schema.json` is included next to the binary.
2. **Any binary:** run `gopherciser script schema -o gopherciser.schema.json`. Without `-o` it prints to stdout.
3. **From the repo:** run `make schema` to write `build/gopherciser.schema.json` using the binary built for the current OS. Run `make quickbuild` or `make build` first. `make build` also runs `make schema` automatically.

Regenerate the schema after updating gopherciser.

## Linking a script to the schema

Scripts created with `gopherciser script template` start with:

```json
"$schema": "./gopherciser.schema.json"
```

This works when the schema file is in the same folder as the script. For a script elsewhere, change the path or add the line to an existing script.

## What it gives

- Completion and hover docs for the config sections and their settings.
- Action names in `scenario`, including nested action lists such as in `iterated`. Action names are matched in any casing, and unknown names are flagged as `Unknown action`.
- The settings of the chosen action, and of the chosen scheduler and `loginSettings` type.
- Allowed values for settings with a fixed set of values.
- Snippets that insert a complete block with default values:
  - an action with `label` and `settings`, in `scenario` and nested action lists
  - a scheduler or `loginSettings` per type
  - `settings`, `connectionSettings` and `hooks`

Snippets are offered where a value starts: after `"scenario": [`, after `},` between actions, or after a section name such as `"scheduler": `. They are not offered inside an existing `{}`, so trigger completion before typing the brace if the editor auto-closes it.

Unknown keys are not flagged, and settings with custom parsing (e.g. durations such as `"10s"`) show docs but are not type checked. Use `gopherciser script validate` for full validation.

## VSCode

VSCode's built-in JSON support reads the `$schema` line, so no extension or setup is needed.

_Alternatively_ map the schema to scripts in `.vscode/settings.json`:

```json
{
  "json.schemas": [
    {
      "fileMatch": ["/scripts/*.json"],
      "url": "./gopherciser.schema.json"
    }
  ]
}
```

Press Ctrl+Space to trigger completion. After regenerating the schema, run "Developer: Reload Window".

## Neovim

Neovim uses the same JSON language server as VSCode, so completion, snippets, hover docs and validation work the same way.

### Prerequisites

- Neovim 0.11 or later.
- Node.js.
- The JSON language server: `npm i -g vscode-langservers-extracted`, which provides `vscode-json-language-server`. With mason.nvim, `:MasonInstall json-lsp` installs it instead.
- The [nvim-lspconfig](https://github.com/neovim/nvim-lspconfig) plugin, which provides the default `jsonls` setup.
- A completion plugin that supports LSP snippets, e.g. [nvim-cmp](https://github.com/hrsh7th/nvim-cmp) with [cmp-nvim-lsp](https://github.com/hrsh7th/cmp-nvim-lsp) and a snippet engine such as [LuaSnip](https://github.com/L3MON4D3/LuaSnip). The language server only returns completions when the client reports snippet support.

### Config

With [lazy.nvim](https://github.com/folke/lazy.nvim) and nvim-cmp, add `lua/plugins/lsp.lua` to the Neovim config folder (`~/.config/nvim` on Linux and macOS, `%LOCALAPPDATA%\nvim` on Windows):

```lua
return {
	"neovim/nvim-lspconfig",
	dependencies = { "hrsh7th/cmp-nvim-lsp" },
	config = function()
		vim.lsp.config("jsonls", {
			capabilities = require("cmp_nvim_lsp").default_capabilities(),
			settings = { json = { validate = { enable = true } } },
		})
		vim.lsp.enable("jsonls")
	end,
}
```

If jsonls is already set up elsewhere in the config, only add the `capabilities` and `settings` to that setup. With blink.cmp, use `require("blink.cmp").get_lsp_capabilities()` as `capabilities`.

No schema mapping is needed, the server reads the `$schema` line in each script. Open a script and run `:checkhealth vim.lsp` to check that `jsonls` is attached. Errors show as diagnostics and `K` shows hover docs. After regenerating the schema, run `:LspRestart` or restart Neovim.
