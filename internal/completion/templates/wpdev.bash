# wpdev bash completion. To load it in your shell, run: source <(wpdev completion bash)

_wpdev_site_slugs() {
	local dir="${WPDEV_SITES_ROOT:-$HOME/wpdev-sites}"
	[[ -d "$dir" ]] || return
	compgen -W "$(command ls -1 "$dir" 2>/dev/null)" -- "$1"
}

_wpdev_snapshot_names() {
	local slug="$1" cur="$2"
	[[ -n "$slug" ]] || return
	local dir="$HOME/.wpdev/snapshots/$slug"
	[[ -d "$dir" ]] || return
	compgen -W "$(command ls -1 "$dir" 2>/dev/null)" -- "$cur"
}

_wpdev_flag_value_options() {
	case "$1" in
		--webserver) echo "nginx-fpm apache-fpm" ;;
		--multisite-type|--type) echo "subdomain subdirectory" ;;
		--db) echo "mysql:8.0 mysql:5.7 mariadb:10.11 mariadb:10.4" ;;
		--service) echo "redis elasticsearch" ;;
		--shell) echo "bash zsh" ;;
	esac
}

# These take free text, so we suggest nothing after them.
_wpdev_is_freetext_flag() {
	case "$1" in
		--title|--admin-user|--admin-email|--admin-password|--media-proxy| \
		--search-replace|--user|--php|--wp|--subsite) return 0 ;;
		*) return 1 ;;
	esac
}

_wpdev_completions() {
	local cur prev
	COMPREPLY=()
	cur="${COMP_WORDS[COMP_CWORD]}"
	prev="${COMP_WORDS[COMP_CWORD-1]}"

	local top_cmds="site service doctor versions completion uninstall help"
	local site_subs="create list start stop delete ssh exec wp login db media-proxy clone update snapshot repair convert subsite"
	local subsite_subs="add list remove"
	local service_subs="add remove"
	local versions_subs="list clear-cache"
	local db_subs="import export"
	local mediaproxy_subs="set show remove"
	local snapshot_subs="create list restore delete"
	local completion_subs="bash zsh"
	local create_flags="--php --wp --db --webserver --title --admin-user --admin-email --admin-password --media-proxy --multisite --no-multisite --multisite-type --elasticsearch --no-elasticsearch --redis --no-redis --phpmyadmin --no-phpmyadmin --xdebug --no-xdebug -y --yes"
	local delete_flags="--force -f"
	local login_flags="--user"
	local db_import_flags="--search-replace"
	local update_flags="--php --wp"
	local convert_flags="--type -y --yes"
	local list_flags="--json --slug"
	local db_export_flags="--subsite"
	local subsite_add_flags="--title"
	local subsite_remove_flags="--force -f"
	local service_flags="--service"
	local uninstall_flags="--purge"

	# Flag values are completed first, wherever the flag appears.
	local value_opts
	if [[ "$prev" == "--slug" ]]; then
		COMPREPLY=( $(_wpdev_site_slugs "$cur") )
		return
	fi
	value_opts="$(_wpdev_flag_value_options "$prev")"
	if [[ -n "$value_opts" ]]; then
		COMPREPLY=( $(compgen -W "$value_opts" -- "$cur") )
		return
	fi
	if _wpdev_is_freetext_flag "$prev"; then
		COMPREPLY=()
		return
	fi

	if [[ "$cur" == -* ]]; then
		if [[ "${COMP_WORDS[1]}" == "site" ]]; then
			case "${COMP_WORDS[2]}" in
				create)
					COMPREPLY=( $(compgen -W "$create_flags" -- "$cur") )
					return
					;;
				delete)
					COMPREPLY=( $(compgen -W "$delete_flags" -- "$cur") )
					return
					;;
				login)
					COMPREPLY=( $(compgen -W "$login_flags" -- "$cur") )
					return
					;;
				update)
					COMPREPLY=( $(compgen -W "$update_flags" -- "$cur") )
					return
					;;
				convert)
					COMPREPLY=( $(compgen -W "$convert_flags" -- "$cur") )
					return
					;;
				list)
					COMPREPLY=( $(compgen -W "$list_flags" -- "$cur") )
					return
					;;
				subsite)
					case "${COMP_WORDS[3]}" in
						add) COMPREPLY=( $(compgen -W "$subsite_add_flags" -- "$cur") ) ;;
						remove) COMPREPLY=( $(compgen -W "$subsite_remove_flags" -- "$cur") ) ;;
					esac
					return
					;;
			esac
			if [[ "${COMP_WORDS[2]}" == "db" && "${COMP_WORDS[3]}" == "export" ]]; then
				COMPREPLY=( $(compgen -W "$db_export_flags" -- "$cur") )
				return
			fi
			if [[ "${COMP_WORDS[2]}" == "db" && "${COMP_WORDS[3]}" == "import" ]]; then
				COMPREPLY=( $(compgen -W "$db_import_flags" -- "$cur") )
				return
			fi
		elif [[ "${COMP_WORDS[1]}" == "service" ]]; then
			case "${COMP_WORDS[2]}" in
				add|remove)
					COMPREPLY=( $(compgen -W "$service_flags" -- "$cur") )
					return
					;;
			esac
		elif [[ "${COMP_WORDS[1]}" == "uninstall" ]]; then
			COMPREPLY=( $(compgen -W "$uninstall_flags" -- "$cur") )
			return
		fi
	fi

	case "$COMP_CWORD" in
		1)
			COMPREPLY=( $(compgen -W "$top_cmds" -- "$cur") )
			;;
		2)
			case "${COMP_WORDS[1]}" in
				site) COMPREPLY=( $(compgen -W "$site_subs" -- "$cur") ) ;;
				service) COMPREPLY=( $(compgen -W "$service_subs" -- "$cur") ) ;;
				doctor) COMPREPLY=( $(_wpdev_site_slugs "$cur") ) ;;
				versions) COMPREPLY=( $(compgen -W "$versions_subs" -- "$cur") ) ;;
				completion) COMPREPLY=( $(compgen -W "$completion_subs" -- "$cur") ) ;;
				uninstall) COMPREPLY=( $(compgen -W "$uninstall_flags" -- "$cur") ) ;;
			esac
			;;
		3)
			case "${COMP_WORDS[1]}" in
				site)
					case "${COMP_WORDS[2]}" in
						start|stop|delete|ssh|exec|wp|login|clone|update|repair|convert)
							COMPREPLY=( $(_wpdev_site_slugs "$cur") ) ;;
						db)
							COMPREPLY=( $(compgen -W "$db_subs" -- "$cur") ) ;;
						media-proxy)
							COMPREPLY=( $(compgen -W "$mediaproxy_subs" -- "$cur") ) ;;
						snapshot)
							COMPREPLY=( $(compgen -W "$snapshot_subs" -- "$cur") ) ;;
						subsite)
							COMPREPLY=( $(compgen -W "$subsite_subs" -- "$cur") ) ;;
						create)
							COMPREPLY=( $(compgen -W "$create_flags" -- "$cur") ) ;;
					esac
					;;
				service)
					case "${COMP_WORDS[2]}" in
						add|remove)
							COMPREPLY=( $(_wpdev_site_slugs "$cur") ) ;;
					esac
					;;
			esac
			;;
		4)
			if [[ "${COMP_WORDS[1]}" == "site" ]]; then
				case "${COMP_WORDS[2]}" in
					db|media-proxy|snapshot|subsite)
						COMPREPLY=( $(_wpdev_site_slugs "$cur") ) ;;
				esac
			fi
			;;
		5)
			if [[ "${COMP_WORDS[1]}" == "site" && "${COMP_WORDS[2]}" == "snapshot" ]]; then
				case "${COMP_WORDS[3]}" in
					restore|delete)
						COMPREPLY=( $(_wpdev_snapshot_names "${COMP_WORDS[4]}" "$cur") ) ;;
				esac
			fi
			;;
	esac
}

complete -F _wpdev_completions wpdev