#compdef wpdev
# Reuses the bash completion through bashcompinit, so there's only one copy to maintain.

autoload -Uz bashcompinit && bashcompinit
eval "$(wpdev completion bash)"