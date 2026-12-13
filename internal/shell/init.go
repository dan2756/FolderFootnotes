// Package shell produces the snippets that make a shell run
// "dirnote show --hook" whenever the working directory changes.
package shell

import (
	"fmt"
	"strings"
)

// Shells lists the supported shells.
var Shells = []string{"bash", "fish", "zsh"}

// Script returns the hook for the named shell, meant to be eval'd from the
// shell's startup file. flags are added to the "dirnote show --hook" call;
// they are spliced in verbatim, so callers must pass known flags only.
//
// Every hook remembers the directory it last ran in and passes it as
// --from, which is what lets --inherit tell entering a project apart from
// moving around inside it.
func Script(shell string, flags ...string) (string, error) {
	var tmpl string
	switch shell {
	case "zsh":
		tmpl = zsh
	case "bash":
		tmpl = bash
	case "fish":
		tmpl = fish
	default:
		return "", fmt.Errorf("unsupported shell %q (want %s)", shell, strings.Join(Shells, ", "))
	}
	cmd := strings.Join(append([]string{"command dirnote show --hook"}, flags...), " ")
	return strings.ReplaceAll(tmpl, "@CMD@", cmd), nil
}

// The zsh hook skips subshells so that $(cd dir && ...) stays quiet.
// emulate -L zsh turns off a caller's ERR_EXIT for the function, so a
// failure to start dirnote cannot exit the shell.
const zsh = `# dirnote hook for zsh. Add to ~/.zshrc:
#   eval "$(dirnote init zsh)"
_dirnote_hook() {
  emulate -L zsh
  (( ZSH_SUBSHELL )) && return
  @CMD@ --from "${_dirnote_prev-}"
  typeset -g _dirnote_prev=$PWD
}
autoload -Uz add-zsh-hook
add-zsh-hook chpwd _dirnote_hook
_dirnote_hook
`

// bash has no chpwd hook, so the prompt command watches $PWD instead. Any
// existing PROMPT_COMMAND (string or array) is kept, and $? is passed
// through untouched for prompts that show the last exit status. "|| true"
// keeps a failure to start dirnote from tripping set -e and closing the
// shell.
//
// The hook must not return that saved status. Bash runs PROMPT_COMMAND with
// set -e honored, so a non-zero return exits the shell, including after a
// failure set -e itself allows, such as `false && true`. Bash restores $?
// for PS1 after PROMPT_COMMAND finishes, so the hook can succeed and the
// prompt still sees the real status. A prompt command that was already
// installed reads $? when it starts, which is before that restore. Running
// it from `if (exit status)` shows it the original status; both branches
// are the same on purpose, and the if itself does not count as a failure.
const bash = `# dirnote hook for bash. Add to ~/.bashrc:
#   eval "$(dirnote init bash)"
_dirnote_with_status() {
  if (exit "$1"); then
    eval "$2"
  else
    eval "$2"
  fi
}
_dirnote_hook() {
  local status=$?
  if [[ "${_dirnote_prev-}" != "$PWD" ]]; then
    @CMD@ --from "${_dirnote_prev-}" || true
    _dirnote_prev=$PWD
  fi
  if [[ -n "${_dirnote_prompt_is_array-}" ]]; then
    local i
    if [[ ${#_dirnote_old_prompt[@]} -gt 0 ]]; then
      _dirnote_with_status "$status" "${_dirnote_old_prompt[0]}"
      for i in "${_dirnote_old_prompt[@]:1}"; do
        eval "$i"
      done
    fi
  elif [[ -n "${_dirnote_old_prompt_str-}" ]]; then
    _dirnote_with_status "$status" "$_dirnote_old_prompt_str"
  fi
}
if [[ "${PROMPT_COMMAND[*]-}" != *_dirnote_hook* ]]; then
  _dirnote_prompt_is_array=
  _dirnote_old_prompt_str=
  _dirnote_old_prompt=()
  if [[ "$(declare -p PROMPT_COMMAND 2>/dev/null)" == declare\ -a* ]]; then
    _dirnote_prompt_is_array=1
    _dirnote_old_prompt=("${PROMPT_COMMAND[@]}")
  elif [[ -n "${PROMPT_COMMAND-}" ]]; then
    _dirnote_old_prompt_str=$PROMPT_COMMAND
  fi
  unset PROMPT_COMMAND
  PROMPT_COMMAND=_dirnote_hook
fi
`

const fish = `# dirnote hook for fish. Add to ~/.config/fish/config.fish:
#   dirnote init fish | source
function __dirnote_hook --on-variable PWD
    status is-command-substitution; and return
    @CMD@ --from "$__dirnote_prev"
    set -g __dirnote_prev $PWD
end
__dirnote_hook
`
