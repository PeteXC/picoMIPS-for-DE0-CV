# PRISM-16 / picoMIPS build and regression driver.
#
#   make            build the toolchain and the example programs
#   make test       everything below, which is what CI runs
#   make go-test    Go unit and end-to-end tests
#   make rtl-test   Icarus Verilog testbenches for both CPUs
#   make cosim      run every example on the RTL and the emulator and compare
#   make run-NAME   assemble/compile and run one example in the emulator
#   make isa-header regenerate hw/prism16/prism16_isa.svh from the Go table
#   make clean
#
# Requirements: Go 1.22+ and Icarus Verilog 11+ (iverilog, vvp). Quartus is only
# needed for an actual FPGA bitstream and is never invoked here.

SHELL := /bin/bash

BUILD   := build
PRISM   := $(BUILD)/prism
GO      := go
IVERILOG := iverilog
IVFLAGS := -g2012 -Wall
VVP     := vvp

# ------------------------------------------------------------------ sources
PRISM_RTL := \
  hw/prism16/prism16_alu.sv \
  hw/prism16/prism16_regfile.sv \
  hw/prism16/prism16_decode.sv \
  hw/prism16/prism16_core.sv \
  hw/prism16/prism16_memory.sv \
  hw/prism16/prism16_soc.sv

# The picoMIPS, minus the board wrapper: picoMIPS4test instantiates the clock
# divider, which would make every simulation wait 2**24 cycles for an edge.
PICO_RTL := \
  hw/picomips/alu.sv \
  hw/picomips/signed_mult.sv \
  hw/picomips/decoder.sv \
  hw/picomips/pc.sv \
  hw/picomips/registers.sv \
  hw/picomips/port.sv \
  hw/picomips/ROM.sv \
  hw/picomips/cpu.sv

# Unit testbenches, each compiled against only what it needs so that no
# unrelated module is elaborated as an extra root.
PRISM_UNIT_TESTS := alu regfile core
PICO_UNIT_TESTS  := alu decoder pc registers port ROM cpu affine

# Example programs. Assembly and Pebble are built the same way, but into separate
# directories: the same program exists in both languages (examples/asm/affine.s
# and examples/pebble/affine.peb are meant to be read side by side) and a flat
# output directory would have them overwrite each other.
ASM_IMAGES := $(patsubst examples/asm/%.s,$(BUILD)/asm/%.hex,$(wildcard examples/asm/*.s))
PEB_IMAGES := $(patsubst examples/pebble/%.peb,$(BUILD)/peb/%.hex,$(wildcard examples/pebble/*.peb))
IMAGES     := $(ASM_IMAGES) $(PEB_IMAGES)

.PHONY: all test go-test rtl-test prism-rtl-test pico-rtl-test cosim elaborate-tops \
        examples isa-header check-isa-header clean help

all: $(PRISM) examples

help:
	@sed -n '2,14p' Makefile | sed 's/^# \?//'

# ------------------------------------------------------------------ toolchain
$(PRISM): $(shell find tools/prism -name '*.go' 2>/dev/null)
	@mkdir -p $(BUILD)
	cd tools/prism && $(GO) build -o $(CURDIR)/$@ .

go-test:
	cd tools/prism && $(GO) vet ./... && $(GO) test ./...

# The SystemVerilog header is generated from the Go instruction table, so the
# RTL and the toolchain cannot disagree about an encoding. check-isa-header
# fails if the committed copy is stale.
isa-header: $(PRISM)
	$(PRISM) isa -emit-sv > hw/prism16/prism16_isa.svh
	@echo "regenerated hw/prism16/prism16_isa.svh"

check-isa-header: $(PRISM)
	@$(PRISM) isa -check-sv hw/prism16/prism16_isa.svh

# ------------------------------------------------------------------ examples
examples: $(IMAGES)

$(BUILD)/asm/%.hex: examples/asm/%.s $(PRISM)
	@mkdir -p $(dir $@)
	$(PRISM) asm $< -o $(BUILD)/asm/$* -q

$(BUILD)/peb/%.hex: examples/pebble/%.peb $(PRISM)
	@mkdir -p $(dir $@)
	$(PRISM) build $< -o $(BUILD)/peb/$* -q

# run-NAME and dis-NAME operate on one example, in either language. A bare name
# that exists in both is an error naming the alternatives rather than a guess.
run-%: examples
	@img=$$(scripts/pick-example.sh $(BUILD) $*) && $(PRISM) run $$img

dis-%: examples
	@img=$$(scripts/pick-example.sh $(BUILD) $*) && \
	  $(PRISM) dis $$img -sym $${img%.hex}.sym

# The language-qualified forms, run-asm/affine and run-peb/affine, need explicit
# targets: make strips the directory part of a target name before matching it
# against a pattern that has no slash in it, so run-% cannot match them.
QUALIFIED := $(patsubst $(BUILD)/%.hex,%,$(IMAGES))

define example_target
.PHONY: run-$(1) dis-$(1)
run-$(1): $$(BUILD)/$(1).hex
	@$$(PRISM) run $$<
dis-$(1): $$(BUILD)/$(1).hex
	@$$(PRISM) dis $$< -sym $$(BUILD)/$(1).sym
endef
$(foreach n,$(QUALIFIED),$(eval $(call example_target,$(n))))

# ------------------------------------------------------------------ RTL tests
rtl-test: prism-rtl-test pico-rtl-test elaborate-tops

prism-rtl-test: $(addprefix $(BUILD)/sim/prism-,$(PRISM_UNIT_TESTS))
	@for t in $(PRISM_UNIT_TESTS); do \
	  echo "--- prism16 $$t"; \
	  $(VVP) $(BUILD)/sim/prism-$$t || exit 1; \
	done

$(BUILD)/sim/prism-alu: hw/prism16/prism16_alu.sv hw/prism16/tb/tb_prism16_alu.sv
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/prism16 -o $@ $^

$(BUILD)/sim/prism-regfile: hw/prism16/prism16_regfile.sv hw/prism16/tb/tb_prism16_regfile.sv
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/prism16 -o $@ $^

$(BUILD)/sim/prism-core: $(PRISM_RTL) hw/prism16/tb/tb_prism16_core.sv
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/prism16 -o $@ $^

$(BUILD)/sim/cosim: $(PRISM_RTL) hw/prism16/tb/tb_prism16_cosim.sv
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/prism16 -o $@ $^

pico-rtl-test: $(addprefix $(BUILD)/sim/pico-,$(PICO_UNIT_TESTS))
	@for t in $(PICO_UNIT_TESTS); do \
	  echo "--- picomips $$t"; \
	  $(VVP) $(BUILD)/sim/pico-$$t || exit 1; \
	done

# Each unit testbench is compiled against only the modules it exercises, so an
# unrelated module is never elaborated as a second root. The ones that need the
# whole CPU get the whole list.
$(BUILD)/sim/pico-alu: hw/picomips/tb/alu_tb.sv hw/picomips/alu.sv hw/picomips/signed_mult.sv
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/picomips -o $@ $^

$(BUILD)/sim/pico-decoder: hw/picomips/tb/decoder_tb.sv hw/picomips/decoder.sv
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/picomips -o $@ $^

$(BUILD)/sim/pico-pc: hw/picomips/tb/pc_tb.sv hw/picomips/pc.sv
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/picomips -o $@ $^

$(BUILD)/sim/pico-registers: hw/picomips/tb/registers_tb.sv hw/picomips/registers.sv
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/picomips -o $@ $^

$(BUILD)/sim/pico-port: hw/picomips/tb/port_tb.sv hw/picomips/port.sv
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/picomips -o $@ $^

$(BUILD)/sim/pico-ROM: hw/picomips/tb/ROM_tb.sv hw/picomips/ROM.sv
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/picomips -o $@ $^

$(BUILD)/sim/pico-cpu: hw/picomips/tb/cpu_tb.sv $(PICO_RTL)
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/picomips -o $@ $^

$(BUILD)/sim/pico-affine: hw/picomips/tb/affine_tb.sv $(PICO_RTL)
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/picomips -o $@ $^

# The two FPGA top levels are not instantiated by any testbench, so nothing else
# would notice if the board wiring stopped elaborating. Compile them.
elaborate-tops: $(BUILD)/sim/pico-top $(BUILD)/sim/prism-top
	@echo "both FPGA top levels elaborate"

$(BUILD)/sim/pico-top: hw/picomips/picoMIPS4test.sv hw/picomips/counter.sv $(PICO_RTL)
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/picomips -o $@ $^

$(BUILD)/sim/prism-top: hw/prism16/prism16_fpga_top.sv $(PRISM_RTL)
	@mkdir -p $(BUILD)/sim
	$(IVERILOG) $(IVFLAGS) -I hw/prism16 -o $@ $^

# ------------------------------------------------------------------ co-sim
# The equivalence check: every example runs on both the reference emulator and
# the RTL, and the final architectural state and console output must match
# exactly. See scripts/cosim.sh.
cosim: $(BUILD)/sim/cosim examples
	@scripts/cosim.sh $(PRISM) $(BUILD)/sim/cosim $(IMAGES)

test: go-test check-isa-header rtl-test cosim
	@echo
	@echo "all checks passed"

clean:
	rm -rf $(BUILD)
