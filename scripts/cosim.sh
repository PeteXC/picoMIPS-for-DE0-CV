#!/usr/bin/env bash
#
# Equivalence check between the PRISM-16 reference emulator and the RTL.
#
#   scripts/cosim.sh PRISM_BINARY COSIM_BINARY IMAGE.hex...
#
# For each image this runs it twice -- once in the Go emulator and once in the
# Icarus Verilog simulation of the SoC -- and compares the final architectural
# state (pc, halt/fault status, exit status, all eight registers, the LED and hex
# outputs, and the low words of data memory) along with everything written to the
# UART.
#
# Both sides emit that state in the same textual format, so the comparison is a
# plain diff. When it fails, the diff is the bug report.

set -uo pipefail

prism=${1:?prism binary}
cosim=${2:?cosim simulation binary}
shift 2

# How much of data memory to compare. Large enough to cover the examples' data
# sections; the emulator and the testbench are told the same number.
dump_words=128

pass=0
fail=0
failed_names=()

for hex in "$@"; do
    prefix=${hex%.hex}
    name=$prefix
    name=${name#*/}          # drop the build directory, keep asm/NAME or peb/NAME
    data="$prefix.data.hex"

    if [[ ! -f $hex ]]; then
        echo "cosim: $name: no image at $hex" >&2
        fail=$((fail + 1))
        failed_names+=("$name")
        continue
    fi

    emu_state="$prefix.emu.state"
    emu_out="$prefix.emu.txt"
    rtl_state="$prefix.rtl.state"
    rtl_out="$prefix.rtl.txt"

    emu_args=("run" "$hex" "-dump-state" "$emu_state" "-dump-words" "$dump_words")
    rtl_args=("+imem=$hex" "+state=$rtl_state" "+uart=$rtl_out" "+dump_words=$dump_words")
    if [[ -f $data ]]; then
        emu_args+=("-data" "$data")
        rtl_args+=("+dmem=$data")
    fi

    # The emulator's own exit status is the program's return value, so it says
    # nothing about whether the run succeeded. The dumped state does: a run that
    # completed is halted and not faulted. A run that never got that far leaves
    # no state file at all.
    rm -f "$emu_state"
    "$prism" "${emu_args[@]}" >"$emu_out" 2>"$prefix.emu.err"
    if [[ ! -f $emu_state ]] || ! grep -qx 'halted 1' "$emu_state" ||
       ! grep -qx 'fault 0' "$emu_state"; then
        echo "FAIL $name: the emulator did not run the program to completion"
        sed 's/^/      /' "$prefix.emu.err"
        fail=$((fail + 1))
        failed_names+=("$name")
        continue
    fi

    # $readmemh warns when the image is smaller than the memory it fills, which
    # is the normal case here.
    rm -f "$rtl_state"
    "$cosim" "${rtl_args[@]}" 2>&1 |
        grep -v "Not enough words in the file" >"$prefix.rtl.log"
    rtl_status=${PIPESTATUS[0]}
    if (( rtl_status != 0 )) || [[ ! -f $rtl_state ]]; then
        echo "FAIL $name: the RTL simulation did not finish cleanly"
        sed 's/^/      /' "$prefix.rtl.log"
        fail=$((fail + 1))
        failed_names+=("$name")
        continue
    fi

    ok=1
    if ! diff -u "$emu_state" "$rtl_state" >"$prefix.state.diff"; then
        echo "FAIL $name: architectural state differs"
        sed 's/^/      /' "$prefix.state.diff"
        ok=0
    fi
    if ! diff -u "$emu_out" "$rtl_out" >"$prefix.uart.diff"; then
        echo "FAIL $name: console output differs"
        sed 's/^/      /' "$prefix.uart.diff"
        ok=0
    fi

    if (( ok )); then
        # Report the cycle count, which is the interesting number once the two
        # agree: it is the one thing the emulator cannot tell you.
        summary=$(grep -o '[0-9]* instructions in [0-9]* cycles ([0-9.]* CPI)' \
                  "$prefix.rtl.log" | head -1)
        printf 'ok   %-14s %s\n' "$name" "$summary"
        pass=$((pass + 1))
    else
        fail=$((fail + 1))
        failed_names+=("$name")
    fi
done

echo
if (( fail )); then
    echo "cosim: $pass matched, $fail differed: ${failed_names[*]}"
    exit 1
fi
echo "cosim: $pass examples matched the reference emulator exactly"
