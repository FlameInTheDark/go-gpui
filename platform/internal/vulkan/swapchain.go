//go:build linux

package vulkan

import (
	"fmt"
	"os"
	"strings"
)

// swapchain bundles the Vulkan swapchain with its image views, depth buffer
// and framebuffers. The render pass lives on the Renderer because pipelines
// reference it.
type swapchain struct {
	handle       Swapchain
	format       int32
	extent       VkExtent2D
	images       []Image
	views        []ImageView
	depthImage   Image
	depthMem     uintptr
	depthView    ImageView
	framebuffers []Framebuffer
}

func (s *swapchain) destroy(g *GPU) {
	for _, fb := range s.framebuffers {
		vk.destroyFramebuffer(g.device, fb, nil)
	}
	s.framebuffers = nil
	if s.depthView != 0 {
		vk.destroyImageView(g.device, s.depthView, nil)
		s.depthView = 0
	}
	if s.depthImage != 0 {
		vk.destroyImage(g.device, s.depthImage, nil)
		s.depthImage = 0
	}
	if s.depthMem != 0 {
		vk.freeMemory(g.device, s.depthMem, nil)
		s.depthMem = 0
	}
	for _, v := range s.views {
		vk.destroyImageView(g.device, v, nil)
	}
	s.views = nil
	s.images = nil
	if s.handle != 0 {
		vk.destroySwapchainKHR(g.device, s.handle, nil)
		s.handle = 0
	}
}

// createSwapchain builds (or rebuilds) the swapchain for the given size. The
// old swapchain, when present, is handed to the driver for reuse and destroyed
// afterwards.
func (r *Renderer) createSwapchain(width, height int) error {
	g := r.gpu
	var caps VkSurfaceCapabilitiesKHR
	if res := vk.getPhysicalDeviceSurfaceCapabilitiesKHR(g.physical, g.surface, &caps); res != ResultSuccess {
		return fmt.Errorf("vulkan: surface capabilities failed (result %d)", res)
	}

	format := r.colorFormat
	if format == 0 {
		return fmt.Errorf("vulkan: swapchain color format not chosen")
	}

	extent := caps.CurrentExtent
	if extent.Width == 0xFFFFFFFF {
		extent = VkExtent2D{Width: clampU32(uint32(width), caps.MinImageExtent.Width, caps.MaxImageExtent.Width),
			Height: clampU32(uint32(height), caps.MinImageExtent.Height, caps.MaxImageExtent.Height)}
	}
	if extent.Width == 0 || extent.Height == 0 {
		return fmt.Errorf("vulkan: zero swapchain extent")
	}

	// The render pass is created once for the chosen surface format; the
	// pipelines are built against it and never need a rebuild.
	if r.renderPass == 0 {
		return fmt.Errorf("vulkan: render pass not created")
	}

	imageCount := caps.MinImageCount + 1
	if caps.MaxImageCount > 0 && imageCount > caps.MaxImageCount {
		imageCount = caps.MaxImageCount
	}

	composite := CompositeAlphaOpaque
	if caps.SupportedCompositeAlpha&CompositeAlphaOpaque == 0 {
		composite = caps.SupportedCompositeAlpha &^ (caps.SupportedCompositeAlpha - 1)
	}

	info := VkSwapchainCreateInfoKHR{
		SType:            StructureTypeSwapchainCreateInfoKHR,
		Surface:          g.surface,
		MinImageCount:    imageCount,
		ImageFormat:      format,
		ImageColorSpace:  ColorSpaceSrgbNonlinear,
		ImageExtent:      extent,
		ImageArrayLayers: 1,
		ImageUsage:       ImageUsageColorAttachment,
		ImageSharingMode: SharingModeExclusive,
		PreTransform:     int32(caps.CurrentTransform),
		CompositeAlpha:   int32(composite),
		PresentMode:      r.pickPresentMode(g),
		Clipped:          1,
		OldSwapchain:     r.sc.handle,
	}
	var handle Swapchain
	if res := vk.createSwapchainKHR(g.device, &info, nil, &handle); res != ResultSuccess {
		return fmt.Errorf("vulkan: vkCreateSwapchainKHR failed (result %d)", res)
	}
	// The old swapchain and its attachments are no longer needed once the
	// driver has replaced it.
	r.sc.destroy(g)
	r.sc = swapchain{handle: handle, format: format, extent: extent}

	if err := r.fetchSwapchainImages(); err != nil {
		return err
	}
	if err := r.createDepthBuffer(); err != nil {
		return err
	}
	return r.createFramebuffers()
}

func (r *Renderer) pickSurfaceFormat(g *GPU) (int32, error) {
	var count uint32
	if res := vk.getPhysicalDeviceSurfaceFormatsKHR(g.physical, g.surface, &count, nil); res != ResultSuccess {
		return 0, fmt.Errorf("vulkan: surface formats failed (result %d)", res)
	}
	if count == 0 {
		return 0, fmt.Errorf("vulkan: surface reports no formats")
	}
	formats := make([]VkSurfaceFormatKHR, count)
	if res := vk.getPhysicalDeviceSurfaceFormatsKHR(g.physical, g.surface, &count, &formats[0]); res != ResultSuccess {
		return 0, fmt.Errorf("vulkan: surface formats failed (result %d)", res)
	}
	// A single VK_FORMAT_UNDEFINED entry means any format is acceptable.
	if count == 1 && formats[0].Format == FormatUndefined {
		return FormatB8G8R8A8Unorm, nil
	}
	// The shader produces sRGB-encoded values directly, so prefer a UNORM
	// target (matching the D3D11 path) and never an _SRGB format that would
	// apply an extra transfer function.
	preferred := []int32{FormatB8G8R8A8Unorm, FormatR8G8B8A8Unorm}
	for _, want := range preferred {
		for _, f := range formats[:count] {
			if f.Format == want && f.ColorSpace == ColorSpaceSrgbNonlinear {
				return f.Format, nil
			}
		}
	}
	for _, f := range formats[:count] {
		if f.ColorSpace == ColorSpaceSrgbNonlinear && !isSRGBFormat(f.Format) {
			return f.Format, nil
		}
	}
	return formats[0].Format, nil
}

func isSRGBFormat(f int32) bool {
	switch f {
	case FormatR8G8B8A8Srgb, FormatB8G8R8A8Srgb:
		return true
	}
	return false
}

func (r *Renderer) pickPresentMode(g *GPU) int32 {
	var count uint32
	if res := vk.getPhysicalDeviceSurfacePresentModesKHR(g.physical, g.surface, &count, nil); res != ResultSuccess || count == 0 {
		return PresentModeFifo
	}
	modes := make([]int32, count)
	if res := vk.getPhysicalDeviceSurfacePresentModesKHR(g.physical, g.surface, &count, &modes[0]); res != ResultSuccess {
		return PresentModeFifo
	}
	immediate := false
	for _, m := range modes[:count] {
		if m == PresentModeImmediate {
			immediate = true
		}
	}
	if immediate && vsyncDisabled() {
		return PresentModeImmediate
	}
	return PresentModeFifo
}

func vsyncDisabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GPUI_VSYNC"))) {
	case "0", "off", "false", "no":
		return true
	}
	return false
}

func clampU32(v, lo, hi uint32) uint32 {
	if v < lo {
		return lo
	}
	if hi != 0 && v > hi {
		return hi
	}
	return v
}

func (r *Renderer) fetchSwapchainImages() error {
	g := r.gpu
	var count uint32
	if res := vk.getSwapchainImagesKHR(g.device, r.sc.handle, &count, nil); res != ResultSuccess {
		return fmt.Errorf("vulkan: get swapchain images failed (result %d)", res)
	}
	if count == 0 {
		return fmt.Errorf("vulkan: swapchain has no images")
	}
	r.sc.images = make([]Image, count)
	if res := vk.getSwapchainImagesKHR(g.device, r.sc.handle, &count, &r.sc.images[0]); res != ResultSuccess {
		return fmt.Errorf("vulkan: get swapchain images failed (result %d)", res)
	}
	r.sc.views = make([]ImageView, count)
	for i, img := range r.sc.images[:count] {
		view, err := r.createImageView(img, r.sc.format, ImageViewType2D, ImageAspectColor, 1)
		if err != nil {
			return err
		}
		r.sc.views[i] = view
	}
	return nil
}

func (r *Renderer) createImageView(img Image, format int32, viewType int32, aspect uint32, layers uint32) (ImageView, error) {
	info := VkImageViewCreateInfo{
		SType:    StructureTypeImageViewCreateInfo,
		Image:    img,
		ViewType: viewType,
		Format:   format,
		SubresourceRange: VkImageSubresourceRange{
			AspectMask:     aspect,
			BaseMipLevel:   0,
			LevelCount:     1,
			BaseArrayLayer: 0,
			LayerCount:     layers,
		},
	}
	var view ImageView
	if res := vk.createImageView(r.gpu.device, &info, nil, &view); res != ResultSuccess {
		return 0, fmt.Errorf("vulkan: vkCreateImageView failed (result %d)", res)
	}
	return view, nil
}

func (r *Renderer) createDepthBuffer() error {
	g := r.gpu
	info := VkImageCreateInfo{
		SType:         StructureTypeImageCreateInfo,
		ImageType:     ImageType2D,
		Format:        r.depthFormat,
		Extent:        VkExtent3D{Width: r.sc.extent.Width, Height: r.sc.extent.Height, Depth: 1},
		MipLevels:     1,
		ArrayLayers:   1,
		Samples:       SampleCount1,
		Tiling:        ImageTilingOptimal,
		Usage:         ImageUsageDepthStencil,
		SharingMode:   SharingModeExclusive,
		InitialLayout: ImageLayoutUndefined,
	}
	var img Image
	if res := vk.createImage(g.device, &info, nil, &img); res != ResultSuccess {
		return fmt.Errorf("vulkan: create depth image failed (result %d)", res)
	}
	var req VkMemoryRequirements
	vk.getImageMemoryRequirements(g.device, img, &req)
	mem, err := g.allocMemory(req, MemoryPropertyDeviceLocal,
		func(m uintptr, off uint64) int32 { return vk.bindImageMemory(g.device, img, m, off) })
	if err != nil {
		vk.destroyImage(g.device, img, nil)
		return err
	}
	view, err := r.createImageView(img, r.depthFormat, ImageViewType2D, ImageAspectDepth, 1)
	if err != nil {
		vk.destroyImage(g.device, img, nil)
		vk.freeMemory(g.device, mem, nil)
		return err
	}
	r.sc.depthImage = img
	r.sc.depthMem = mem
	r.sc.depthView = view
	return nil
}

func (r *Renderer) createFramebuffers() error {
	g := r.gpu
	r.sc.framebuffers = make([]Framebuffer, len(r.sc.views))
	for i, view := range r.sc.views {
		attachments := [2]ImageView{view, r.sc.depthView}
		info := VkFramebufferCreateInfo{
			SType:           StructureTypeFramebufferCreateInfo,
			RenderPass:      r.renderPass,
			AttachmentCount: 2,
			PAttachments:    &attachments[0],
			Width:           r.sc.extent.Width,
			Height:          r.sc.extent.Height,
			Layers:          1,
		}
		var fb Framebuffer
		if res := vk.createFramebuffer(g.device, &info, nil, &fb); res != ResultSuccess {
			return fmt.Errorf("vulkan: vkCreateFramebuffer failed (result %d)", res)
		}
		r.sc.framebuffers[i] = fb
	}
	return nil
}

func (r *Renderer) createRenderPass(format int32) (RenderPass, error) {
	attachments := [2]VkAttachmentDescription{
		{
			Format:         format,
			Samples:        SampleCount1,
			LoadOp:         AttachmentLoadOpClear,
			StoreOp:        AttachmentStoreOpStore,
			StencilLoadOp:  AttachmentLoadOpDontCare,
			StencilStoreOp: AttachmentStoreOpDontCare,
			InitialLayout:  ImageLayoutUndefined,
			FinalLayout:    ImageLayoutPresentSrcKHR,
		},
		{
			Format:         r.depthFormat,
			Samples:        SampleCount1,
			LoadOp:         AttachmentLoadOpClear,
			StoreOp:        AttachmentStoreOpDontCare,
			StencilLoadOp:  AttachmentLoadOpDontCare,
			StencilStoreOp: AttachmentStoreOpDontCare,
			InitialLayout:  ImageLayoutUndefined,
			FinalLayout:    ImageLayoutDepthStencilAttachmentOptimal,
		},
	}
	colorRef := VkAttachmentReference{Attachment: 0, Layout: ImageLayoutColorAttachmentOptimal}
	depthRef := VkAttachmentReference{Attachment: 1, Layout: ImageLayoutDepthStencilAttachmentOptimal}
	subpass := VkSubpassDescription{
		PipelineBindPoint:       PipelineBindPointGraphics,
		ColorAttachmentCount:    1,
		PColorAttachments:       &colorRef,
		PDepthStencilAttachment: &depthRef,
	}
	dependency := VkSubpassDependency{
		SrcSubpass:    0xFFFFFFFF, // VK_SUBPASS_EXTERNAL
		DstSubpass:    0,
		SrcStageMask:  PipelineStageColorAttachmentOutput | PipelineStageEarlyFragmentTests,
		DstStageMask:  PipelineStageColorAttachmentOutput | PipelineStageEarlyFragmentTests,
		DstAccessMask: AccessColorAttachmentWrite | AccessDepthStencilAttachmentWrite,
	}
	info := VkRenderPassCreateInfo{
		SType:           StructureTypeRenderPassCreateInfo,
		AttachmentCount: 2,
		PAttachments:    &attachments[0],
		SubpassCount:    1,
		PSubpasses:      &subpass,
		DependencyCount: 1,
		PDependencies:   &dependency,
	}
	var pass RenderPass
	if res := vk.createRenderPass(r.gpu.device, &info, nil, &pass); res != ResultSuccess {
		return 0, fmt.Errorf("vulkan: vkCreateRenderPass failed (result %d)", res)
	}
	return pass, nil
}
