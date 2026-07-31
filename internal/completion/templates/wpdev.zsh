#compdef wpdev
#
# wpdev zsh completion
#
# Install (pick one):
#   echo 'source <(wpdev completion zsh)' >> ~/.zshrc
#   wpdev completion zsh | sudo tee /usr/local/share/zsh/site-functions/_wpdev > /dev/null
#
# This loads the bash completion logic via zsh's bashcompinit compat layer
# rather than duplicating it — one source of truth in wpdev.bash.

autoload -Uz bashcompinit && bashcompinit
eval "$(wpdev completion bash)"