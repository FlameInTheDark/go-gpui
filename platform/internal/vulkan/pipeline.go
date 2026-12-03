//go:build linux

package vulkan

import (
	"fmt"
	"runtime"
	"unsafe"
)

// blendMode selects the color blend state, matching the D3D11 backend.
type blendMode int

const (
	blendNone     blendMode = iota // opaque pre-pass
	blendStraight                  // SrcAlpha / OneMinusSrcAlpha
	blendPremult                   // One / OneMinusSrcAlpha
)

// createPipelineResources builds the descriptor layout, sampler, shader
// modules and the five graphics pipelines. It requires r.renderPass.
func (r *Renderer) createPipelineResources() error {
	g := r.gpu

	bindings := [9]VkDescriptorSetLayoutBinding{
		{Binding: 0, DescriptorType: DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: ShaderStageVertex | ShaderStageFragment},
		{Binding: 1, DescriptorType: DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: ShaderStageVertex | ShaderStageFragment},
		{Binding: 2, DescriptorType: DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: ShaderStageFragment},
		{Binding: 3, DescriptorType: DescriptorTypeStorageBuffer, DescriptorCount: 1, StageFlags: ShaderStageVertex | ShaderStageFragment},
		{Binding: 4, DescriptorType: DescriptorTypeSampledImage, DescriptorCount: 1, StageFlags: ShaderStageFragment},
		{Binding: 5, DescriptorType: DescriptorTypeSampledImage, DescriptorCount: 1, StageFlags: ShaderStageFragment},
		{Binding: 6, DescriptorType: DescriptorTypeSampledImage, DescriptorCount: 1, StageFlags: ShaderStageFragment},
		{Binding: 7, DescriptorType: DescriptorTypeUniformBufferDynamic, DescriptorCount: 1, StageFlags: ShaderStageVertex | ShaderStageFragment},
		{Binding: 8, DescriptorType: DescriptorTypeSampler, DescriptorCount: 1, StageFlags: ShaderStageFragment},
	}
	layoutInfo := VkDescriptorSetLayoutCreateInfo{
		SType:        StructureTypeDescriptorSetLayoutCreateInfo,
		BindingCount: uint32(len(bindings)),
		PBindings:    &bindings[0],
	}
	if res := vk.createDescriptorSetLayout(g.device, &layoutInfo, nil, &r.descLayout); res != ResultSuccess {
		return fmt.Errorf("vulkan: create descriptor set layout failed (result %d)", res)
	}

	pipelineLayoutInfo := VkPipelineLayoutCreateInfo{
		SType:          StructureTypePipelineLayoutCreateInfo,
		SetLayoutCount: 1,
		PSetLayouts:    &r.descLayout,
	}
	if res := vk.createPipelineLayout(g.device, &pipelineLayoutInfo, nil, &r.pipeLayout); res != ResultSuccess {
		return fmt.Errorf("vulkan: create pipeline layout failed (result %d)", res)
	}

	poolSizes := [4]VkDescriptorPoolSize{
		{Type: DescriptorTypeStorageBuffer, DescriptorCount: 4},
		{Type: DescriptorTypeSampledImage, DescriptorCount: 3},
		{Type: DescriptorTypeUniformBufferDynamic, DescriptorCount: 1},
		{Type: DescriptorTypeSampler, DescriptorCount: 1},
	}
	poolInfo := VkDescriptorPoolCreateInfo{
		SType:         StructureTypeDescriptorPoolCreateInfo,
		MaxSets:       1,
		PoolSizeCount: uint32(len(poolSizes)),
		PPoolSizes:    &poolSizes[0],
	}
	if res := vk.createDescriptorPool(g.device, &poolInfo, nil, &r.descPool); res != ResultSuccess {
		return fmt.Errorf("vulkan: create descriptor pool failed (result %d)", res)
	}
	allocInfo := VkDescriptorSetAllocateInfo{
		SType:              StructureTypeDescriptorSetAllocateInfo,
		DescriptorPool:     r.descPool,
		DescriptorSetCount: 1,
		PSetLayouts:        &r.descLayout,
	}
	if res := vk.allocateDescriptorSets(g.device, &allocInfo, &r.descSet); res != ResultSuccess {
		return fmt.Errorf("vulkan: allocate descriptor set failed (result %d)", res)
	}

	samplerInfo := VkSamplerCreateInfo{
		SType:        StructureTypeSamplerCreateInfo,
		MagFilter:    FilterLinear,
		MinFilter:    FilterLinear,
		MipmapMode:   SamplerMipmapModeNearest,
		AddressModeU: SamplerAddressModeClampToEdge,
		AddressModeV: SamplerAddressModeClampToEdge,
		AddressModeW: SamplerAddressModeClampToEdge,
		MinLod:       0,
		MaxLod:       0,
		BorderColor:  BorderColorFloatTransparentBlack,
	}
	if res := vk.createSampler(g.device, &samplerInfo, nil, &r.sampler); res != ResultSuccess {
		return fmt.Errorf("vulkan: create sampler failed (result %d)", res)
	}

	vsMain, err := r.createShaderModule(vertMainSPV)
	if err != nil {
		return err
	}
	fsMain, err := r.createShaderModule(fragMainSPV)
	if err != nil {
		return err
	}
	vsOpaque, err := r.createShaderModule(vertOpaqueSPV)
	if err != nil {
		return err
	}
	fsOpaque, err := r.createShaderModule(fragOpaqueSPV)
	if err != nil {
		return err
	}
	vsPath, err := r.createShaderModule(vertPathSPV)
	if err != nil {
		return err
	}
	fsPath, err := r.createShaderModule(fragPathSPV)
	if err != nil {
		return err
	}
	// Shader modules are reference-counted by the pipelines; release our
	// handles once every pipeline exists.
	defer func() {
		for _, m := range []ShaderModule{vsMain, fsMain, vsOpaque, fsOpaque, vsPath, fsPath} {
			vk.destroyShaderModule(g.device, m, nil)
		}
	}()

	if r.pipeOpaque, err = r.createPipeline(vsOpaque, "vsOpaqueQuad", fsOpaque, "psOpaqueQuad", true, blendNone); err != nil {
		return err
	}
	if r.pipeUber[0], err = r.createPipeline(vsMain, "vsMain", fsMain, "psMain", false, blendStraight); err != nil {
		return err
	}
	if r.pipeUber[1], err = r.createPipeline(vsMain, "vsMain", fsMain, "psMain", false, blendPremult); err != nil {
		return err
	}
	if r.pipePath[0], err = r.createPipeline(vsPath, "vsPathTile", fsPath, "psPathTile", false, blendStraight); err != nil {
		return err
	}
	if r.pipePath[1], err = r.createPipeline(vsPath, "vsPathTile", fsPath, "psPathTile", false, blendPremult); err != nil {
		return err
	}
	r.descDirty = true
	return nil
}

func (r *Renderer) createShaderModule(spv []byte) (ShaderModule, error) {
	if len(spv) == 0 || len(spv)%4 != 0 {
		return 0, fmt.Errorf("vulkan: invalid SPIR-V module (%d bytes)", len(spv))
	}
	info := VkShaderModuleCreateInfo{
		SType:    StructureTypeShaderModuleCreateInfo,
		CodeSize: uintptr(len(spv)),
		PCode:    (*uint32)(unsafe.Pointer(&spv[0])),
	}
	var m ShaderModule
	if res := vk.createShaderModule(r.gpu.device, &info, nil, &m); res != ResultSuccess {
		return 0, fmt.Errorf("vulkan: vkCreateShaderModule failed (result %d)", res)
	}
	return m, nil
}

func (r *Renderer) createPipeline(vs ShaderModule, vsEntry string, fs ShaderModule, fsEntry string, depthWrite bool, mode blendMode) (Pipeline, error) {
	g := r.gpu
	// glslang keeps the HLSL function name as the SPIR-V entry point (the
	// modules are compiled with -e vsMain and friends), not "main".
	vsName := cString(vsEntry)
	fsName := cString(fsEntry)
	stages := [2]VkPipelineShaderStageCreateInfo{
		{SType: StructureTypePipelineShaderStageCreateInfo, Stage: ShaderStageVertex, Module: vs, PName: vsName},
		{SType: StructureTypePipelineShaderStageCreateInfo, Stage: ShaderStageFragment, Module: fs, PName: fsName},
	}

	binding := VkVertexInputBindingDescription{Binding: 0, Stride: 8, InputRate: 0}
	attribute := VkVertexInputAttributeDescription{Location: 0, Binding: 0, Format: FormatR32G32Sfloat, Offset: 0}
	vertexInput := VkPipelineVertexInputStateCreateInfo{
		SType:                           StructureTypePipelineVertexInputStateInfo,
		VertexBindingDescriptionCount:   1,
		PVertexBindingDescriptions:      &binding,
		VertexAttributeDescriptionCount: 1,
		PVertexAttributeDescriptions:    &attribute,
	}
	inputAssembly := VkPipelineInputAssemblyStateCreateInfo{
		SType:    StructureTypePipelineInputAssemblyStateInfo,
		Topology: PrimitiveTopologyTriangleStrip,
	}
	viewportState := VkPipelineViewportStateCreateInfo{
		SType:         StructureTypePipelineViewportStateInfo,
		ViewportCount: 1,
		ScissorCount:  1,
	}
	raster := VkPipelineRasterizationStateCreateInfo{
		SType:           StructureTypePipelineRasterizationStateInfo,
		PolygonMode:     PolygonModeFill,
		CullMode:        CullModeNone,
		FrontFace:       FrontFaceClockwise,
		DepthBiasEnable: 0,
		LineWidth:       1,
	}
	multisample := VkPipelineMultisampleStateCreateInfo{
		SType:                StructureTypePipelineMultisampleStateInfo,
		RasterizationSamples: SampleCount1,
	}
	depthStencil := VkPipelineDepthStencilStateCreateInfo{
		SType:           StructureTypePipelineDepthStencilStateInfo,
		DepthTestEnable: 1,
		DepthCompareOp:  CompareOpGreater,
	}
	if depthWrite {
		depthStencil.DepthWriteEnable = 1
	}

	attachment := VkPipelineColorBlendAttachmentState{
		ColorWriteMask: ColorComponentAll,
	}
	switch mode {
	case blendStraight:
		attachment.BlendEnable = 1
		attachment.SrcColorBlendFactor = BlendFactorSrcAlpha
		attachment.DstColorBlendFactor = BlendFactorOneMinusSrcAlpha
		attachment.ColorBlendOp = BlendOpAdd
		attachment.SrcAlphaBlendFactor = BlendFactorOne
		attachment.DstAlphaBlendFactor = BlendFactorOneMinusSrcAlpha
		attachment.AlphaBlendOp = BlendOpAdd
	case blendPremult:
		attachment.BlendEnable = 1
		attachment.SrcColorBlendFactor = BlendFactorOne
		attachment.DstColorBlendFactor = BlendFactorOneMinusSrcAlpha
		attachment.ColorBlendOp = BlendOpAdd
		attachment.SrcAlphaBlendFactor = BlendFactorOne
		attachment.DstAlphaBlendFactor = BlendFactorOneMinusSrcAlpha
		attachment.AlphaBlendOp = BlendOpAdd
	}
	colorBlend := VkPipelineColorBlendStateCreateInfo{
		SType:           StructureTypePipelineColorBlendStateInfo,
		AttachmentCount: 1,
		PAttachments:    &attachment,
	}
	dynamicStates := [2]int32{DynamicStateViewport, DynamicStateScissor}
	dynamic := VkPipelineDynamicStateCreateInfo{
		SType:             StructureTypePipelineDynamicStateInfo,
		DynamicStateCount: uint32(len(dynamicStates)),
		PDynamicStates:    &dynamicStates[0],
	}

	info := VkGraphicsPipelineCreateInfo{
		SType:               StructureTypeGraphicsPipelineCreateInfo,
		StageCount:          uint32(len(stages)),
		PStages:             &stages[0],
		PVertexInputState:   &vertexInput,
		PInputAssemblyState: &inputAssembly,
		PViewportState:      &viewportState,
		PRasterizationState: &raster,
		PMultisampleState:   &multisample,
		PDepthStencilState:  &depthStencil,
		PColorBlendState:    &colorBlend,
		PDynamicState:       &dynamic,
		Layout:              r.pipeLayout,
		RenderPass:          r.renderPass,
		Subpass:             0,
		BasePipelineHandle:  0,
		BasePipelineIndex:   -1,
	}
	var p Pipeline
	if res := vk.createGraphicsPipelines(g.device, 0, 1, &info, nil, &p); res != ResultSuccess {
		return 0, fmt.Errorf("vulkan: vkCreateGraphicsPipelines failed (result %d)", res)
	}
	runtime.KeepAlive(vsName)
	runtime.KeepAlive(fsName)
	return p, nil
}
