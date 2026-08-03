#compdef wpdev
#
# wpdev zsh completion
#
# This loads the bash completion logic via zsh's bashcompinit compat layer
# rather than duplicating it — one source of truth in wpdev.bash.

autoload -Uz bashcompinit && bashcompinit
eval "$(wpdev completion bash)"