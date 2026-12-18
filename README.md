# wpdev

A small CLI that wraps `ddev` so general WordPress dev feels like using VIP CLI, minus the "it only works if you're  working on VIP project" part.

## Why the need

- I primarily used LocalWP and love the flexibility but it is UI only. There is no CLI for it.
- VIP CLI is the opposite: great scriptable interface, but it only makes sense on VIP projects. It has great ergonomics, utlities and it works like a charm out of the box.

## Why not just use ddev or Lando

Personally I find setting up and managing ddev/Lando same as using a sword to cut a slice of bread. I find it easy if my bread is already sliced and if I need I can always buy a whole loaf. 
Moreover ddev/Lando does not have that ergonomics of the VIP CLI. I want a CLI interface to do my daily tasks for simple projects and the CLI must get out of the way instead of making me spend more of time on configuration unless I need it.

## What you need first

- [DDEV](https://ddev.com/get-started/) installed
- Docker running (or Colima / OrbStack, whatever you're using)
- Go 1.26+ — only if building from source (`install-source.sh`); not needed if you install a prebuilt release (`install.sh`)

## Installing

**From a prebuilt release** (no Go required):

```
curl -fsSL https://raw.githubusercontent.com/Vedant-Gandhi/wpdev/main/install.sh | bash
```

or, from a clone:

```
./install.sh              # installs the latest release
./install.sh --version v1.2.3
```

**From source:**

```
git clone <this-repo>
cd wpdev
go mod download
chmod +x install-source.sh
./install-source.sh
```

Either way you get the binary in `/usr/local/bin/wpdev`, a man page (`man wpdev` works), and shell completion set up automatically for bash and zsh (system-wide if a completions directory exists, otherwise appended to your `~/.bashrc`/`~/.zshrc`).

## Using it

```
wpdev help
```

Every top-level command shows its own subcommand list if you run it with nothing after it, e.g. `wpdev site` or `wpdev versions` on their own just print usage. Missing or unrecognized arguments print usage too, not a red error.

**Sites:**

```
wpdev site create <slug> [flags]
wpdev site list [--json]
wpdev site start <slug>
wpdev site stop <slug>
wpdev site delete <slug> [--force]
wpdev site ssh <slug>                  # drop into the container
wpdev site exec <slug> -- <command>    # run one command in there
wpdev site wp <slug> -- <wp-cli args>  # wp-cli, from outside the container
wpdev site login <slug> [--user <username>]   # one-time magic login link, no password needed
wpdev site db import <slug> <path-or-url> [--search-replace old,new]
wpdev site db export <slug> [output-path]
wpdev site media-proxy set <slug> <url>       # missing uploads 302-redirect here instead of 404ing
wpdev site media-proxy show <slug>
wpdev site media-proxy remove <slug>
wpdev site clone <slug> <new-slug>            # duplicate a site's files, database, and settings
wpdev site update <slug> [--php <v>] [--wp <v>]   # change PHP/WordPress version in place
wpdev site snapshot create <slug> [name]      # DB + uploads snapshot, independent of the site itself
wpdev site snapshot list <slug>
wpdev site snapshot restore <slug> <name>
wpdev site snapshot delete <slug> <name>
wpdev site repair <slug>                      # re-write wpdev's generated mu-plugins if they're missing
```

`create` flags:

```
--title <text>
--php <version>
--wp <version>
--db <type:version>
--webserver <nginx-fpm|apache-fpm>
--admin-user / --admin-email / --admin-password
--media-proxy <url>                    (production domain to redirect missing uploads to; blank = skip)
--elasticsearch / --no-elasticsearch   (default: no)
--redis / --no-redis                   (default: no)
--phpmyadmin / --no-phpmyadmin         (default: yes)
--xdebug / --no-xdebug                 (default: yes)
-y / --yes                             (skip all prompts, use defaults)
```

Skip any flag and it'll ask you interactively, in this order: title → PHP → WordPress → database → webserver → Elasticsearch → Redis → phpMyAdmin → XDebug → media proxy URL. Add `-y` on `create` if you want it to stop asking questions and use sane defaults.

`site create` and `site list` both print the site URL, wp-admin URL, admin credentials, and when enabled: phpMyAdmin, Redis, Elasticsearch URLs, and the media proxy target for that site. `site list --json` prints the same information as a JSON array instead, for scripting.

`site login` generates a one-time, passwordless login link using wpdev's own mu-plugin (`wp-content/mu-plugins/wpdev-magic-login.php`) rather than any wp-cli package — `wp-cli-login-command` turned out unreliable to install in practice (it's not in wp-cli's own package index, so installing by name 404s, and installing by Git URL isn't dependable in every environment either). The replacement only uses core wp-cli commands (`wp user get`, `wp eval`) that ship by default, no package install of any kind. Links expire after 15 minutes or on first use, whichever comes first, and only work on a `*.ddev.site` host — a hard safety gate in case this file ever ends up somewhere it shouldn't (see the note on mu-plugins and `.gitignore` below).

`site db import` accepts either a local file path or an `http(s)://` URL (downloaded automatically). `--search-replace old,new` runs a `wp search-replace --all-tables --precise` right after import — both the search value and the replace value are required, comma-separated.

`site db export` defaults to `<slug>-<timestamp>.sql.gz` in the current directory if you don't give it a path. Relative paths for `import` and `export` are relative to where you run the command.


`site media-proxy` drops a small mu-plugin into the site: any request under `/wp-content/uploads/` that 404s locally gets 302-redirected to the same path on the configured URL instead. Nothing is fetched or cached — real local uploads are never touched, since the check is just "does this file already exist on disk."

Both the media-proxy and magic-login mu-plugins live under `wp-content/mu-plugins/wpdev-*.php` and are local dev tooling, not site source — wpdev adds a `.gitignore` entry for them the first time either gets written, so they won't end up committed if `wp-content` is under its own version control. That also means a fresh `git clone`/checkout of that repo won't have them. `wpdev site repair <slug>` puts them back: it always re-writes the magic-login plugin, and re-writes the media-proxy one too if that site has one configured. (`site login` also re-writes its own plugin automatically the moment it's needed again, so `repair` mainly matters if you want it back without generating a link first.)

`site clone` exports the source's database, copies its files, spins up a new ddev project with the same PHP/DB/webserver/XDebug config (read live from ddev, not cached), imports the database, and rewrites site URLs in it. Admin credentials and add-on choices come along for the ride.

`site update` changes PHP and/or WordPress version on an existing site without recreating it — reads the site's *current* config live from ddev each time rather than trusting anything cached, so it can't drift out of sync with reality.

`site snapshot` is a lightweight save/restore point for a single site's database + `wp-content/uploads`, stored under `~/.wpdev/snapshots/<slug>/<name>/`, independent of the site directory. `restore` asks for confirmation since it overwrites the current database and uploads.

**Services:**

```
wpdev service add <slug> [--service redis|elasticsearch]
wpdev service remove <slug> [--service redis|elasticsearch]
```

**Doctor:**

```
wpdev doctor <slug>
```

Checks a site's health: whether it's running in ddev, reachable over HTTP(S), and whether its HTTPS certificate is actually trusted (mkcert's one-time `mkcert -install` step is easy to skip or forget, and the failure mode is a silent cert warning rather than something obviously broken). Also reports the status of the database, Redis and Elasticsearch (if enabled), and Mailpit.

**Versions:**

```
wpdev versions list [--json]
wpdev versions clear-cache
```

`list` shows PHP versions that both currently exist upstream (sourced from [endoflife.date](https://endoflife.date/php)) and that your installed ddev release can build, so it never offers something `site create`/`site update` can't back up. WordPress versions come from wordpress.org directly. Both are cached locally for a day.

**Shell completion:**

```
wpdev completion bash
wpdev completion zsh
```

Set up automatically by both install scripts; run these directly if you ever need to re-source it manually (`source <(wpdev completion bash)`).

## Where things live

- `~/wpdev-sites/` — every site you create, one folder each, each a real DDEV project
- `~/.wpdev/cache/` — the version lists mentioned above
- `~/.wpdev/snapshots/<slug>/` — DB + uploads snapshots for that site

## Getting rid of it

```
wpdev uninstall           # removes wpdev itself; your sites stay
wpdev uninstall --purge   # also PERMANENTLY deletes every site and snapshot
```

A plain `uninstall` removes only the program and its man page. With `--purge`, every site in `~/wpdev-sites` (or `$WPDEV_SITES_ROOT`) is deleted with its files and database, along with `~/.wpdev`, which holds your snapshots. It asks for confirmation first, and there is no undo.

## More details

```
man wpdev
```
