# SpinUI's shell integration for bash. SpinUI starts bash with this file in
# place of ~/.bashrc, so it first runs the startup files bash would have.
if [ -n "$SPINUI_SHELL_LOGIN" ]; then
  # A login shell, as macOS terminals start.
  unset SPINUI_SHELL_LOGIN
  [ -r /etc/profile ] && . /etc/profile
  if [ -r ~/.bash_profile ]; then
    . ~/.bash_profile
  elif [ -r ~/.bash_login ]; then
    . ~/.bash_login
  elif [ -r ~/.profile ]; then
    . ~/.profile
  fi
else
  [ -r ~/.bashrc ] && . ~/.bashrc
fi

# Each command is marked the way VS Code's shell integration marks it
# (OSC 633), so SpinUI can tell when one fails:
#   E;<command line>, then C   a command starts
#   D;<exit code>              it ended
#   P;Cwd=<folder>             where the next one runs
# A user's own DEBUG trap is left alone; the terminal then works without the
# command marks.
if [ -z "$(trap -p DEBUG)" ]; then
  __spinui_escape() {
    local s=$1
    s=${s//\\/\\\\}
    s=${s//$'\n'/\\n}
    s=${s//$'\a'/}
    s=${s//$'\e'/}
    builtin printf '%s' "$s"
  }
  __spinui_status=0
  __spinui_ran=
  __spinui_ready=
  __spinui_histno=
  # First in PROMPT_COMMAND, before anything else changes $?.
  __spinui_save_status() {
    __spinui_status=$?
    __spinui_ready=
  }
  # Last in PROMPT_COMMAND: the prompt is next.
  __spinui_precmd() {
    if [ -n "$__spinui_ran" ]; then
      builtin printf '\033]633;D;%s\007' "$__spinui_status"
      __spinui_ran=
    fi
    builtin printf '\033]633;P;Cwd=%s\007' "$(__spinui_escape "$PWD")"
    __spinui_ready=1
  }
  # The DEBUG trap runs before every simple command; only the first one
  # after a prompt starts what the user typed.
  __spinui_preexec() {
    case "$BASH_COMMAND" in __spinui_*) return ;; esac
    [ -n "$__spinui_ready" ] || return
    [ -n "${COMP_LINE:-}" ] && return
    __spinui_ready=
    __spinui_ran=1
    local line
    line=$(HISTTIMEFORMAT= builtin history 1)
    if [[ $line =~ ^[[:space:]]*([0-9]+)[*]?[[:space:]]+(.*)$ ]] && [ "${BASH_REMATCH[1]}" != "$__spinui_histno" ]; then
      __spinui_histno=${BASH_REMATCH[1]}
      line=${BASH_REMATCH[2]}
    else
      # Not in history (HISTCONTROL=ignorespace, say).
      line=$BASH_COMMAND
    fi
    builtin printf '\033]633;E;%s\007\033]633;C\007' "$(__spinui_escape "$line")"
  }
  trap '__spinui_preexec' DEBUG
  PROMPT_COMMAND=$'__spinui_save_status\n'"${PROMPT_COMMAND}"$'\n__spinui_precmd'
fi
