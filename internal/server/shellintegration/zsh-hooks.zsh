
# Each command is marked the way VS Code's shell integration marks it
# (OSC 633), so SpinUI can tell when one fails:
#   E;<command line>, then C   a command starts
#   D;<exit code>              it ended
#   P;Cwd=<folder>             where the next one runs
__spinui_escape() {
  local s=$1
  s=${s//\\/\\\\}
  s=${s//$'\n'/\\n}
  s=${s//$'\a'/}
  s=${s//$'\e'/}
  builtin print -rn -- "$s"
}
__spinui_ran=
__spinui_precmd() {
  local code=$?
  if [[ -n $__spinui_ran ]]; then
    builtin printf '\033]633;D;%s\007' "$code"
    __spinui_ran=
  fi
  builtin printf '\033]633;P;Cwd=%s\007' "$(__spinui_escape "$PWD")"
}
__spinui_preexec() {
  __spinui_ran=1
  builtin printf '\033]633;E;%s\007\033]633;C\007' "$(__spinui_escape "$1")"
}
# First, so it reads the command's exit code before anything else runs.
precmd_functions=(__spinui_precmd $precmd_functions)
preexec_functions+=(__spinui_preexec)
