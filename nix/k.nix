# k: kubectl under its usual short name, with completion. A command, not an alias: direnv loads variables only, so an
# alias set by the shell would reach nix develop but not a terminal direnv opens the shell in. bash-completion finds
# the completion by the command's name, through XDG_DATA_DIRS
{ kubectl, runCommand }:

runCommand "k-${kubectl.version}" { } ''
  mkdir -p $out/bin $out/share/bash-completion/completions
  ln -s ${kubectl}/bin/kubectl $out/bin/k
  ${kubectl}/bin/kubectl completion bash >$out/share/bash-completion/completions/k.bash
  echo 'complete -o default -o nospace -F __start_kubectl k' >>$out/share/bash-completion/completions/k.bash
''
