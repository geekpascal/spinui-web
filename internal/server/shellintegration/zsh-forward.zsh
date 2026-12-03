# SpinUI points ZDOTDIR at this folder so zsh reads its startup files from
# here. Each one runs the user's own copy from the user's ZDOTDIR first.
if [[ -f "${SPINUI_USER_ZDOTDIR:-$HOME}/FILE" ]]; then
  SPINUI_ZDOTDIR=$ZDOTDIR
  ZDOTDIR=${SPINUI_USER_ZDOTDIR:-$HOME}
  builtin source "$ZDOTDIR/FILE"
  # The user's file may have moved ZDOTDIR; the next file is read from there.
  SPINUI_USER_ZDOTDIR=$ZDOTDIR
  ZDOTDIR=$SPINUI_ZDOTDIR
fi
