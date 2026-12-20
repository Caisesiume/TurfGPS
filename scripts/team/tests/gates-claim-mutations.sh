#!/usr/bin/env bash
# Exercise the real suite selector on tiny local commits. No live claim state or harness.
set -euo pipefail
gate="$(cd "$(dirname "$0")/.." && pwd)/gates.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export TMPDIR="$tmp"
mkdir -p "$tmp/repo/scripts"/{team,gates/tests,loop/tests}
cd "$tmp/repo"
git init -q
git config user.name fixture
git config user.email fixture@example.invalid
git config commit.gpgsign false
git config core.autocrlf false
cp "$gate" scripts/team/
touch scripts/gates/{size-ratchet,d8-root-run-claims,tests/d8-root-run-claims-recall}.sh
claim=scripts/loop/claim.sh
table=scripts/loop/tests/claim-table.sh
mutations=scripts/loop/tests/claim-table-mutations.sh
echo '# original' > "$claim"
echo 'echo table >> "$TMPDIR/ran"; exit "${TABLE_RC:-0}"' > "$table"
echo 'echo mutations >> "$TMPDIR/ran"; exit "${MUTATION_RC:-0}"' > "$mutations"
echo 'echo other >> "$TMPDIR/ran"' > scripts/loop/tests/other.sh

commit() {
  git add -A
  git commit -qm 'fixture for #325'
  head="$(git rev-parse HEAD)"
}
fail() { echo "FAIL $label: $*" >&2; cat "$tmp/out" >&2; exit 1; }
check() {
  local label="$1" decision="$2" expected="$3" rc=0
  shift 3
  : > "$tmp/ran"
  bash scripts/team/gates.sh "$@" > "$tmp/out" 2> "$tmp/timing" || rc=$?
  [[ $rc == "$expected" ]] || fail "expected exit $expected, got $rc"
  grep -qx table "$tmp/ran" && grep -qx other "$tmp/ran" || fail 'missing normal or unrelated suite'
  if grep -qx mutations "$tmp/ran"; then
    [[ $decision == run ]] || fail 'unexpected mutation run'
  else
    [[ $decision == skip ]] || fail 'missing mutation run'
  fi
  if [[ $1 == --ci ]]; then
    grep -q "^  claim_mutations: $decision " "$tmp/out" || fail "missing $decision decision"
    grep -Eq '^test-claim-table: [0-9]+s$' "$tmp/timing" || fail 'missing suite timing'
  fi
  echo "pass $label ($decision, exit $rc)"
}

commit
base=$head
echo '# edit' >> "$claim"
commit
touch scripts/loop/claimXsh
commit
check 'whole push, earlier edit' run 0 --ci "$base" "$head"
prior="$(git rev-parse HEAD^)"
check 'unrelated last commit' skip 0 --ci "$prior" "$head"
TABLE_RC=1 check 'ordinary failure' skip 1 --ci "$prior" "$head"
CI=true skip_mutations=1 check 'local exhaustive' run 0 --all
check 'empty base' run 0 --ci '' "$head"
check 'unavailable base' run 0 --ci 1111111111111111111111111111111111111111 "$head"
check 'wrong checkout' run 0 --ci "$prior" "$prior"
before=$head
echo '# edit' >> "$table"
commit
check 'table edit' run 0 --ci "$before" "$head"
before=$head
echo '# edit' >> "$mutations"
commit
MUTATION_RC=1 check 'harness edit and failure' run 1 --ci "$before" "$head"
before=$head
mv "$claim" renamed
commit
check 'rename out' run 0 --ci "$before" "$head"
before=$head
mv renamed "$claim"
commit
check 'rename in' run 0 --ci "$before" "$head"
before=$head
rm "$claim"
commit
check 'deletion' run 0 --ci "$before" "$head"
before=$head
touch "$claim"
commit
check 'addition' run 0 --ci "$before" "$head"

before=$head
rm "$mutations"
commit
label='deleted harness'
rc=0
bash scripts/team/gates.sh --ci "$before" "$head" > "$tmp/out" 2>&1 || rc=$?
[[ $rc == 2 ]] && grep -qF "missing $mutations" "$tmp/out" || fail 'expected a closed failure'
echo "pass $label (exit $rc)"
