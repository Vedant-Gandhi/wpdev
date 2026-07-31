
# wpdev

A small CLI that wraps `ddev` so general WordPress dev feels like using VIP CLI, minus the "only works if you're on VIP" part.

## The itch this scratches

- LocalWP has a nice UI but it's UI-only — nothing to script, nothing you can put in version control. 
- VIP CLI is the opposite: great scriptable interface, but it only makes sense on VIP projects. This tool tries to grab the good half of both — VIP CLI's ergonomics, running on plain DDEV underneath, so it works for any WordPress project.

## What you need first

- Go 1.26+ (only if you're building from source)
- [DDEV](https://ddev.com/get-started/) installed
- Docker running (or Colima / OrbStack, whatever you're using)

## Installing

```
git clone <this-repo>
cd wpdev
go mod download
chmod +x install.sh
./install.sh
```

That builds the binary and drops it in `/usr/local/bin/wpdev`, plus installs a man page so `man wpdev` works too.

## Using it

```
wpdev help
```

**Sites:**

```
wpdev site create <slug> [--php V] [--wp V] [--db TYPE:V] [--webserver TYPE] [-y]
wpdev site list
wpdev site start <slug>
wpdev site stop <slug>
wpdev site delete <slug> [--force]
wpdev site ssh <slug>                  # drop into the container
wpdev site exec <slug> -- <command>    # run one command in there
wpdev site wp <slug> -- <wp-cli args>  # wp-cli, from outside the container
```

Skip any flag and it'll just ask you interactively. Throw `-y` on `create` if you want it to stop asking questions and use sane defaults.

**Services:**

```
wpdev service add <slug> [--service redis|elasticsearch]
wpdev service remove <slug> [--service redis|elasticsearch]
```

**Versions:**

```
wpdev versions
```

Pulls current PHP versions from DDEV itself and current WordPress versions from wordpress.org, caches them locally for a day so it's not hitting the network every time.

## Where things live

- `~/wpdev-sites/` — every site you create, one folder each, each a real DDEV project
- `~/.wpdev/cache/` — the version lists mentioned above

## Getting rid of it

```
./uninstall.sh
```

## More detail

```
man wpdev
```
