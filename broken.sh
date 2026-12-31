# Broken copies of packages, for mutants.sh and exp/mutants.sh, which source this
# file. Each copy changes one function in one place. The array tree
# names the files and directories that a copy needs, and the function place
# prints where the file of a package is.
mkdir "$out/broken"

mutants=()
add() { # package, source text
  local name part; name=$(printf '%03d.%s' "${#mutants[@]}" "$label")
  for part in "${tree[@]}"; do
    mkdir -p "$out/broken/$name/$(dirname "$part")"
    cp -r "$part" "$out/broken/$name/$part"
  done
  printf '%s\n' "$2" >"$out/broken/$name/$(place "$1")"
  mutants+=("$name")
}
# package.Function, exact old text inside that function, new text. The text is
# in another function if that is named at the end, with its type parameters.
broken() {
  local label=$1 package=${1%%.*} function=${4:-${1#*.}} text head body tail changed
  text=$(<"$(place "$package")")
  head=${text%%"func $function"[(\[]*} # [ comes before type parameters
  body=${text#"$head"}
  tail=${body#*$'\nfunc '}
  if [[ "$tail" == "$body" ]]; then tail=; else tail=$'\nfunc '$tail; fi
  body=${body%"$tail"}
  changed=${body/"$2"/"$3"}
  [[ "$head" != "$text" && "$changed" != "$body" ]] || { echo "mutant of $label changes nothing: $2" >&2; exit 1; }
  add "$package" "$head$changed$tail"
  printf '%s -> %s' "$2" "$3" | tr -s '\n\t' ' ' >"$out/broken/${mutants[-1]}/change"
}
