# VSCode snippets for gopherciser development in VSCode

In this folder there is a file called `gopherciser.code-snippets` containing snippets which can be used with VSCode.

### Installing the the snippets

Snippets can be "installed" 2 diffrent ways

1. On *nix systems it's recommended to create a symbolic link instead of copying the file to have it automatically be kept up to date. In the main repo folder create the symbolic link with the command `ln -s ../docs/vscode/gopherciser.code-snippets .vscode/gopherciser.code-snippets`.
2. Copy the file `gopherciser.code-snippets` from the `./docs/vscode` folder into the folder `.vscode` in the repo. This works on any OS, but snippet will not automatically be kept up to date and would need to be re-copied when there's an update.


### Using the template

Start writing the name of the snippet and press enter.

#### Action snippet

`action` snippet is a helper to automatically get a skeleton when creating new actions. This should be used the following way:

1. Create an empty file in package folder for the action, e.g. `scenario` folder, with the name of the new action, e.g. `dummy.go` for the action `dummy`.
2. Start writing `action` and press enter.
3. Change the action struct name if necessary.
4. Press *tab* to change package name (if needed)
5. Press *tab*  to change description
6. Press *tab*  to modify parameters

## JSON schema for scripts

A gopherciser binary can print a JSON schema of its own registered actions, schedulers and config sections. VSCode's built-in JSON support uses it for completion, hover docs and validation in scripts. The schema is built from the binary that runs the command, so a binary with extra actions or schedulers outputs those too.

### Getting the schema

There are 3 ways to get the schema file:

1. **Release zip:** `gopherciser.schema.json` is included next to the binary.
2. **Any binary:** run `gopherciser script schema -o gopherciser.schema.json`. Without `-o` it prints to stdout.
3. **From the repo:** run `make schema` to write `build/gopherciser.schema.json` using the binary built for the current OS. Run `make quickbuild` or `make build` first. `make build` also runs `make schema` automatically.

### Using the schema

Scripts created with `gopherciser script template` start with:

```json
"$schema": "./gopherciser.schema.json"
```

This works when the schema file is in the same folder as the script. For a script elsewhere, change the path or add the line to an existing script.

Alternatively map the schema to scripts in `.vscode/settings.json`:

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

Regenerate the schema after updating gopherciser, then run "Developer: Reload Window" in VSCode.

### What it gives

- Completion and hover docs for the config sections and their settings.
- Action names in `scenario`, including nested action lists such as in `iterated`. Action names are suggested but any casing is accepted.
- The settings of the chosen action, and of the chosen scheduler and `loginSettings` type.
- Allowed values for settings with a fixed set of values.
- Snippets that insert a complete block with default values:
  - an action with `label` and `settings`, in `scenario` and nested action lists
  - a scheduler or `loginSettings` per type
  - `settings`, `connectionSettings` and `hooks`

Snippets are offered where a value starts: after `"scenario": [`, after `},` between actions, or after a section name such as `"scheduler": `. They are not offered inside an existing `{}`, and VSCode auto-closes `{`, so trigger completion (Ctrl+Space) before typing the brace.

Unknown keys are not flagged, and settings with custom parsing (e.g. durations such as `"10s"`) show docs but are not type checked. Use `gopherciser script validate` for full validation.
