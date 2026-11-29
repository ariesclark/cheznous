# cheznous

cheznous is a fork of [chezmoi](https://github.com/twpayne/chezmoi). It is chezmoi with the changes below, rebased onto each chezmoi release. Everything else, including the source directory, the config file and the `.chezmoi*` files, works as the [chezmoi documentation](https://www.chezmoi.io/) describes.

## Install

On Linux and macOS:

```sh
sh -c "$(curl -fsLS https://raw.githubusercontent.com/ariesclark/cheznous/master/assets/scripts/install.sh)"
```

On Windows:

```powershell
iex "&{$(irm 'https://raw.githubusercontent.com/ariesclark/cheznous/master/assets/scripts/install.ps1')}"
```

Each release installs the same program under two names, `cheznous` and `chezmoi`. Help and completions use the name you run. `cheznous upgrade` installs the latest [release of this fork](https://github.com/ariesclark/cheznous/releases) and updates both names.

## Versions

A release is tagged `v<chezmoi version>-cheznous.<n>`, such as `v2.74.1-cheznous.1`: the `n`th cheznous release on top of chezmoi 2.74.1. A source directory whose `.chezmoiversion` asks for chezmoi 2.74.1 accepts it.

## Groups

A directory whose name is a Go template pipeline in parentheses is a group. Its contents apply to its parent directory when the pipeline is true, and are skipped when it is false. The group's name is not part of the target path:

```text
~/.local/share/chezmoi/
├── .gitconfig.tmpl                        → ~/.gitconfig
├── (eq .chezmoi.os `windows`)/
│   ├── .wslconfig                         → ~/.wslconfig, on Windows only
│   └── AppData/…                          → ~/AppData/…, on Windows only
└── (ne .chezmoi.os `windows`)/
    └── .bashrc                            → ~/.bashrc, everywhere but Windows
```

* The pipeline uses the same functions and data as any other template. It must print `true` or `false`; anything else is an error. Windows does not allow `"`, `/` or `\` in a file name, so write strings with backticks, as in `` `windows` ``.
* A group can be at any depth, such as `.config/(.work)/`. A group inside another group applies only when both are true.
* Two groups that are both true cannot give the same target, just as two entries in one directory cannot. Directories with the same name and attributes merge.
* `.chezmoiignore`, `.chezmoiremove`, `.chezmoiscripts`, `.chezmoitemplates` and `.chezmoiexternal` files in a group apply only when the group is true. `.chezmoidata` is not allowed in a group, so that every condition sees the same data.
* A group's condition sees the config data, the `.chezmoidata` next to it and above it, and chezmoi's own data such as `.chezmoi.os`. For anything a pipeline cannot express, compute a value in the config template and test it, as in `(.work)`.
* `edit`, `re-add`, `chattr` and `forget` keep a file in its group. `add` puts a new file outside any group, unless its parent directory is only in groups, where it joins the parent's group. ``add --group '(eq .chezmoi.os `linux`)'`` puts targets into that group instead, or moves them there, creating the group's directories; the group's condition must be true.
* A file with a name in parentheses is an ordinary file. For a directory whose target name is in parentheses, use the `literal_` prefix, as in `literal_(name)`.

## The `~` directory

A source directory with a `~` directory at its top describes a whole machine: `~` holds the home directory, and everything else is relative to the destination directory, such as `/`:

```text
~/.local/share/chezmoi/
├── .chezmoidata.yaml                      → read by every apply
├── ~/
│   ├── .bashrc                            → ~/.bashrc
│   └── (eq .chezmoi.os `windows`)/…       → groups work inside ~ as anywhere
└── (eq .chezmoi.os `linux`)/
    └── etc/wsl.conf                       → /etc/wsl.conf
```

* An apply to the home directory, the default, writes only `~`. It still reads the `.chezmoidata`, `.chezmoitemplates` and `.chezmoiversion` outside `~`.
* An apply to a directory that contains the home directory, such as `sudo cheznous --destination / apply`, writes both. The home directory is wherever `$HOME` is in it, so run it with your `HOME`, as `sudo env HOME=$HOME cheznous --destination / apply` does. Any other destination is an error.
* Run as root, it gives the home directory's owner everything it writes in the home directory, and runs the scripts from `~` as them, with their `HOME`, `USER` and `LOGNAME`. The other scripts run as root, with root's. Root writes in a directory that another user can change, so do this only on a machine where that user is you.
* `.chezmoiignore`, `.chezmoiremove`, `.chezmoiscripts` and `.chezmoiexternal` in `~` are for the home directory, and outside it for the rest.
* `~` must be at the top of the source directory, not inside a group.
* `add` puts a new file from the home directory into `~`, and any other new file outside it.
* A source directory without a `~` directory works as before.

## Source names

A source name that begins with a dot is the target's name, so `.bashrc` in the source directory is `~/.bashrc`. `dot_bashrc` still works and means the same.

* Prefixes still come first, as in `private_.ssh` or `encrypted_.netrc.age`.
* These names are not targets: `.chezmoi*` and `.cheznous*`, the special files; `.git`; `.keep`, which `add` makes to keep an empty directory in git; and `.#*`, emacs's lock files. A target with one of these names keeps the `dot_` prefix, as in `dot_keep`.
* Any other name that begins with a dot is a target, such as a `.gitignore` for the source repository itself, or an editor's swap file. List it in `.chezmoiignore`, or keep it out of the source directory with `.chezmoiroot`.
* `add`, `chattr` and `import` write the target's name. `add` and `re-add` keep an existing `dot_` name when they change nothing else about it.
* `.bashrc` and `dot_bashrc` in one directory are an inconsistent state, as with any two sources of one target.
* A target named `.tmpl` or `.literal` needs the `.literal` suffix, as in `.tmpl.literal`, like any target name that ends in one of those suffixes.

## `.cheznousattributes`

A `.cheznousattributes` file sets the `readonly`, `private`, `executable` and `empty` attributes of targets, so that their source names need no prefix for them. Each line is a pattern and the attributes it sets, or unsets with `-`:

```text
# ~/.local/share/chezmoi/~/.cheznousattributes
**                   readonly
.ssh/                private     # the directory
.ssh/**              private
.local/bin/*         executable
.config/app/state    -readonly   # a file the app writes
```

* Patterns match target paths, relative to the file's directory, using [`doublestar.Match`](https://pkg.go.dev/github.com/bmatcuk/doublestar/v4#Match) like `.chezmoiignore`. So `*` matches only at the top, and `**/*.sh` matches at any depth. `#` starts a comment.
* A pattern with whitespace or `#` in it goes in double quotes, as in `"AppData/Roaming/GitHub CLI/config.yml" -readonly`. Like [`.gitattributes`](https://git-scm.com/docs/gitattributes), it uses backslash escapes, here those of a [Go string](https://go.dev/ref/spec#String_literals), such as `\"` and `\\`.
* A file applies to the files in its directory and below it. When several lines decide the same attribute, the last one wins, and a file in a deeper directory comes after the ones above it, as with [`.gitattributes`](https://git-scm.com/docs/gitattributes).
* A prefix in a file's name always wins, so `-readonly` cannot make a `readonly_` file writable; remove the prefix instead.
* A file in a group applies only to the group's files, and a file outside `~` does not apply inside it.
* A pattern that ends in `/` matches only directories, as in `.gitignore`. Any other pattern matches only files, as in `.gitattributes`, so `**` does not make directories read-only.
* The attributes apply where their prefix could: `readonly`, `private` and `executable` to files, `create_` files and `modify_` scripts; `empty` to files and `create_` files; and `readonly` and `private` to directories. They do not apply to scripts, symlinks or externals.
* `add` and `re-add` leave out a prefix that an attributes file sets, and drop it from a file or directory that already has it. `chattr` cannot remove an attribute that an attributes file sets, and says which line sets it.
* `.cheznousattributes` is a template, with or without `.tmpl`, like `.chezmoiignore`.
