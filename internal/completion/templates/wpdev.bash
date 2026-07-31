# wpdev bash completion
#
# Install (pick one):
#   wpdev completion bash | sudo tee /etc/bash_completion.d/wpdev > /dev/null
#   echo 'source <(wpdev completion bash)' >> ~/.bashrc

_wpdev_site_slugs() {
	local dir="${WPDEV_SITES_ROOT:-$HOME/wpdev-sites}"
	[[ -d "$dir" ]] || return
	compgen -W "$(command ls -1 "$dir" 2>/dev/null)" -- "$1"
}

_wpdev_completions() {
	local cur
	COMPREPLY=()
	cur="${COMP_WORDS[COMP_CWORD]}"

	local top_cmds="site service versions completion help"
	local site_subs="create list start stop delete ssh exec wp login db media-proxy"
	local service_subs="add remove"
	local versions_subs="list clear-cache"
	local db_subs="import export"
	local mediaproxy_subs="set show remove"
	local completion_subs="bash zsh"
	local create_flags="--php --wp --db --webserver --title --admin-user --admin-email --admin-password --media-proxy --elasticsearch --no-elasticsearch --redis --no-redis --phpmyadmin --no-phpmyadmin --xdebug --no-xdebug -y --yes"

	case "$COMP_CWORD" in
		1)
			COMPREPLY=( $(compgen -W "$top_cmds" -- "$cur") )
			;;
		2)
			case "${COMP_WORDS[1]}" in
				site) COMPREPLY=( $(compgen -W "$site_subs" -- "$cur") ) ;;
				service) COMPREPLY=( $(compgen -W "$service_subs" -- "$cur") ) ;;
				versions) COMPREPLY=( $(compgen -W "$versions_subs" -- "$cur") ) ;;
				completion) COMPREPLY=( $(compgen -W "$completion_subs" -- "$cur") ) ;;
			esac
			;;
		3)
			case "${COMP_WORDS[1]}" in
				site)
					case "${COMP_WORDS[2]}" in
						start|stop|delete|ssh|exec|wp|login)
							COMPREPLY=( $(_wpdev_site_slugs "$cur") ) ;;
						db)
							COMPREPLY=( $(compgen -W "$db_subs" -- "$cur") ) ;;
						media-proxy)
							COMPREPLY=( $(compgen -W "$mediaproxy_subs" -- "$cur") ) ;;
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
					db|media-proxy)
						COMPREPLY=( $(_wpdev_site_slugs "$cur") ) ;;
				esac
			fi
			;;
	esac
}

complete -F _wpdev_completions wpdev