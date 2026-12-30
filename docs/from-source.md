# Run Zingatia from the source code

This needs Docker with Compose, git and make. Go runs in a container, so you do not install it.

```sh
git clone https://github.com/sepcy/zingatia.git
cd zingatia
cp .env.example .env   # add the tokens of the sources that you use
make zing ARGS=sync    # poll one time
make zing              # show the list
make up                # poll in the background
```

`make` alone lists every target. The data stays in `.data/`. Git ignores `.env` and `.data/`.

## Use zing without make

```sh
make install                             # build .bin/zing for this computer
mkdir -p ~/.local/bin
ln -s "$PWD/bin/zing" ~/.local/bin/zing  # ~/.local/bin must be in your PATH
zing count
```

`bin/zing` uses the `.env` file and the database `.data/zingatia.db` of the checkout, like `make zing`.
Set `ZINGATIA_DB` to use a different database. After you change the Go code, run `make install` again.
`zing` tells you when the program is older than the code.

Use the link or the installed program, not both: they have the same name.

## Where the settings are

| Program | Settings | Data |
| --- | --- | --- |
| `make zing`, `make up`, `bin/zing` | `.env` in the checkout | `.data/` in the checkout |
| An installed `zing` or `zingd` | `~/.config/zingatia/env` | `~/.local/share/zingatia` |

Both settings files have the format of `.env.example`. An installed program obeys `XDG_CONFIG_HOME`
and `XDG_DATA_HOME`. A variable in the environment wins over the file.

## Desktop notifications from a checkout

Do the steps in "Use zing without make" first. Then start `zing watch` with your desktop session:

```sh
mkdir -p ~/.config/systemd/user
ln -s "$PWD/integrations/systemd/zing-watch.service" ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now zing-watch
journalctl --user -u zing-watch -f   # read the log
```

After `make install`, run `systemctl --user restart zing-watch` to use the new program.
