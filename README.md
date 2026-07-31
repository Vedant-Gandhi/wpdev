# wpdev

A small CLI that wraps `ddev` so general WordPress dev feels like using VIP CLI, minus the "only works if you're on VIP" part.

## Why the need

- LocalWP has a nice UI but it's UI-only — nothing to script, nothing you can put in version control.
- VIP CLI is the opposite: great scriptable interface, but it only makes sense on VIP projects. This tool tries to grab the good half of both — VIP CLI's ergonomics, running on plain DDEV underneath, so it works for any WordPress project.

## Why not just use ddev or Lando
Personally I find it a big hassle and juggle to setup ddev and lando. Moreover it does not have that feel of the VIP CLI. I wanted something that I can just get out of the box and have a very good CLI interface to manage my WordPress sites easily.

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

Every top-level command shows its own subcommand list if you run it with nothing after it, e.g. `wpdev site` or `wpdev versions` on their own just print usage.

**Sites:**

```
wpdev site create <slug> [flags]
wpdev site list
wpdev site start <slug>
wpdev site stop <slug>
wpdev site delete <slug> [--force]
wpdev site ssh <slug>                  # drop into the container
wpdev site exec <slug> -- <command>    # run one command in there
wpdev site wp <slug> -- <wp-cli args>  # wp-cli, from outside the container
wpdev site login <slug> [--user <username>]   # one-time magic login link, no password needed
wpdev site db import <slug> <path-or-url> [--search-replace old,new]
wpdev site db export <slug> [output-path]
```

`create` flags:

```
--title <text>
--php <version>
--wp <version>
--db <type:version>
--webserver <nginx-fpm|apache-fpm>
--admin-user / --admin-email / --admin-password
--elasticsearch / --no-elasticsearch   (default: no)
--redis / --no-redis                   (default: no)
--phpmyadmin / --no-phpmyadmin         (default: yes)
--xdebug / --no-xdebug                 (default: yes)
-y / --yes                             (skip all prompts, use defaults)
```

Skip any flag and it'll ask you interactively, in this order: title → PHP → WordPress → database → webserver → Elasticsearch → Redis → phpMyAdmin → XDebug. Throw `-y` on `create` if you want it to stop asking questions and use sane defaults.

`site create` and `site list` both print the site URL, wp-admin URL, admin credentials, and — when enabled — the phpMyAdmin, Redis, and Elasticsearch URLs for that site.

`site login` generates a one-time, passwordless login link (installs `wp-cli/login-command` on first use per project) — the same trick as VIP CLI's login shortcut.

`site db import` accepts either a local file path or an `http(s)://` URL (downloaded automatically). `--search-replace old,new` runs a `wp search-replace --all-tables --precise` right after import — both the search value and the replace value are required, comma-separated.

`site db export` defaults to `<slug>-<timestamp>.sql.gz` in the current directory if you don't give it a path.

**Services:**

```
wpdev service add <slug> [--service redis|elasticsearch]
wpdev service remove <slug> [--service redis|elasticsearch]
```

**Versions:**

```
wpdev versions list
wpdev versions clear-cache
```

`list` pulls current PHP versions from DDEV itself and current WordPress versions from wordpress.org, caching them locally for a day. PHP shows the latest 3 versions of the current major plus the latest 2 of the previous major; WordPress shows the latest 6. `clear-cache` wipes that cache so the next call re-fetches from the network.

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