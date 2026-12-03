package vulkan

import (
	"encoding/binary"
	"testing"
)

// SPIR-V constants used to inspect the embedded modules (SPIR-V 1.x spec,
// section 3.31.4 for OpEntryPoint and 3.3 for the execution model).
const (
	spirvMagic         = 0x07230203
	opEntryPoint       = 15
	executionModelVert = 0
	executionModelFrag = 4
)

// spirvEntryPoints returns the entry point names for each execution model in
// one module. The module is validated as well-formed enough to walk.
func spirvEntryPoints(t *testing.T, name string, spv []byte) map[uint32][]string {
	t.Helper()
	if len(spv) < 20 || len(spv)%4 != 0 {
		t.Fatalf("%s: not a word-aligned SPIR-V module (%d bytes)", name, len(spv))
	}
	words := make([]uint32, len(spv)/4)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(spv[i*4:])
	}
	if words[0] != spirvMagic {
		t.Fatalf("%s: magic = %#x, want %#x", name, words[0], spirvMagic)
	}
	found := map[uint32][]string{}
	for i := 5; i < len(words); {
		opcode := words[i] & 0xffff
		count := int(words[i] >> 16)
		if count == 0 || i+count > len(words) {
			t.Fatalf("%s: malformed instruction at word %d (opcode %d, count %d)", name, i, opcode, count)
		}
		if opcode == opEntryPoint {
			// Operands are Execution Model, the OpString id naming the
			// function, the display name literal, then interfaces.
			model := words[i+1]
			if i+3 > len(words) {
				t.Fatalf("%s: truncated OpEntryPoint at word %d", name, i)
			}
			found[model] = append(found[model], spirvString(words[i+3:i+count]))
		}
		i += count
	}
	return found
}

// spirvString decodes an OpEntryPoint name literal (NUL-terminated UTF-8 in
// little-endian words).
func spirvString(words []uint32) string {
	var b []byte
	for _, w := range words {
		for shift := uint(0); shift < 32; shift += 8 {
			c := byte(w >> shift)
			if c == 0 {
				return string(b)
			}
			b = append(b, c)
		}
	}
	return string(b)
}

// TestShaderEntryPoints pins the entry point names and stages the renderer
// looks up. The modules are generated from the shared HLSL source, so a wrong
// embed or entry name otherwise only fails at vkCreateGraphicsPipelines on a
// machine with a GPU.
func TestShaderEntryPoints(t *testing.T) {
	cases := []struct {
		file  string
		spv   []byte
		model uint32
		entry string
	}{
		{"vert_main.spv", vertMainSPV, executionModelVert, "vsMain"},
		{"frag_main.spv", fragMainSPV, executionModelFrag, "psMain"},
		{"vert_opaque.spv", vertOpaqueSPV, executionModelVert, "vsOpaqueQuad"},
		{"frag_opaque.spv", fragOpaqueSPV, executionModelFrag, "psOpaqueQuad"},
		{"vert_path.spv", vertPathSPV, executionModelVert, "vsPathTile"},
		{"frag_path.spv", fragPathSPV, executionModelFrag, "psPathTile"},
	}
	for _, c := range cases {
		entries := spirvEntryPoints(t, c.file, c.spv)
		if !containsString(entries[c.model], c.entry) {
			t.Errorf("%s: no %q entry point (found %v)", c.file, c.entry, entries[c.model])
		}
	}
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
