// Package vulkan is a minimal pure-Go binding to the system Vulkan loader.
//
// It loads libvulkan.so with purego and exposes only the entry points the
// Linux presentation backends need. There is no cgo dependency: every call
// goes through a function pointer resolved at runtime.
//
// The declarations in this file are plain data and build on every platform,
// so the layout tests can pin them against their C sizes on any host. Only
// the loader, the X11 surface helper and the renderer are Linux-only.
package vulkan

import "unsafe"

// VkResult values used by this package.
const (
	ResultSuccess                  int32 = 0
	ResultNotReady                 int32 = 1
	ResultTimeout                  int32 = 2
	ResultSuboptimalKHR            int32 = 1000001003
	ResultErrorOutOfDateKHR        int32 = -1000001004
	ResultErrorSurfaceLostKHR      int32 = -1000000000
	ResultErrorDeviceLost          int32 = -4
	ResultErrorInitializationFail  int32 = -3
	ResultErrorExtensionNotPresent int32 = -7
)

// VkStructureType values for the structures in this package.
const (
	StructureTypeApplicationInfo                int32 = 0
	StructureTypeInstanceCreateInfo             int32 = 1
	StructureTypeDeviceQueueCreateInfo          int32 = 2
	StructureTypeDeviceCreateInfo               int32 = 3
	StructureTypeSubmitInfo                     int32 = 4
	StructureTypeMemoryAllocateInfo             int32 = 5
	StructureTypeFenceCreateInfo                int32 = 8
	StructureTypeSemaphoreCreateInfo            int32 = 9
	StructureTypeBufferCreateInfo               int32 = 12
	StructureTypeImageCreateInfo                int32 = 14
	StructureTypeImageViewCreateInfo            int32 = 15
	StructureTypeShaderModuleCreateInfo         int32 = 16
	StructureTypePipelineShaderStageCreateInfo  int32 = 18
	StructureTypePipelineVertexInputStateInfo   int32 = 19
	StructureTypePipelineInputAssemblyStateInfo int32 = 20
	StructureTypePipelineViewportStateInfo      int32 = 22
	StructureTypePipelineRasterizationStateInfo int32 = 23
	StructureTypePipelineMultisampleStateInfo   int32 = 24
	StructureTypePipelineDepthStencilStateInfo  int32 = 25
	StructureTypePipelineColorBlendStateInfo    int32 = 26
	StructureTypePipelineDynamicStateInfo       int32 = 27
	StructureTypeGraphicsPipelineCreateInfo     int32 = 28
	StructureTypePipelineLayoutCreateInfo       int32 = 30
	StructureTypeSamplerCreateInfo              int32 = 31
	StructureTypeDescriptorSetLayoutCreateInfo  int32 = 32
	StructureTypeDescriptorPoolCreateInfo       int32 = 33
	StructureTypeDescriptorSetAllocateInfo      int32 = 34
	StructureTypeWriteDescriptorSet             int32 = 35
	StructureTypeFramebufferCreateInfo          int32 = 37
	StructureTypeRenderPassCreateInfo           int32 = 38
	StructureTypeCommandPoolCreateInfo          int32 = 39
	StructureTypeCommandBufferAllocateInfo      int32 = 40
	StructureTypeCommandBufferBeginInfo         int32 = 42
	StructureTypeRenderPassBeginInfo            int32 = 43
	StructureTypeImageMemoryBarrier             int32 = 45

	StructureTypeXlibSurfaceCreateInfoKHR    int32 = 1000004000
	StructureTypeWaylandSurfaceCreateInfoKHR int32 = 1000006000
	StructureTypeSwapchainCreateInfoKHR      int32 = 1000001000
	StructureTypePresentInfoKHR              int32 = 1000001002
)

// VkFormat values used by this package.
const (
	FormatUndefined     int32 = 0
	FormatR8Unorm       int32 = 9
	FormatR8G8B8A8Unorm int32 = 37
	FormatR8G8B8A8Srgb  int32 = 43
	FormatB8G8R8A8Unorm int32 = 44
	FormatB8G8R8A8Srgb  int32 = 50
	FormatD16Unorm      int32 = 124
	FormatD32Sfloat     int32 = 126
	FormatD24UnormS8    int32 = 129
	FormatR32G32Sfloat  int32 = 103
)

// VkImageType / VkImageViewType values.
const (
	ImageType2D          int32 = 1
	ImageViewType2D      int32 = 1
	ImageViewType2DArray int32 = 5
)

// VkSampleCountFlagBits.
const SampleCount1 uint32 = 1

// VkImageTiling.
const (
	ImageTilingOptimal int32 = 0
	ImageTilingLinear  int32 = 1
)

// VkImageLayout.
const (
	ImageLayoutUndefined                     int32 = 0
	ImageLayoutGeneral                       int32 = 1
	ImageLayoutColorAttachmentOptimal        int32 = 2
	ImageLayoutDepthStencilAttachmentOptimal int32 = 3
	ImageLayoutShaderReadOnlyOptimal         int32 = 5
	ImageLayoutTransferSrcOptimal            int32 = 6
	ImageLayoutTransferDstOptimal            int32 = 7
	ImageLayoutPresentSrcKHR                 int32 = 1000001002
)

// VkAccessFlagBits.
const (
	AccessShaderRead                  uint32 = 0x00000020
	AccessColorAttachmentWrite        uint32 = 0x00000100
	AccessDepthStencilAttachmentWrite uint32 = 0x00000400
	AccessTransferRead                uint32 = 0x00000800
	AccessTransferWrite               uint32 = 0x00001000
	AccessHostWrite                   uint32 = 0x00004000
	AccessMemoryRead                  uint32 = 0x00008000
	AccessMemoryWrite                 uint32 = 0x00010000
)

// VkPipelineStageFlagBits.
const (
	PipelineStageTopOfPipe             uint32 = 0x00000001
	PipelineStageVertexShader          uint32 = 0x00000008
	PipelineStageFragmentShader        uint32 = 0x00000080
	PipelineStageEarlyFragmentTests    uint32 = 0x00000100
	PipelineStageLateFragmentTests     uint32 = 0x00000200
	PipelineStageColorAttachmentOutput uint32 = 0x00000400
	PipelineStageTransfer              uint32 = 0x00001000
	PipelineStageBottomOfPipe          uint32 = 0x00002000
	PipelineStageAllGraphics           uint32 = 0x00008000
	PipelineStageAllCommands           uint32 = 0x00010000
)

// VkQueueFlagBits.
const QueueGraphics uint32 = 0x00000001

// VkBufferUsageFlagBits.
const (
	BufferUsageTransferSrc   uint32 = 0x0001
	BufferUsageTransferDst   uint32 = 0x0002
	BufferUsageUniformBuffer uint32 = 0x0010
	BufferUsageStorageBuffer uint32 = 0x0020
	BufferUsageVertexBuffer  uint32 = 0x0080
)

// VkImageUsageFlagBits.
const (
	ImageUsageTransferSrc     uint32 = 0x0001
	ImageUsageTransferDst     uint32 = 0x0002
	ImageUsageSampled         uint32 = 0x0004
	ImageUsageColorAttachment uint32 = 0x0010
	ImageUsageDepthStencil    uint32 = 0x0020
)

// VkSharingMode.
const (
	SharingModeExclusive  int32 = 0
	SharingModeConcurrent int32 = 1
)

// VkMemoryPropertyFlagBits.
const (
	MemoryPropertyDeviceLocal  uint32 = 0x0001
	MemoryPropertyHostVisible  uint32 = 0x0002
	MemoryPropertyHostCoherent uint32 = 0x0004
	MemoryPropertyHostCached   uint32 = 0x0008
)

// VkImageAspectFlagBits.
const (
	ImageAspectColor   uint32 = 0x0001
	ImageAspectDepth   uint32 = 0x0002
	ImageAspectStencil uint32 = 0x0004
)

// VkDescriptorType.
const (
	DescriptorTypeSampler              int32 = 0
	DescriptorTypeCombinedImageSampler int32 = 1
	DescriptorTypeSampledImage         int32 = 2
	DescriptorTypeUniformBuffer        int32 = 6
	DescriptorTypeStorageBuffer        int32 = 7
	DescriptorTypeUniformBufferDynamic int32 = 8
)

// VkShaderStageFlagBits.
const (
	ShaderStageVertex   uint32 = 0x00000001
	ShaderStageFragment uint32 = 0x00000010
)

// VkPipelineBindPoint.
const (
	PipelineBindPointGraphics int32 = 0
)

// VkPrimitiveTopology.
const (
	PrimitiveTopologyTriangleStrip int32 = 4
)

// VkPolygonMode / VkCullModeFlagBits / VkFrontFace.
const (
	PolygonModeFill    int32  = 0
	CullModeNone       uint32 = 0
	FrontFaceClockwise int32  = 1
)

// VkCompareOp. Note this differs from D3D11: GREATER is 4, not 5.
const (
	CompareOpNever        int32 = 0
	CompareOpLess         int32 = 1
	CompareOpEqual        int32 = 2
	CompareOpLessOrEqual  int32 = 3
	CompareOpGreater      int32 = 4
	CompareOpNotEqual     int32 = 5
	CompareOpGreaterEqual int32 = 6
	CompareOpAlways       int32 = 7
)

// VkBlendFactor.
const (
	BlendFactorZero             int32 = 0
	BlendFactorOne              int32 = 1
	BlendFactorSrcAlpha         int32 = 4
	BlendFactorOneMinusSrcAlpha int32 = 5
)

// VkBlendOp.
const (
	BlendOpAdd int32 = 0
)

// VkColorComponentFlagBits.
const ColorComponentAll uint32 = 0x0000000F

// VkAttachmentLoadOp / VkAttachmentStoreOp.
const (
	AttachmentLoadOpClear     int32 = 1
	AttachmentLoadOpDontCare  int32 = 2
	AttachmentStoreOpStore    int32 = 0
	AttachmentStoreOpDontCare int32 = 1
)

// VkCommandPoolCreateFlagBits.
const (
	CommandPoolCreateResetCommandBuffer uint32 = 0x0002
)

// VkCommandBufferLevel.
const CommandBufferLevelPrimary int32 = 0

// VkCommandBufferUsageFlagBits.
const CommandBufferUsageOneTimeSubmit uint32 = 0x0001

// VkSubpassContents / special queue family index.
const (
	SubpassContentsInline int32 = 0
	// QueueFamilyIgnored is VK_QUEUE_FAMILY_IGNORED, used by layout
	// transitions that do not transfer ownership.
	QueueFamilyIgnored uint32 = 0xFFFFFFFF
)

// VkFenceCreateFlagBits.
const FenceCreateSignaled uint32 = 0x0001

// VkFilter / VkSamplerMipmapMode / VkSamplerAddressMode.
const (
	FilterLinear                     int32 = 1
	SamplerMipmapModeNearest         int32 = 0
	SamplerAddressModeClampToEdge    int32 = 2
	BorderColorFloatTransparentBlack int32 = 0
)

// VkDynamicState.
const (
	DynamicStateViewport int32 = 0
	DynamicStateScissor  int32 = 1
)

// VkColorSpaceKHR.
const ColorSpaceSrgbNonlinear int32 = 0

// VkSurfaceTransformFlagBitsKHR.
const SurfaceTransformIdentity uint32 = 0x0001

// VkCompositeAlphaFlagBitsKHR.
const (
	CompositeAlphaOpaque        uint32 = 0x0001
	CompositeAlphaPreMultiplied uint32 = 0x0002
)

// VkPresentModeKHR.
const (
	PresentModeImmediate int32 = 0
	PresentModeMailbox   int32 = 1
	PresentModeFifo      int32 = 2
)

// MakeVersion assembles a Vulkan API version.
func MakeVersion(major, minor, patch uint32) uint32 {
	return (major << 22) | (minor << 12) | patch
}

// VersionMajor extracts the major part of a Vulkan version.
func VersionMajor(v uint32) uint32 { return v >> 22 }

// VersionMinor extracts the minor part of a Vulkan version.
func VersionMinor(v uint32) uint32 { return (v >> 12) & 0x3ff }

// Handle types. Vulkan handles are opaque pointers; uintptr keeps them out of
// the garbage collector's view.
type (
	Instance            uintptr
	PhysicalDevice      uintptr
	Device              uintptr
	Queue               uintptr
	Surface             uintptr
	Swapchain           uintptr
	CommandPool         uintptr
	CommandBuffer       uintptr
	Fence               uintptr
	Semaphore           uintptr
	Buffer              uintptr
	Image               uintptr
	ImageView           uintptr
	ShaderModule        uintptr
	RenderPass          uintptr
	Pipeline            uintptr
	PipelineLayout      uintptr
	DescriptorSetLayout uintptr
	DescriptorPool      uintptr
	DescriptorSet       uintptr
	Sampler             uintptr
)

// VkExtent2D is a width/height pair.
type VkExtent2D struct {
	Width  uint32
	Height uint32
}

// VkExtent3D is a width/height/depth triple.
type VkExtent3D struct {
	Width  uint32
	Height uint32
	Depth  uint32
}

// VkOffset2D is a signed 2D offset.
type VkOffset2D struct {
	X int32
	Y int32
}

// VkOffset3D is a signed 3D offset.
type VkOffset3D struct {
	X int32
	Y int32
	Z int32
}

// VkRect2D is an offset plus extent.
type VkRect2D struct {
	Offset VkOffset2D
	Extent VkExtent2D
}

// VkViewport maps clip space to a framebuffer rectangle.
type VkViewport struct {
	X        float32
	Y        float32
	Width    float32
	Height   float32
	MinDepth float32
	MaxDepth float32
}

// VkApplicationInfo carries the application name and API version.
type VkApplicationInfo struct {
	SType              int32
	PNext              unsafe.Pointer
	PApplicationName   *byte
	ApplicationVersion uint32
	PEngineName        *byte
	EngineVersion      uint32
	APIVersion         uint32
}

// VkInstanceCreateInfo configures instance creation.
type VkInstanceCreateInfo struct {
	SType                   int32
	PNext                   unsafe.Pointer
	Flags                   uint32
	PApplicationInfo        *VkApplicationInfo
	EnabledLayerCount       uint32
	PPEnabledLayerNames     **byte
	EnabledExtensionCount   uint32
	PPEnabledExtensionNames **byte
}

// VkQueueFamilyProperties describes one queue family.
type VkQueueFamilyProperties struct {
	QueueFlags                  uint32
	QueueCount                  uint32
	TimestampValidBits          uint32
	MinImageTransferGranularity VkExtent3D
}

// VkDeviceQueueCreateInfo requests queue(s) from one family.
type VkDeviceQueueCreateInfo struct {
	SType            int32
	PNext            unsafe.Pointer
	Flags            uint32
	QueueFamilyIndex uint32
	QueueCount       uint32
	PQueuePriorities *float32
}

// VkDeviceCreateInfo configures logical device creation.
type VkDeviceCreateInfo struct {
	SType                   int32
	PNext                   unsafe.Pointer
	Flags                   uint32
	QueueCreateInfoCount    uint32
	PQueueCreateInfos       *VkDeviceQueueCreateInfo
	EnabledLayerCount       uint32
	PPEnabledLayerNames     **byte
	EnabledExtensionCount   uint32
	PPEnabledExtensionNames **byte
	PEnabledFeatures        unsafe.Pointer
}

// VkXlibSurfaceCreateInfoKHR configures an X11 (Xlib) surface.
type VkXlibSurfaceCreateInfoKHR struct {
	SType  int32
	PNext  unsafe.Pointer
	Flags  uint32
	Dpy    uintptr
	Window uintptr
}

// VkWaylandSurfaceCreateInfoKHR configures a Wayland surface. Display and
// Surface are the wl_display* and wl_surface* owned by the Wayland platform.
type VkWaylandSurfaceCreateInfoKHR struct {
	SType   int32
	PNext   unsafe.Pointer
	Flags   uint32
	Display uintptr
	Surface uintptr
}

// VkSurfaceCapabilitiesKHR reports what a surface can do.
type VkSurfaceCapabilitiesKHR struct {
	MinImageCount           uint32
	MaxImageCount           uint32
	CurrentExtent           VkExtent2D
	MinImageExtent          VkExtent2D
	MaxImageExtent          VkExtent2D
	MaxImageArrayLayers     uint32
	SupportedTransforms     uint32
	CurrentTransform        int32
	SupportedCompositeAlpha uint32
	SupportedUsageFlags     uint32
}

// VkSurfaceFormatKHR is one supported format/color-space pair.
type VkSurfaceFormatKHR struct {
	Format     int32
	ColorSpace int32
}

// VkSwapchainCreateInfoKHR configures swapchain creation.
type VkSwapchainCreateInfoKHR struct {
	SType                 int32
	PNext                 unsafe.Pointer
	Flags                 uint32
	Surface               Surface
	MinImageCount         uint32
	ImageFormat           int32
	ImageColorSpace       int32
	ImageExtent           VkExtent2D
	ImageArrayLayers      uint32
	ImageUsage            uint32
	ImageSharingMode      int32
	QueueFamilyIndexCount uint32
	PQueueFamilyIndices   *uint32
	PreTransform          int32
	CompositeAlpha        int32
	PresentMode           int32
	Clipped               uint32
	OldSwapchain          Swapchain
}

// VkImageCreateInfo configures image creation.
type VkImageCreateInfo struct {
	SType                 int32
	PNext                 unsafe.Pointer
	Flags                 uint32
	ImageType             int32
	Format                int32
	Extent                VkExtent3D
	MipLevels             uint32
	ArrayLayers           uint32
	Samples               uint32
	Tiling                int32
	Usage                 uint32
	SharingMode           int32
	QueueFamilyIndexCount uint32
	PQueueFamilyIndices   *uint32
	InitialLayout         int32
}

// VkImageSubresourceRange selects mip levels and array layers.
type VkImageSubresourceRange struct {
	AspectMask     uint32
	BaseMipLevel   uint32
	LevelCount     uint32
	BaseArrayLayer uint32
	LayerCount     uint32
}

// VkComponentMapping controls channel swizzling.
type VkComponentMapping struct {
	R int32
	G int32
	B int32
	A int32
}

// VkFormatFeatureFlagBits.
const FormatFeatureDepthStencilAttachment uint32 = 0x200

// VkFormatProperties reports which features a format supports.
type VkFormatProperties struct {
	LinearTilingFeatures  uint32
	OptimalTilingFeatures uint32
	BufferFeatures        uint32
}

// VkImageViewCreateInfo configures image view creation.
type VkImageViewCreateInfo struct {
	SType            int32
	PNext            unsafe.Pointer
	Flags            uint32
	Image            Image
	ViewType         int32
	Format           int32
	Components       VkComponentMapping
	SubresourceRange VkImageSubresourceRange
}

// VkBufferCreateInfo configures buffer creation.
type VkBufferCreateInfo struct {
	SType                 int32
	PNext                 unsafe.Pointer
	Flags                 uint32
	Size                  uint64
	Usage                 uint32
	SharingMode           int32
	QueueFamilyIndexCount uint32
	PQueueFamilyIndices   *uint32
}

// VkMemoryRequirements reports a resource's memory needs.
type VkMemoryRequirements struct {
	Size           uint64
	Alignment      uint64
	MemoryTypeBits uint32
}

// VkMemoryAllocateInfo configures memory allocation.
type VkMemoryAllocateInfo struct {
	SType           int32
	PNext           unsafe.Pointer
	AllocationSize  uint64
	MemoryTypeIndex uint32
}

// VkMemoryType is one entry of VkPhysicalDeviceMemoryProperties.
type VkMemoryType struct {
	PropertyFlags uint32
	HeapIndex     uint32
}

// VkMemoryHeap is one memory heap.
type VkMemoryHeap struct {
	Size  uint64
	Flags uint32
}

// VkPhysicalDeviceMemoryProperties describes the device's memory pools.
type VkPhysicalDeviceMemoryProperties struct {
	MemoryTypeCount uint32
	MemoryTypes     [32]VkMemoryType
	MemoryHeapCount uint32
	MemoryHeaps     [16]VkMemoryHeap
}

// VkImageMemoryBarrier is a layout/ownership transition for one image.
type VkImageMemoryBarrier struct {
	SType               int32
	PNext               unsafe.Pointer
	SrcAccessMask       uint32
	DstAccessMask       uint32
	OldLayout           int32
	NewLayout           int32
	SrcQueueFamilyIndex uint32
	DstQueueFamilyIndex uint32
	Image               Image
	SubresourceRange    VkImageSubresourceRange
}

// VkImageSubresourceLayers selects mip levels and array layers for a copy.
type VkImageSubresourceLayers struct {
	AspectMask     uint32
	MipLevel       uint32
	BaseArrayLayer uint32
	LayerCount     uint32
}

// VkBufferImageCopy describes one buffer-to-image copy.
type VkBufferImageCopy struct {
	BufferOffset      uint64
	BufferRowLength   uint32
	BufferImageHeight uint32
	ImageSubresource  VkImageSubresourceLayers
	ImageOffset       VkOffset3D
	ImageExtent       VkExtent3D
}

// VkShaderModuleCreateInfo carries a SPIR-V module.
type VkShaderModuleCreateInfo struct {
	SType    int32
	PNext    unsafe.Pointer
	Flags    uint32
	CodeSize uintptr
	PCode    *uint32
}

// VkPipelineShaderStageCreateInfo selects one entry point.
type VkPipelineShaderStageCreateInfo struct {
	SType               int32
	PNext               unsafe.Pointer
	Flags               uint32
	Stage               uint32
	Module              ShaderModule
	PName               *byte
	PSpecializationInfo unsafe.Pointer
}

// VkVertexInputBindingDescription describes one vertex buffer binding.
type VkVertexInputBindingDescription struct {
	Binding   uint32
	Stride    uint32
	InputRate uint32
}

// VkVertexInputAttributeDescription describes one vertex attribute.
type VkVertexInputAttributeDescription struct {
	Location uint32
	Binding  uint32
	Format   int32
	Offset   uint32
}

// VkPipelineVertexInputStateCreateInfo configures vertex fetch.
type VkPipelineVertexInputStateCreateInfo struct {
	SType                           int32
	PNext                           unsafe.Pointer
	Flags                           uint32
	VertexBindingDescriptionCount   uint32
	PVertexBindingDescriptions      *VkVertexInputBindingDescription
	VertexAttributeDescriptionCount uint32
	PVertexAttributeDescriptions    *VkVertexInputAttributeDescription
}

// VkPipelineInputAssemblyStateCreateInfo configures primitive assembly.
type VkPipelineInputAssemblyStateCreateInfo struct {
	SType                  int32
	PNext                  unsafe.Pointer
	Flags                  uint32
	Topology               int32
	PrimitiveRestartEnable uint32
}

// VkPipelineViewportStateCreateInfo configures the viewport stage.
type VkPipelineViewportStateCreateInfo struct {
	SType         int32
	PNext         unsafe.Pointer
	Flags         uint32
	ViewportCount uint32
	PViewports    *VkViewport
	ScissorCount  uint32
	PScissors     *VkRect2D
}

// VkPipelineRasterizationStateCreateInfo configures rasterization.
type VkPipelineRasterizationStateCreateInfo struct {
	SType                   int32
	PNext                   unsafe.Pointer
	Flags                   uint32
	DepthClampEnable        uint32
	RasterizerDiscardEnable uint32
	PolygonMode             int32
	CullMode                uint32
	FrontFace               int32
	DepthBiasEnable         uint32
	DepthBiasConstantFactor float32
	DepthBiasClamp          float32
	DepthBiasSlopeFactor    float32
	LineWidth               float32
}

// VkPipelineMultisampleStateCreateInfo configures multisampling.
type VkPipelineMultisampleStateCreateInfo struct {
	SType                 int32
	PNext                 unsafe.Pointer
	Flags                 uint32
	RasterizationSamples  uint32
	SampleShadingEnable   uint32
	MinSampleShading      float32
	PSampleMask           *uint32
	AlphaToCoverageEnable uint32
	AlphaToOneEnable      uint32
}

// VkStencilOpState is one face of the stencil state.
type VkStencilOpState struct {
	FailOp      int32
	PassOp      int32
	DepthFailOp int32
	CompareOp   int32
	CompareMask uint32
	WriteMask   uint32
	Reference   uint32
}

// VkPipelineDepthStencilStateCreateInfo configures depth/stencil.
type VkPipelineDepthStencilStateCreateInfo struct {
	SType                 int32
	PNext                 unsafe.Pointer
	Flags                 uint32
	DepthTestEnable       uint32
	DepthWriteEnable      uint32
	DepthCompareOp        int32
	DepthBoundsTestEnable uint32
	StencilTestEnable     uint32
	Front                 VkStencilOpState
	Back                  VkStencilOpState
	MinDepthBounds        float32
	MaxDepthBounds        float32
}

// VkPipelineColorBlendAttachmentState is the blend state for one target.
type VkPipelineColorBlendAttachmentState struct {
	BlendEnable         uint32
	SrcColorBlendFactor int32
	DstColorBlendFactor int32
	ColorBlendOp        int32
	SrcAlphaBlendFactor int32
	DstAlphaBlendFactor int32
	AlphaBlendOp        int32
	ColorWriteMask      uint32
}

// VkPipelineColorBlendStateCreateInfo configures blending.
type VkPipelineColorBlendStateCreateInfo struct {
	SType           int32
	PNext           unsafe.Pointer
	Flags           uint32
	LogicOpEnable   uint32
	LogicOp         int32
	AttachmentCount uint32
	PAttachments    *VkPipelineColorBlendAttachmentState
	BlendConstants  [4]float32
}

// VkPipelineDynamicStateCreateInfo lists dynamic pipeline state.
type VkPipelineDynamicStateCreateInfo struct {
	SType             int32
	PNext             unsafe.Pointer
	Flags             uint32
	DynamicStateCount uint32
	PDynamicStates    *int32
}

// VkGraphicsPipelineCreateInfo configures a graphics pipeline.
type VkGraphicsPipelineCreateInfo struct {
	SType               int32
	PNext               unsafe.Pointer
	Flags               uint32
	StageCount          uint32
	PStages             *VkPipelineShaderStageCreateInfo
	PVertexInputState   *VkPipelineVertexInputStateCreateInfo
	PInputAssemblyState *VkPipelineInputAssemblyStateCreateInfo
	PTessellationState  unsafe.Pointer
	PViewportState      *VkPipelineViewportStateCreateInfo
	PRasterizationState *VkPipelineRasterizationStateCreateInfo
	PMultisampleState   *VkPipelineMultisampleStateCreateInfo
	PDepthStencilState  *VkPipelineDepthStencilStateCreateInfo
	PColorBlendState    *VkPipelineColorBlendStateCreateInfo
	PDynamicState       *VkPipelineDynamicStateCreateInfo
	Layout              PipelineLayout
	RenderPass          RenderPass
	Subpass             uint32
	BasePipelineHandle  Pipeline
	BasePipelineIndex   int32
}

// VkDescriptorSetLayoutBinding declares one descriptor binding.
type VkDescriptorSetLayoutBinding struct {
	Binding            uint32
	DescriptorType     int32
	DescriptorCount    uint32
	StageFlags         uint32
	PImmutableSamplers *Sampler
}

// VkDescriptorSetLayoutCreateInfo configures a descriptor set layout.
type VkDescriptorSetLayoutCreateInfo struct {
	SType        int32
	PNext        unsafe.Pointer
	Flags        uint32
	BindingCount uint32
	PBindings    *VkDescriptorSetLayoutBinding
}

// VkPipelineLayoutCreateInfo configures a pipeline layout.
type VkPipelineLayoutCreateInfo struct {
	SType                  int32
	PNext                  unsafe.Pointer
	Flags                  uint32
	SetLayoutCount         uint32
	PSetLayouts            *DescriptorSetLayout
	PushConstantRangeCount uint32
	PPushConstantRanges    unsafe.Pointer
}

// VkDescriptorPoolSize declares one descriptor type count.
type VkDescriptorPoolSize struct {
	Type            int32
	DescriptorCount uint32
}

// VkDescriptorPoolCreateInfo configures a descriptor pool.
type VkDescriptorPoolCreateInfo struct {
	SType         int32
	PNext         unsafe.Pointer
	Flags         uint32
	MaxSets       uint32
	PoolSizeCount uint32
	PPoolSizes    *VkDescriptorPoolSize
}

// VkDescriptorSetAllocateInfo requests descriptor sets.
type VkDescriptorSetAllocateInfo struct {
	SType              int32
	PNext              unsafe.Pointer
	DescriptorPool     DescriptorPool
	DescriptorSetCount uint32
	PSetLayouts        *DescriptorSetLayout
}

// VkDescriptorImageInfo describes an image or sampler descriptor.
type VkDescriptorImageInfo struct {
	Sampler     Sampler
	ImageView   ImageView
	ImageLayout int32
}

// VkDescriptorBufferInfo describes a buffer descriptor.
type VkDescriptorBufferInfo struct {
	Buffer Buffer
	Offset uint64
	Range  uint64
}

// VkWriteDescriptorSet updates one descriptor binding.
type VkWriteDescriptorSet struct {
	SType            int32
	PNext            unsafe.Pointer
	DstSet           DescriptorSet
	DstBinding       uint32
	DstArrayElement  uint32
	DescriptorCount  uint32
	DescriptorType   int32
	PImageInfo       *VkDescriptorImageInfo
	PBufferInfo      *VkDescriptorBufferInfo
	PTexelBufferView unsafe.Pointer
}

// VkSamplerCreateInfo configures a sampler.
type VkSamplerCreateInfo struct {
	SType                   int32
	PNext                   unsafe.Pointer
	Flags                   uint32
	MagFilter               int32
	MinFilter               int32
	MipmapMode              int32
	AddressModeU            int32
	AddressModeV            int32
	AddressModeW            int32
	MipLodBias              float32
	AnisotropyEnable        uint32
	MaxAnisotropy           float32
	CompareEnable           uint32
	CompareOp               int32
	MinLod                  float32
	MaxLod                  float32
	BorderColor             int32
	UnnormalizedCoordinates uint32
}

// VkAttachmentDescription describes one render pass attachment.
type VkAttachmentDescription struct {
	Flags          uint32
	Format         int32
	Samples        uint32
	LoadOp         int32
	StoreOp        int32
	StencilLoadOp  int32
	StencilStoreOp int32
	InitialLayout  int32
	FinalLayout    int32
}

// VkAttachmentReference points at an attachment.
type VkAttachmentReference struct {
	Attachment uint32
	Layout     int32
}

// VkSubpassDescription describes one subpass.
type VkSubpassDescription struct {
	Flags                   uint32
	PipelineBindPoint       int32
	InputAttachmentCount    uint32
	PInputAttachments       *VkAttachmentReference
	ColorAttachmentCount    uint32
	PColorAttachments       *VkAttachmentReference
	PResolveAttachments     *VkAttachmentReference
	PDepthStencilAttachment *VkAttachmentReference
	PreserveAttachmentCount uint32
	PPreserveAttachments    *uint32
}

// VkSubpassDependency orders two subpasses.
type VkSubpassDependency struct {
	SrcSubpass      uint32
	DstSubpass      uint32
	SrcStageMask    uint32
	DstStageMask    uint32
	SrcAccessMask   uint32
	DstAccessMask   uint32
	DependencyFlags uint32
}

// VkRenderPassCreateInfo configures a render pass.
type VkRenderPassCreateInfo struct {
	SType           int32
	PNext           unsafe.Pointer
	Flags           uint32
	AttachmentCount uint32
	PAttachments    *VkAttachmentDescription
	SubpassCount    uint32
	PSubpasses      *VkSubpassDescription
	DependencyCount uint32
	PDependencies   *VkSubpassDependency
}

// VkFramebufferCreateInfo configures a framebuffer.
type VkFramebufferCreateInfo struct {
	SType           int32
	PNext           unsafe.Pointer
	Flags           uint32
	RenderPass      RenderPass
	AttachmentCount uint32
	PAttachments    *ImageView
	Width           uint32
	Height          uint32
	Layers          uint32
}

// VkCommandPoolCreateInfo configures a command pool.
type VkCommandPoolCreateInfo struct {
	SType            int32
	PNext            unsafe.Pointer
	Flags            uint32
	QueueFamilyIndex uint32
}

// VkCommandBufferAllocateInfo allocates command buffers.
type VkCommandBufferAllocateInfo struct {
	SType              int32
	PNext              unsafe.Pointer
	CommandPool        CommandPool
	Level              int32
	CommandBufferCount uint32
}

// VkCommandBufferBeginInfo begins command buffer recording.
type VkCommandBufferBeginInfo struct {
	SType            int32
	PNext            unsafe.Pointer
	Flags            uint32
	PInheritanceInfo unsafe.Pointer
}

// VkSubmitInfo describes a queue submission.
type VkSubmitInfo struct {
	SType                int32
	PNext                unsafe.Pointer
	WaitSemaphoreCount   uint32
	PWaitSemaphores      *Semaphore
	PWaitDstStageMask    *uint32
	CommandBufferCount   uint32
	PCommandBuffers      *CommandBuffer
	SignalSemaphoreCount uint32
	PSignalSemaphores    *Semaphore
}

// VkPresentInfoKHR describes a present operation.
type VkPresentInfoKHR struct {
	SType              int32
	PNext              unsafe.Pointer
	WaitSemaphoreCount uint32
	PWaitSemaphores    *Semaphore
	SwapchainCount     uint32
	PSwapchains        *Swapchain
	PImageIndices      *uint32
	PResults           *int32
}

// VkFenceCreateInfo configures a fence.
type VkFenceCreateInfo struct {
	SType int32
	PNext unsafe.Pointer
	Flags uint32
}

// VkSemaphoreCreateInfo configures a semaphore.
type VkSemaphoreCreateInfo struct {
	SType int32
	PNext unsafe.Pointer
	Flags uint32
}

// VkMemoryBarrier is an execution/memory dependency.
type VkMemoryBarrier struct {
	SType         int32
	PNext         unsafe.Pointer
	SrcAccessMask uint32
	DstAccessMask uint32
}

// VkClearValue is a render pass clear value (union of 16 bytes).
type VkClearValue struct {
	Color [4]float32
}

// VkRenderPassBeginInfo begins a render pass.
type VkRenderPassBeginInfo struct {
	SType           int32
	PNext           unsafe.Pointer
	RenderPass      RenderPass
	Framebuffer     Framebuffer
	RenderArea      VkRect2D
	ClearValueCount uint32
	PClearValues    *VkClearValue
}

// Framebuffer is a render pass attachment set.
type Framebuffer uintptr
