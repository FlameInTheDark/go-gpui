package vulkan

import _ "embed"

// The SPIR-V modules are built from the shared HLSL in
// platform/windows/shader_source.go. shaders/uber.hlsl keeps the Vulkan form of
// that source: register(tN/b0/s0) replaced with explicit [[vk::binding]]
// assignments (t0-t3 -> 0-3, t4-t6 -> 4-6, b0 -> 7, s0 -> 8) and the
// clip-space Y axis flipped, both required by glslang's HLSL frontend. Each
// entry point is compiled separately, for example:
//
//	glslangValidator -D -V -S vert -e vsMain -o shaders/vert_main.spv shaders/uber.hlsl
//
// The six modules are embedded below.
var (
	//go:embed shaders/vert_main.spv
	vertMainSPV []byte
	//go:embed shaders/frag_main.spv
	fragMainSPV []byte
	//go:embed shaders/vert_opaque.spv
	vertOpaqueSPV []byte
	//go:embed shaders/frag_opaque.spv
	fragOpaqueSPV []byte
	//go:embed shaders/vert_path.spv
	vertPathSPV []byte
	//go:embed shaders/frag_path.spv
	fragPathSPV []byte
)
