#!/usr/bin/env bash
#
# Resolve an example name to a built image, for the Makefile's run-NAME and
# dis-NAME targets.
#
#   scripts/pick-example.sh BUILD_DIR NAME
#
# NAME is either a bare name ("primes") or a language-qualified one
# ("asm/affine", "peb/affine"). A bare name that exists in both languages is an
# error rather than a guess.

set -euo pipefail

build=${1:?build directory}
name=${2:?example name}

if [[ $name == */* ]]; then
    image="$build/$name.hex"
    if [[ ! -f $image ]]; then
        echo "no built example at $image" >&2
        exit 1
    fi
    echo "$image"
    exit 0
fi

matches=()
for dir in asm peb; do
    [[ -f "$build/$dir/$name.hex" ]] && matches+=("$build/$dir/$name.hex")
done

case ${#matches[@]} in
    0)
        echo "no example named '$name'; built examples are:" >&2
        # -not -name '*.data.hex' because each example also has a data image,
        # which is not something you can run.
        find "$build/asm" "$build/peb" -name '*.hex' -not -name '*.data.hex' 2>/dev/null |
            sed "s|^$build/|  |; s|\.hex$||" | sort >&2
        exit 1
        ;;
    1)
        echo "${matches[0]}"
        ;;
    *)
        echo "'$name' exists in more than one language; say one of:" >&2
        printf '  %s\n' "${matches[@]#"$build"/}" | sed 's|\.hex$||' >&2
        exit 1
        ;;
esac
