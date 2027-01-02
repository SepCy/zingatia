# Work on the VS Code extension

## Test

```sh
sh integrations/vscode/test.sh
```

The script runs in the `node:22-alpine` Docker image, and the host needs no Node. The first run downloads the
three development packages of `package-lock.json`. The tests use a false `zing` program and a false page.

## Try it

After `test.sh`, the folder `out/` has the program. Start VS Code with it:

```sh
code --extensionDevelopmentPath="$PWD/integrations/vscode"
```

## Make the install file

```sh
sh integrations/vscode/package.sh
```

The file is then in `integrations/vscode/dist/`. The `release` workflow runs this script for each tag, and adds
the file to the release. The version in `package.json` must be the version of the tag.

`package.sh` runs the tests, then writes the file with `tools/vsix.ts`. It uses no network and no package. The same
source always gives the same file. See [Zingatia in VS Code](../../docs/vscode.md) for the use of the extension.
