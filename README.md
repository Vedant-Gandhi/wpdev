# wpdev

A small CLI that wraps `ddev`, so that everyday WordPress development feels like using VIP CLI, without the catch that it only works on VIP projects.

## Why this exists

I mostly used LocalWP and love how flexible it is, but it's UI only and has no CLI. VIP CLI is the opposite: it has a great scriptable interface, handy utilities and works out of the box, but it only makes sense on VIP projects.

## Why not just use ddev or Lando?

To me, setting up and managing ddev or Lando feels like using a sword to cut a slice of bread. It's easy enough when the bread is already sliced, and if I need to, I can always buy a whole loaf.

Neither of them has the ergonomics of VIP CLI either. I want to do my daily tasks on simple projects from the command line, and I want the tool to stay out of my way instead of having me spend time on configuration I don't need.

## What you need first

You'll need [DDEV](https://ddev.com/get-started/) and a running Docker (Colima or OrbStack work too). Go 1.26+ is only needed if you build from source.

## Installing

The quickest way is to grab a prebuilt release:

```
curl -fsSL https://raw.githubusercontent.com/Vedant-Gandhi/wpdev/main/install.sh | bash
```

If you already have a clone, you can run the script from there, and pick a version if you like:

```
./install.sh
./install.sh --version v1.2.3
```

To build from source instead:

```
git clone <this-repo>
cd wpdev
go mod download
chmod +x install-source.sh
./install-source.sh
```

Either way, you get the binary in `/usr/local/bin/wpdev`, a man page (`man wpdev`), and shell completion for bash and zsh.

## Using it

Run `wpdev help` to see everything. If you run a command such as `wpdev site` with nothing after it, or get an argument wrong, it shows you how to use it instead of throwing an error.

### Sites

```
wpdev site create <slug> [flags]
wpdev site list [--json]
wpdev site start <slug>
wpdev site stop <slug>
wpdev site delete <slug> [--force]
wpdev site ssh <slug>
wpdev site exec <slug> -- <command>
wpdev site wp <slug> -- <wp-cli args>
wpdev site login <slug> [--user <username>]
wpdev site db import <slug> <path-or-url> [--search-replace old,new]
wpdev site db export <slug> [output-path]
wpdev site media-proxy set <slug> <url>
wpdev site media-proxy show <slug>
wpdev site media-proxy remove <slug>
wpdev site clone <slug> <new-slug>
wpdev site update <slug> [--php <v>] [--wp <v>]
wpdev site snapshot create <slug> [name]
wpdev site snapshot list <slug>
wpdev site snapshot restore <slug> <name>
wpdev site snapshot delete <slug> <name>
wpdev site repair <slug>
```

#### Creating a site

`create` asks you about anything you don't pass as a flag. If you'd rather not be asked, add `-y` and it goes with sensible defaults.

```
--title <text>
--php <version>
--wp <version>
--db <type:version>
--webserver <nginx-fpm|apache-fpm>
--admin-user / --admin-email / --admin-password
--media-proxy <url>
--elasticsearch / --no-elasticsearch   (default: no)
--redis / --no-redis                   (default: no)
--phpmyadmin / --no-phpmyadmin         (default: yes)
--xdebug / --no-xdebug                 (default: yes)
-y / --yes
```

Once the site is ready, you'll see its URL, the admin login, and the addresses of any extras you turned on. `site list` shows the same details for all your sites, and `--json` is there for scripting.

#### Logging in

`site login` gives you a one-time link that logs you in without a password. It expires after 15 minutes or as soon as you use it, and only works on `*.ddev.site` hosts.

wpdev does this with a small mu-plugin of its own, because wp-cli's login package proved unreliable to install.

#### Database

`site db import` takes a local file or an `http(s)://` URL. Add `--search-replace old,new` to swap one value for another right after the import.

`site db export` saves to `<slug>-<timestamp>.sql.gz` in your current directory unless you give it a path.

#### Media proxy

If you don't want to copy every upload from production, point the media proxy at it. Any upload that's missing locally is then redirected there, and the files you do have are served as usual.

#### Clone, update and snapshots

`site clone` makes a copy of a running site, including its files, database, settings and add-ons, and keeps the same admin login.

`site update` changes the PHP or WordPress version of a site without recreating it.

`site snapshot` saves the database and uploads so you can come back to them later. Restoring overwrites what's there, so it asks you first.

#### Repairing a site

The mu-plugins wpdev adds are local tools and not part of your site, so they're added to `.gitignore`. That means a fresh clone of your `wp-content` won't have them, and `site repair` puts them back.

### Services

```
wpdev service add <slug> [--service redis|elasticsearch]
wpdev service remove <slug> [--service redis|elasticsearch]
```

### Doctor

```
wpdev doctor <slug>
```

This checks that a site is running and reachable, that its HTTPS certificate is trusted, and that the database, Mailpit and any extra services are up. If the certificate isn't trusted, you've probably not run `mkcert -install` yet.

### Versions

```
wpdev versions list [--json]
wpdev versions clear-cache
```

`list` only shows PHP versions that exist upstream (according to [endoflife.date](https://endoflife.date/php)) and that your ddev can build. WordPress versions come from wordpress.org. Both are cached for a day, and `clear-cache` fetches them again.

### Shell completion

The install scripts set this up for you. If you ever need to load it by hand:

```
source <(wpdev completion bash)
source <(wpdev completion zsh)
```

## Where things live

- `~/wpdev-sites/` holds your sites, one DDEV project per folder.
- `~/.wpdev/cache/` holds the version lists.
- `~/.wpdev/snapshots/<slug>/` holds that site's snapshots.

## Getting rid of it

```
wpdev uninstall
wpdev uninstall --purge
```

A plain `uninstall` removes only wpdev and its man page, so your sites stay. Adding `--purge` also **permanently deletes every site**, with its files and database, along with your snapshots. It asks you to confirm first, and there's no undo.

## More details

```
man wpdev
```
