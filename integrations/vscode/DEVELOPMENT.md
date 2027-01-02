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
