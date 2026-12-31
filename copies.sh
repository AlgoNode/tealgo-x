# Runs the broken copies of exp/mutants.sh, which sources this file. The variable suite names the directory of the tests. The program
# $out/check has them, and its TestLibrary must complain about the changed function
# by name.
# shellcheck shell=bash disable=SC2154
for package in "${packages[@]}"; do
  for function in $(sed -nE 's/^func ([A-Z][A-Za-z0-9_]*)[[(].*/\1/p' "$(place "$package")"); do
    grep -q "^[0-9]*\.$package\.$function\$" <<<"$(printf '%s\n' "${mutants[@]}")" || { echo "no broken copy of $package.$function" >&2; exit 1; }
  done
done

try() { # name of a copy
  local label=${1#*.} log="$out/broken/$1.log" first all how=caught
  local package=${label%%.*} code=0
  (cd "$suite" && CRYPTOLAB_BROKEN="$out/broken/$1" "$out/check" -test.v -test.run "^TestLibrary\$/^$package\$") >"$log" 2>&1 || code=$?
  all=$(grep "_test.go:[0-9]*: WRONG ${label//./\\.}: " "$log" | cut -d : -f 4- | sed 's/ (pc .*//') || true
  first=${all%%$'\n'*}
  grep -vq '^ want refusal .*, got another one ' <<<"$all" || how='refused by another check'
  if [[ "$label" == *.none ]]; then
    if [[ "$code" == 0 ]] && grep -q "^    --- PASS: TestLibrary/$package " "$log"; then echo "$1 passes"; else echo "WRONG $1 fails"; fi
  elif [[ "$code" == 0 ]]; then
    echo "WRONG $1 survives: $(<"$out/broken/$1/change")"
  # Every complaint must be one of the comparisons: no failed build, no crash, no lost node.
  elif [[ -z "$first" ]] || grep -q 'panic:' "$log" || grep '^ *[a-z_]*\.go:[0-9]*: ' "$log" | grep -vq ": WRONG $package\\."; then
    echo "WRONG $1 fails for another reason: $(<"$out/broken/$1/change"): $(grep -m 1 -vE '^=== |: WRONG ' "$log" | cut -c 1-240)"
  else
    echo "$1 $how: $(<"$out/broken/$1/change"):${first::200}"
  fi
  rm -r -- "$out/broken/$1" "$log"
}
export -f try
export suite
began=$SECONDS
wanted=$(printf '%s|' "${@:-[a-z0-9]*}")
printf '%s\n' "${mutants[@]}" | grep -E "^[0-9]*\.(${wanted%|})\." >"$out/list" || { echo "no such package: $*" >&2; exit 1; }
xargs -P "${STDLIB_JOBS:-3}" -I{} bash -c 'try "$1"' _ {} <"$out/list" | tee "$out/result"
if grep '^WRONG' "$out/result" >&2; then exit 1; fi
[[ $(wc -l <"$out/result") == $(wc -l <"$out/list") ]]
cut -d . -f 2 "$out/list" | sort | uniq -c | awk '{print $2, $1 - 1 " copies"}'
echo "$(grep -c ': .* -> ' "$out/result") copies noticed in $((SECONDS - began)) seconds, $(grep -c ' refused by another check: ' "$out/result") of them only by the text of the refusal"
