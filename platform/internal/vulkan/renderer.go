//go:build linux

package vulkan

import (
	"fmt"
	"unsafe"

	"github.com/FlameInTheDark/go-gpui/platform/internal/fontparams"
	"github.com/FlameInTheDark/go-gpui/render"
)

// gpuPathCurve is the upload form of render.PathCurve: the Go struct is 36
// bytes, but the shader's structured buffer stride is 40 (a trailing pad).
type gpuPathCurve struct {
	P0, P1, A, B [2]float32
	Sign         float32
	Pad          uint32
}

// frameConstants is the 64-byte cbuffer Frame (d3d11.go's
// gpuFrameConstants); field offsets must match the shader exactly.
type frameConstants struct {
	viewportX, viewportY, premultiplied float32
	quadCount                           uint32
	batchBase                           uint32
	depthScale                          float32
	tileBase                            uint32
	pad0                                uint32
	gammaRatios                         [4]float32
	grayscaleContrast                   float32
	subpixelContrast                    float32
	pad1, pad2                          uint32
}

// hostBuffer is a persistently mapped host-visible buffer.
type hostBuffer struct {
	buf  Buffer
	mem  uintptr
	ptr  unsafe.Pointer
	size uint64
}

// atlasMirror is one texture array mirroring an atlas kind's pages.
type atlasMirror struct {
	image  Image
	mem    uintptr
	view   ImageView
	layers int
	pages  int
	format int32
	layout int32
}

// atlasCopy is one queued page upload for the current frame.
type atlasCopy struct {
	kind  int
	layer uint32
	x, y  int
	w, h  int
	data  []byte // source rows (texture data)
	texW  int
	row   int // bytes per pixel
	off   uint64
}

// Renderer draws render.GpuFrames into an X11 or Wayland Vulkan swapchain.
type Renderer struct {
	gpu *GPU

	sc          swapchain
	renderPass  RenderPass
	colorFormat int32
	depthFormat int32

	descLayout DescriptorSetLayout
	pipeLayout PipelineLayout
	descPool   DescriptorPool
	descSet    DescriptorSet
	sampler    Sampler
	descDirty  bool

	pipeOpaque Pipeline
	pipeUber   [2]Pipeline
	pipePath   [2]Pipeline

	cmdPool        CommandPool
	cmdBuffer      CommandBuffer
	fence          Fence
	fencePending   bool
	imageAvailable Semaphore
	renderFinished []Semaphore

	vbuf    hostBuffer // four float2 corners
	ubo     hostBuffer // dynamic frame constants, 256-byte stride
	inst    hostBuffer // GpuInstance array
	tiles   hostBuffer // PathTileGpu array
	curves  hostBuffer // gpuPathCurve array
	paints  hostBuffer // PathPaintGpu array
	staging hostBuffer // atlas upload staging

	atlas  [3]atlasMirror // mono, poly, subpixel
	copies []atlasCopy

	frame        render.GpuFrame
	batches      []render.GpuBatch
	sceneVersion uint64
	quadCount    int
	depthScale   float32
	shadowCount  int
	underCount   int
	monoCount    int
	subCount     int
	polyCount    int
	tileCount    int
	curveCount   int
	paintCount   int

	gamma fontparams.Parameters

	width, height       int
	reqWidth, reqHeight int
	stale               bool
}

// NewRenderer creates the GPU objects for the X11 window XID. It performs a
// first swapchain allocation for the given client size.
func NewRenderer(window uintptr, width, height int) (*Renderer, error) {
	gpu, err := NewGPU(window)
	if err != nil {
		return nil, err
	}
	return newRenderer(gpu, width, height)
}

// NewWaylandRenderer creates the GPU objects for a Wayland surface. display and
// surface are the wl_display* and wl_surface* owned by the platform.
func NewWaylandRenderer(display, surface uintptr, width, height int) (*Renderer, error) {
	gpu, err := NewWaylandGPU(display, surface)
	if err != nil {
		return nil, err
	}
	return newRenderer(gpu, width, height)
}

func newRenderer(gpu *GPU, width, height int) (*Renderer, error) {
	var err error
	r := &Renderer{gpu: gpu, gamma: fontparams.FromEnv()}
	ok := false
	defer func() {
		if !ok {
			r.Close()
		}
	}()

	r.colorFormat, err = r.pickSurfaceFormat(gpu)
	if err != nil {
		return nil, err
	}
	r.depthFormat = r.pickDepthFormat()
	if r.renderPass, err = r.createRenderPass(r.colorFormat); err != nil {
		return nil, err
	}
	if err := r.createSyncObjects(); err != nil {
		return nil, err
	}
	if err := r.ensureHost(&r.ubo, 256, BufferUsageUniformBuffer); err != nil {
		return nil, err
	}
	if err := r.createVertexBuffer(); err != nil {
		return nil, err
	}
	// Descriptor-bound buffers must exist before the set is written; they
	// grow on the first recorded frame.
	if err := r.ensureHost(&r.inst, 240, BufferUsageStorageBuffer); err != nil {
		return nil, err
	}
	if err := r.ensureHost(&r.tiles, 64, BufferUsageStorageBuffer); err != nil {
		return nil, err
	}
	if err := r.ensureHost(&r.curves, 40, BufferUsageStorageBuffer); err != nil {
		return nil, err
	}
	if err := r.ensureHost(&r.paints, 88, BufferUsageStorageBuffer); err != nil {
		return nil, err
	}
	if err := r.ensureSwapchain(width, height); err != nil {
		return nil, err
	}
	if err := r.createPipelineResources(); err != nil {
		return nil, err
	}
	// All three texture arrays must exist before the descriptor set is
	// written, even when an atlas has no pages yet.
	for k := 0; k < 3; k++ {
		if err := r.recreateAtlas(k, 0); err != nil {
			return nil, err
		}
	}
	r.updateDescriptors()
	r.descDirty = false
	ok = true
	return r, nil
}

// pickDepthFormat returns the first depth format the device can use as an
// attachment (D32 is not guaranteed by Vulkan 1.0; D16 is).
func (r *Renderer) pickDepthFormat() int32 {
	for _, f := range []int32{FormatD32Sfloat, FormatD24UnormS8, FormatD16Unorm} {
		var props VkFormatProperties
		vk.getPhysicalDeviceFormatProperties(r.gpu.physical, f, &props)
		if props.OptimalTilingFeatures&FormatFeatureDepthStencilAttachment != 0 {
			return f
		}
	}
	return FormatD32Sfloat
}

// createSyncObjects builds the command pool and the frame semaphores.
func (r *Renderer) createSyncObjects() error {
	g := r.gpu
	poolInfo := VkCommandPoolCreateInfo{
		SType:            StructureTypeCommandPoolCreateInfo,
		Flags:            CommandPoolCreateResetCommandBuffer,
		QueueFamilyIndex: g.queueFamily,
	}
	if res := vk.createCommandPool(g.device, &poolInfo, nil, &r.cmdPool); res != ResultSuccess {
		return fmt.Errorf("vulkan: create command pool failed (result %d)", res)
	}
	allocInfo := VkCommandBufferAllocateInfo{
		SType:              StructureTypeCommandBufferAllocateInfo,
		CommandPool:        r.cmdPool,
		Level:              CommandBufferLevelPrimary,
		CommandBufferCount: 1,
	}
	if res := vk.allocateCommandBuffers(g.device, &allocInfo, &r.cmdBuffer); res != ResultSuccess {
		return fmt.Errorf("vulkan: allocate command buffer failed (result %d)", res)
	}
	fenceInfo := VkFenceCreateInfo{SType: StructureTypeFenceCreateInfo}
	if res := vk.createFence(g.device, &fenceInfo, nil, &r.fence); res != ResultSuccess {
		return fmt.Errorf("vulkan: create fence failed (result %d)", res)
	}
	sem, err := r.newSemaphore()
	if err != nil {
		return err
	}
	r.imageAvailable = sem
	return nil
}

func (r *Renderer) newSemaphore() (Semaphore, error) {
	info := VkSemaphoreCreateInfo{SType: StructureTypeSemaphoreCreateInfo}
	var s Semaphore
	if res := vk.createSemaphore(r.gpu.device, &info, nil, &s); res != ResultSuccess {
		return 0, fmt.Errorf("vulkan: create semaphore failed (result %d)", res)
	}
	return s, nil
}

// createVertexBuffer uploads the four unit-quad corners used by every
// instanced draw.
func (r *Renderer) createVertexBuffer() error {
	corners := [4][2]float32{{0, 0}, {1, 0}, {0, 1}, {1, 1}}
	if err := r.ensureHost(&r.vbuf, uint64(len(corners)*8), BufferUsageVertexBuffer); err != nil {
		return err
	}
	copy(unsafe.Slice((*byte)(r.vbuf.ptr), len(corners)*8),
		unsafe.Slice((*byte)(unsafe.Pointer(&corners[0])), len(corners)*8))
	return nil
}

// ensureHost grows a host-visible buffer to at least size bytes.
func (r *Renderer) ensureHost(b *hostBuffer, size uint64, usage uint32) error {
	if size == 0 {
		size = 4
	}
	if b.buf != 0 && b.size >= size {
		return nil
	}
	newSize := (size + 0xFFF) &^ 0xFFF
	buf, mem, err := r.gpu.createHostBuffer(newSize, usage)
	if err != nil {
		return err
	}
	ptr, err := r.gpu.mapBuffer(mem, newSize)
	if err != nil {
		vk.destroyBuffer(r.gpu.device, buf, nil)
		vk.freeMemory(r.gpu.device, mem, nil)
		return err
	}
	if b.buf != 0 {
		// The previous frame's fence has already been waited on, so no
		// submission still references these.
		vk.destroyBuffer(r.gpu.device, b.buf, nil)
		vk.freeMemory(r.gpu.device, b.mem, nil)
	}
	b.buf, b.mem, b.ptr, b.size = buf, mem, ptr, newSize
	// A descriptor-bound buffer changed handle: the set must be rewritten
	// before the next draw.
	r.descDirty = true
	return nil
}

// ensureSwapchain (re)creates the swapchain when the window size changed or
// the driver reported the previous one out of date.
func (r *Renderer) ensureSwapchain(width, height int) error {
	if width <= 0 || height <= 0 {
		return fmt.Errorf("vulkan: invalid window size %dx%d", width, height)
	}
	if r.sc.handle != 0 && !r.stale && width == r.reqWidth && height == r.reqHeight {
		return nil
	}
	g := r.gpu
	vk.deviceWaitIdle(g.device)
	for _, s := range r.renderFinished {
		vk.destroySemaphore(g.device, s, nil)
	}
	r.renderFinished = nil
	if err := r.createSwapchain(width, height); err != nil {
		return err
	}
	r.reqWidth, r.reqHeight = width, height
	r.width = int(r.sc.extent.Width)
	r.height = int(r.sc.extent.Height)
	r.stale = false
	r.renderFinished = make([]Semaphore, len(r.sc.images))
	for i := range r.renderFinished {
		s, err := r.newSemaphore()
		if err != nil {
			return err
		}
		r.renderFinished[i] = s
	}
	return nil
}

// Render mirrors d3d11Renderer.Render: it records the scene when the version
// changed, then draws the recorded frame and presents it.
func (r *Renderer) Render(scene *render.Scene, version uint64, atlas *render.Atlas, width, height int) error {
	if r.gpu == nil {
		return fmt.Errorf("vulkan: renderer closed")
	}
	if width <= 0 || height <= 0 {
		return nil
	}
	if err := r.ensureSwapchain(width, height); err != nil {
		return err
	}
	// Wait for the previous submission before touching the mapped buffers:
	// record() rewrites them and may reallocate them.
	if r.fencePending {
		if res := vk.waitForFences(r.gpu.device, 1, &r.fence, 1, ^uint64(0)); res != ResultSuccess {
			return fmt.Errorf("vulkan: vkWaitForFences failed (result %d)", res)
		}
		r.fencePending = false
	}
	if version != r.sceneVersion {
		if err := r.record(scene, atlas); err != nil {
			r.resetFrame()
			return err
		}
		r.sceneVersion = version
	}
	return r.draw()
}

// draw acquires an image, records the frame and presents it.
func (r *Renderer) draw() error {
	g := r.gpu
	// Wait for the previous submission (which consumed imageAvailable) and
	// re-arm the fence before acquiring: the semaphore must not be
	// signalled while still pending.
	if r.fencePending {
		if res := vk.waitForFences(g.device, 1, &r.fence, 1, ^uint64(0)); res != ResultSuccess {
			return fmt.Errorf("vulkan: vkWaitForFences failed (result %d)", res)
		}
	}
	if res := vk.resetFences(g.device, 1, &r.fence); res != ResultSuccess {
		return fmt.Errorf("vulkan: vkResetFences failed (result %d)", res)
	}

	var imageIndex uint32
	res := vk.acquireNextImageKHR(g.device, r.sc.handle, ^uint64(0), r.imageAvailable, 0, &imageIndex)
	switch res {
	case ResultSuccess, ResultSuboptimalKHR:
	case ResultErrorOutOfDateKHR:
		// Nothing was submitted against the re-armed fence: skip the wait
		// on the next frame.
		r.fencePending = false
		r.stale = true
		return nil
	default:
		r.fencePending = false
		return fmt.Errorf("vulkan: vkAcquireNextImageKHR failed (result %d)", res)
	}
	if imageIndex >= uint32(len(r.sc.framebuffers)) {
		r.fencePending = false
		return fmt.Errorf("vulkan: swapchain image index %d out of range", imageIndex)
	}

	// If recording fails after the acquire, the imageAvailable semaphore is
	// signalled but nothing consumes it: recreate it once the device is
	// idle so the next frame starts clean. Atlas layouts are restored
	// because their transitions never reached the GPU.
	savedLayouts := [3]int32{r.atlas[0].layout, r.atlas[1].layout, r.atlas[2].layout}
	submitted := false
	defer func() {
		if submitted {
			return
		}
		vk.deviceWaitIdle(g.device)
		vk.resetFences(g.device, 1, &r.fence)
		r.fencePending = false
		for k := range r.atlas {
			r.atlas[k].layout = savedLayouts[k]
		}
		if r.imageAvailable != 0 {
			vk.destroySemaphore(g.device, r.imageAvailable, nil)
		}
		r.imageAvailable, _ = r.newSemaphore()
	}()

	begin := VkCommandBufferBeginInfo{
		SType: StructureTypeCommandBufferBeginInfo,
		Flags: CommandBufferUsageOneTimeSubmit,
	}
	if res := vk.beginCommandBuffer(r.cmdBuffer, &begin); res != ResultSuccess {
		return fmt.Errorf("vulkan: vkBeginCommandBuffer failed (result %d)", res)
	}
	r.recordAtlasCopies()

	clear := [2]VkClearValue{
		{Color: [4]float32{0, 0, 0, 1}},
		{},
	}
	passBegin := VkRenderPassBeginInfo{
		SType:       StructureTypeRenderPassBeginInfo,
		RenderPass:  r.renderPass,
		Framebuffer: r.sc.framebuffers[imageIndex],
		RenderArea: VkRect2D{
			Offset: VkOffset2D{},
			Extent: r.sc.extent,
		},
		ClearValueCount: uint32(len(clear)),
		PClearValues:    &clear[0],
	}
	vk.cmdBeginRenderPass(r.cmdBuffer, &passBegin, SubpassContentsInline)

	offset := uint64(0)
	vk.cmdBindVertexBuffers(r.cmdBuffer, 0, 1, &r.vbuf.buf, &offset)

	w := float32(r.width)
	h := float32(r.height)
	fullVP := VkViewport{X: 0, Y: 0, Width: w, Height: h, MinDepth: 0, MaxDepth: 1}
	scissor := VkRect2D{Offset: VkOffset2D{}, Extent: r.sc.extent}
	vk.cmdSetScissor(r.cmdBuffer, 0, 1, &scissor)

	base := frameConstants{
		viewportX:         w,
		viewportY:         h,
		premultiplied:     0,
		quadCount:         uint32(r.quadCount),
		depthScale:        r.depthScale,
		gammaRatios:       r.gamma.Ratios,
		grayscaleContrast: r.gamma.GrayscaleContrast,
		subpixelContrast:  r.gamma.SubpixelContrast,
	}

	// 1) Opaque pre-pass: every quad, last first, flat colors, no blending,
	// depth write. The shader culls non-opaque rectangles itself.
	if r.quadCount > 0 {
		r.uploadConstants(0, base)
		vk.cmdSetViewport(r.cmdBuffer, 0, 1, &fullVP)
		vk.cmdBindPipeline(r.cmdBuffer, PipelineBindPointGraphics, r.pipeOpaque)
		r.bindDescriptors(0)
		vk.cmdDraw(r.cmdBuffer, 4, uint32(r.quadCount), 0, 0)
	}

	// 2) Blended batches in painter's order. Quad batches run over the full
	// depth range; every other batch collapses its viewport to the fixed
	// depth of the quad cursor at that point.
	quadCursor, shadowCursor, underCursor := 0, 0, 0
	monoCursor, subCursor, polyCursor, tileCursor := 0, 0, 0, 0
	var bound Pipeline
	for i, b := range r.batches {
		count := int(b.Count)
		if count <= 0 {
			continue
		}
		cb := base
		kind := 1
		if b.Kind == render.GpuBatchQuads {
			cb.batchBase = uint32(quadCursor)
			quadCursor += count
			vk.cmdSetViewport(r.cmdBuffer, 0, 1, &fullVP)
		} else {
			vp := VkViewport{X: 0, Y: 0, Width: w, Height: h, MinDepth: b.Depth, MaxDepth: b.Depth}
			vk.cmdSetViewport(r.cmdBuffer, 0, 1, &vp)
			if b.Kind == render.GpuBatchPaths {
				cb.batchBase = 0
				cb.tileBase = uint32(tileCursor)
				tileCursor += count
				kind = 2
			} else {
				switch b.Kind {
				case render.GpuBatchShadows:
					cb.batchBase = uint32(r.quadCount + shadowCursor)
					shadowCursor += count
				case render.GpuBatchUnderlines:
					cb.batchBase = uint32(r.quadCount + r.shadowCount + underCursor)
					underCursor += count
				case render.GpuBatchMono:
					cb.batchBase = uint32(r.quadCount + r.shadowCount + r.underCount + monoCursor)
					monoCursor += count
				case render.GpuBatchSub:
					cb.batchBase = uint32(r.quadCount + r.shadowCount + r.underCount + r.monoCount + subCursor)
					subCursor += count
				case render.GpuBatchPoly:
					cb.batchBase = uint32(r.quadCount + r.shadowCount + r.underCount + r.monoCount + r.subCount + polyCursor)
					polyCursor += count
				default:
					continue
				}
			}
		}
		var next Pipeline
		switch kind {
		case 2:
			next = r.pipePath[0]
		default:
			next = r.pipeUber[0]
		}
		if bound != next {
			vk.cmdBindPipeline(r.cmdBuffer, PipelineBindPointGraphics, next)
			bound = next
		}
		slot := batchSlot(i)
		r.uploadConstants(slot, cb)
		r.bindDescriptors(batchOffset(i))
		vk.cmdDraw(r.cmdBuffer, 4, uint32(count), 0, 0)
	}

	vk.cmdEndRenderPass(r.cmdBuffer)
	if res := vk.endCommandBuffer(r.cmdBuffer); res != ResultSuccess {
		return fmt.Errorf("vulkan: vkEndCommandBuffer failed (result %d)", res)
	}

	cmd := r.cmdBuffer
	waitStage := PipelineStageColorAttachmentOutput
	submit := VkSubmitInfo{
		SType:                StructureTypeSubmitInfo,
		WaitSemaphoreCount:   1,
		PWaitSemaphores:      &r.imageAvailable,
		PWaitDstStageMask:    &waitStage,
		CommandBufferCount:   1,
		PCommandBuffers:      &cmd,
		SignalSemaphoreCount: 1,
		PSignalSemaphores:    &r.renderFinished[imageIndex],
	}
	if res := vk.queueSubmit(g.queue, 1, &submit, r.fence); res != ResultSuccess {
		return fmt.Errorf("vulkan: vkQueueSubmit failed (result %d)", res)
	}
	submitted = true
	r.fencePending = true
	r.copies = r.copies[:0]

	present := VkPresentInfoKHR{
		SType:              StructureTypePresentInfoKHR,
		WaitSemaphoreCount: 1,
		PWaitSemaphores:    &r.renderFinished[imageIndex],
		SwapchainCount:     1,
		PSwapchains:        &r.sc.handle,
		PImageIndices:      &imageIndex,
	}
	res = vk.queuePresentKHR(g.queue, &present)
	switch res {
	case ResultSuccess, ResultSuboptimalKHR:
		return nil
	case ResultErrorOutOfDateKHR:
		r.stale = true
		return nil
	default:
		return fmt.Errorf("vulkan: vkQueuePresentKHR failed (result %d)", res)
	}
}

// batchSlot returns the constant slot used for batch i (slot 0 is the opaque
// pass).
func batchSlot(i int) int { return i + 1 }

func batchOffset(i int) uint32 { return uint32(batchSlot(i)) * 256 }

// uploadConstants writes one 64-byte Frame constant block into its slot.
func (r *Renderer) uploadConstants(slot int, c frameConstants) {
	dst := unsafe.Slice((*byte)(r.ubo.ptr), (slot+1)*256)
	*(*frameConstants)(unsafe.Pointer(&dst[slot*256])) = c
}

// bindDescriptors binds the single descriptor set with the dynamic constant
// buffer offset of the current batch.
func (r *Renderer) bindDescriptors(dynamicOffset uint32) {
	vk.cmdBindDescriptorSets(r.cmdBuffer, PipelineBindPointGraphics, r.pipeLayout,
		0, 1, &r.descSet, 1, &dynamicOffset)
}

// updateDescriptors rewrites the single descriptor set after buffer
// reallocation or atlas array recreation.
func (r *Renderer) updateDescriptors() {
	images := [3]VkDescriptorImageInfo{
		{ImageView: r.atlas[0].view, ImageLayout: ImageLayoutShaderReadOnlyOptimal},
		{ImageView: r.atlas[1].view, ImageLayout: ImageLayoutShaderReadOnlyOptimal},
		{ImageView: r.atlas[2].view, ImageLayout: ImageLayoutShaderReadOnlyOptimal},
	}
	buffers := [4]VkDescriptorBufferInfo{
		{Buffer: r.inst.buf},
		{Buffer: r.tiles.buf},
		{Buffer: r.curves.buf},
		{Buffer: r.paints.buf},
	}
	ubo := VkDescriptorBufferInfo{Buffer: r.ubo.buf, Range: 64}
	sampler := VkDescriptorImageInfo{Sampler: r.sampler}
	writes := [9]VkWriteDescriptorSet{
		{SType: StructureTypeWriteDescriptorSet, DstSet: r.descSet, DstBinding: 0, DescriptorCount: 1, DescriptorType: DescriptorTypeStorageBuffer, PBufferInfo: &buffers[0]},
		{SType: StructureTypeWriteDescriptorSet, DstSet: r.descSet, DstBinding: 1, DescriptorCount: 1, DescriptorType: DescriptorTypeStorageBuffer, PBufferInfo: &buffers[1]},
		{SType: StructureTypeWriteDescriptorSet, DstSet: r.descSet, DstBinding: 2, DescriptorCount: 1, DescriptorType: DescriptorTypeStorageBuffer, PBufferInfo: &buffers[2]},
		{SType: StructureTypeWriteDescriptorSet, DstSet: r.descSet, DstBinding: 3, DescriptorCount: 1, DescriptorType: DescriptorTypeStorageBuffer, PBufferInfo: &buffers[3]},
		{SType: StructureTypeWriteDescriptorSet, DstSet: r.descSet, DstBinding: 4, DescriptorCount: 1, DescriptorType: DescriptorTypeSampledImage, PImageInfo: &images[0]},
		{SType: StructureTypeWriteDescriptorSet, DstSet: r.descSet, DstBinding: 5, DescriptorCount: 1, DescriptorType: DescriptorTypeSampledImage, PImageInfo: &images[1]},
		{SType: StructureTypeWriteDescriptorSet, DstSet: r.descSet, DstBinding: 6, DescriptorCount: 1, DescriptorType: DescriptorTypeSampledImage, PImageInfo: &images[2]},
		{SType: StructureTypeWriteDescriptorSet, DstSet: r.descSet, DstBinding: 7, DescriptorCount: 1, DescriptorType: DescriptorTypeUniformBufferDynamic, PBufferInfo: &ubo},
		{SType: StructureTypeWriteDescriptorSet, DstSet: r.descSet, DstBinding: 8, DescriptorCount: 1, DescriptorType: DescriptorTypeSampler, PImageInfo: &sampler},
	}
	vk.updateDescriptorSets(r.gpu.device, uint32(len(writes)), &writes[0], 0, nil)
}

// record converts the scene into the GPU frame structure and uploads every
// per-kind instance list plus the path tile/curve/paint buffers.
func (r *Renderer) record(scene *render.Scene, atlas *render.Atlas) error {
	frame := &r.frame
	render.BuildGpuFrameInto(frame, scene, atlas)
	r.quadCount = frame.QuadCount
	r.depthScale = frame.DepthScale
	r.shadowCount = len(frame.Shadows)
	r.underCount = len(frame.Underines)
	r.monoCount = len(frame.Mono)
	r.subCount = len(frame.Sub)
	r.polyCount = len(frame.Poly)
	r.tileCount = len(frame.PathTiles)
	r.curveCount = len(frame.PathCurves)
	r.paintCount = len(frame.PathPaints)
	r.batches = frame.Batches

	if atlas != nil {
		if err := r.uploadAtlas(atlas); err != nil {
			return err
		}
	}

	// One 256-byte constant slot for the opaque pass and one per batch.
	slots := len(r.batches) + 1
	if err := r.ensureHost(&r.ubo, uint64(slots*256), BufferUsageUniformBuffer); err != nil {
		return err
	}

	if err := r.uploadInstances(frame); err != nil {
		return err
	}
	if err := r.uploadPaths(frame); err != nil {
		return err
	}
	if r.descDirty {
		r.updateDescriptors()
		r.descDirty = false
	}
	return nil
}

// uploadInstances copies the per-kind instance lists into one storage buffer
// in the exact order the batch bases assume: quads, shadows, underlines,
// mono, sub, poly.
func (r *Renderer) uploadInstances(frame *render.GpuFrame) error {
	stride := uint64(unsafe.Sizeof(render.GpuInstance{})) // 240
	count := r.quadCount + r.shadowCount + r.underCount + r.monoCount + r.subCount + r.polyCount
	if count == 0 {
		return nil
	}
	if err := r.ensureHost(&r.inst, uint64(count)*stride, BufferUsageStorageBuffer); err != nil {
		return err
	}
	dst := unsafe.Slice((*byte)(r.inst.ptr), uint64(count)*stride)
	off := 0
	for _, list := range [][]render.GpuInstance{
		frame.Quads, frame.Shadows, frame.Underines,
		frame.Mono, frame.Sub, frame.Poly,
	} {
		if len(list) == 0 {
			continue
		}
		src := unsafe.Slice((*byte)(unsafe.Pointer(&list[0])), len(list)*int(stride))
		copy(dst[off:], src)
		off += len(src)
	}
	return nil
}

// uploadPaths copies the path tile/curve/paint lists, converting PathCurve to
// the shader's 40-byte stride.
func (r *Renderer) uploadPaths(frame *render.GpuFrame) error {
	if r.tileCount > 0 {
		size := uint64(r.tileCount) * uint64(unsafe.Sizeof(render.PathTileGpu{}))
		if err := r.ensureHost(&r.tiles, size, BufferUsageStorageBuffer); err != nil {
			return err
		}
		copy(unsafe.Slice((*byte)(r.tiles.ptr), size),
			unsafe.Slice((*byte)(unsafe.Pointer(&frame.PathTiles[0])), size))
	}
	if r.curveCount > 0 {
		size := uint64(r.curveCount) * uint64(unsafe.Sizeof(gpuPathCurve{}))
		if err := r.ensureHost(&r.curves, size, BufferUsageStorageBuffer); err != nil {
			return err
		}
		out := unsafe.Slice((*gpuPathCurve)(r.curves.ptr), r.curveCount)
		for i, c := range frame.PathCurves {
			out[i] = gpuPathCurve{
				P0:   [2]float32{c.P0.X, c.P0.Y},
				P1:   [2]float32{c.P1.X, c.P1.Y},
				A:    [2]float32{c.A.X, c.A.Y},
				B:    [2]float32{c.B.X, c.B.Y},
				Sign: c.Sign,
			}
		}
	}
	if r.paintCount > 0 {
		size := uint64(r.paintCount) * uint64(unsafe.Sizeof(render.PathPaintGpu{}))
		if err := r.ensureHost(&r.paints, size, BufferUsageStorageBuffer); err != nil {
			return err
		}
		copy(unsafe.Slice((*byte)(r.paints.ptr), size),
			unsafe.Slice((*byte)(unsafe.Pointer(&frame.PathPaints[0])), size))
	}
	return nil
}

// uploadAtlas mirrors dirty CPU atlas regions into the GPU texture arrays.
func (r *Renderer) uploadAtlas(atlas *render.Atlas) error {
	kinds := [3]render.AtlasKind{render.AtlasMonochrome, render.AtlasPolychrome, render.AtlasSubpixel}
	counts := [3]int{atlas.TextureCount(kinds[0]), atlas.TextureCount(kinds[1]), atlas.TextureCount(kinds[2])}
	rebuilt := [3]bool{}
	for k := 0; k < 3; k++ {
		if counts[k] != r.atlas[k].pages {
			if err := r.recreateAtlas(k, counts[k]); err != nil {
				return err
			}
			rebuilt[k] = true
		}
	}

	r.copies = r.copies[:0]
	for k := 0; k < 3; k++ {
		if !rebuilt[k] {
			continue
		}
		for i := 0; i < counts[k]; i++ {
			data, texW, texH, mono, ok := atlas.Texture(kinds[k], i)
			if !ok || len(data) < texW*texH {
				continue
			}
			bpp := 4
			if mono {
				bpp = 1
				if len(data) < texW*texH {
					continue
				}
			}
			r.enqueueAtlasCopy(k, i, data, texW, texH, bpp, 0, 0, texW, texH)
		}
	}
	for _, d := range atlas.TakeDirtyRegions() {
		k := int(d.Kind)
		if k < 0 || k > 2 || d.TextureIndex < 0 || d.TextureIndex >= counts[k] || rebuilt[k] {
			continue
		}
		data, texW, texH, mono, ok := atlas.Texture(kinds[k], d.TextureIndex)
		if !ok {
			continue
		}
		bpp := 4
		if mono {
			bpp = 1
		}
		x, y, w, h := d.X, d.Y, d.W, d.H
		if d.NewTexture {
			x, y, w, h = 0, 0, texW, texH
		}
		_ = texH
		r.enqueueAtlasCopy(k, d.TextureIndex, data, texW, texH, bpp, x, y, w, h)
	}

	// Pack every queued rectangle into one host-visible staging buffer.
	total := uint64(0)
	for i := range r.copies {
		c := &r.copies[i]
		total += uint64(c.w * c.h * c.row)
	}
	if total == 0 {
		return nil
	}
	if err := r.ensureHost(&r.staging, total, BufferUsageTransferSrc); err != nil {
		return err
	}
	buf := unsafe.Slice((*byte)(r.staging.ptr), total)
	off := uint64(0)
	for i := range r.copies {
		c := &r.copies[i]
		c.off = off
		rowBytes := c.w * c.row
		for y := 0; y < c.h; y++ {
			src := ((c.y+y)*c.texW + c.x) * c.row
			dst := int(off) + y*rowBytes
			if src < 0 || src+rowBytes > len(c.data) {
				break
			}
			copy(buf[dst:dst+rowBytes], c.data[src:src+rowBytes])
		}
		off += uint64(c.h * rowBytes)
	}
	return nil
}

// enqueueAtlasCopy queues one rectangular page upload.
func (r *Renderer) enqueueAtlasCopy(kind, layer int, data []byte, texW, texH, bpp, x, y, w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	if x < 0 || y < 0 || x+w > texW || y+h > texH {
		return
	}
	r.copies = append(r.copies, atlasCopy{
		kind: kind, layer: uint32(layer), x: x, y: y, w: w, h: h,
		data: data, texW: texW, row: bpp,
	})
}

// recreateAtlas replaces one texture array, dropping its previous contents.
func (r *Renderer) recreateAtlas(kind, pages int) error {
	m := &r.atlas[kind]
	if m.image != 0 {
		vk.destroyImageView(r.gpu.device, m.view, nil)
		vk.destroyImage(r.gpu.device, m.image, nil)
		vk.freeMemory(r.gpu.device, m.mem, nil)
		m.image, m.mem, m.view = 0, 0, 0
	}
	layers := pages
	if layers < 1 {
		layers = 1
	}
	format := int32(FormatR8G8B8A8Unorm)
	if kind == 0 {
		format = FormatR8Unorm
	}
	img, mem, err := r.createAtlasImage(format, layers)
	if err != nil {
		return err
	}
	view, err := r.createImageView(img, format, ImageViewType2DArray, ImageAspectColor, uint32(layers))
	if err != nil {
		vk.destroyImage(r.gpu.device, img, nil)
		vk.freeMemory(r.gpu.device, mem, nil)
		return err
	}
	m.image, m.mem, m.view = img, mem, view
	m.layers, m.pages, m.format = layers, pages, format
	m.layout = ImageLayoutUndefined
	r.descDirty = true
	return nil
}

func (r *Renderer) createAtlasImage(format int32, layers int) (Image, uintptr, error) {
	info := VkImageCreateInfo{
		SType:         StructureTypeImageCreateInfo,
		ImageType:     ImageType2D,
		Format:        format,
		Extent:        VkExtent3D{Width: render.AtlasTextureSize, Height: render.AtlasTextureSize, Depth: 1},
		MipLevels:     1,
		ArrayLayers:   uint32(layers),
		Samples:       SampleCount1,
		Tiling:        ImageTilingOptimal,
		Usage:         ImageUsageTransferDst | ImageUsageSampled,
		SharingMode:   SharingModeExclusive,
		InitialLayout: ImageLayoutUndefined,
	}
	var img Image
	if res := vk.createImage(r.gpu.device, &info, nil, &img); res != ResultSuccess {
		return 0, 0, fmt.Errorf("vulkan: create atlas image failed (result %d)", res)
	}
	var req VkMemoryRequirements
	vk.getImageMemoryRequirements(r.gpu.device, img, &req)
	mem, err := r.gpu.allocMemory(req, MemoryPropertyDeviceLocal,
		func(m uintptr, off uint64) int32 { return vk.bindImageMemory(r.gpu.device, img, m, off) })
	if err != nil {
		vk.destroyImage(r.gpu.device, img, nil)
		return 0, 0, err
	}
	return img, mem, nil
}

// recordAtlasCopies writes the queued page uploads into the command buffer,
// transitioning each array into and out of TRANSFER_DST.
func (r *Renderer) recordAtlasCopies() {
	for k := 0; k < 3; k++ {
		m := &r.atlas[k]
		first := true
		for i := range r.copies {
			c := &r.copies[i]
			if c.kind != k {
				continue
			}
			if first {
				r.transitionAtlas(m, m.layout, ImageLayoutTransferDstOptimal,
					PipelineStageTopOfPipe, 0, PipelineStageTransfer, AccessTransferWrite)
				m.layout = ImageLayoutTransferDstOptimal
				first = false
			}
			copyInfo := VkBufferImageCopy{
				BufferOffset: c.off,
				ImageSubresource: VkImageSubresourceLayers{
					AspectMask:     ImageAspectColor,
					MipLevel:       0,
					BaseArrayLayer: c.layer,
					LayerCount:     1,
				},
				ImageOffset: VkOffset3D{X: int32(c.x), Y: int32(c.y), Z: 0},
				ImageExtent: VkExtent3D{Width: uint32(c.w), Height: uint32(c.h), Depth: 1},
			}
			vk.cmdCopyBufferToImage(r.cmdBuffer, r.staging.buf, m.image,
				ImageLayoutTransferDstOptimal, 1, &copyInfo)
		}
		if !first {
			r.transitionAtlas(m, ImageLayoutTransferDstOptimal, ImageLayoutShaderReadOnlyOptimal,
				PipelineStageTransfer, AccessTransferWrite, PipelineStageFragmentShader, AccessShaderRead)
			m.layout = ImageLayoutShaderReadOnlyOptimal
		}
		// A page-less array still needs a defined layout for its descriptor.
		if m.layout == ImageLayoutUndefined {
			r.transitionAtlas(m, ImageLayoutUndefined, ImageLayoutShaderReadOnlyOptimal,
				PipelineStageTopOfPipe, 0, PipelineStageFragmentShader, AccessShaderRead)
			m.layout = ImageLayoutShaderReadOnlyOptimal
		}
	}
}

// transitionAtlas submits one layout transition for the whole array.
func (r *Renderer) transitionAtlas(m *atlasMirror, oldLayout, newLayout int32,
	srcStage, srcAccess, dstStage, dstAccess uint32) {
	barrier := VkImageMemoryBarrier{
		SType:               StructureTypeImageMemoryBarrier,
		SrcAccessMask:       srcAccess,
		DstAccessMask:       dstAccess,
		OldLayout:           oldLayout,
		NewLayout:           newLayout,
		SrcQueueFamilyIndex: QueueFamilyIgnored,
		DstQueueFamilyIndex: QueueFamilyIgnored,
		Image:               m.image,
		SubresourceRange: VkImageSubresourceRange{
			AspectMask:     ImageAspectColor,
			BaseMipLevel:   0,
			LevelCount:     1,
			BaseArrayLayer: 0,
			LayerCount:     uint32(m.layers),
		},
	}
	vk.cmdPipelineBarrier(r.cmdBuffer, srcStage, dstStage, 0, 0, nil, 0, nil, 1, &barrier)
}

// resetFrame drops the recorded frame data.
func (r *Renderer) resetFrame() {
	r.quadCount = 0
	r.shadowCount, r.underCount, r.monoCount, r.subCount, r.polyCount = 0, 0, 0, 0, 0
	r.tileCount, r.curveCount, r.paintCount = 0, 0, 0
	r.batches = nil
	r.sceneVersion = 0
}

// Close releases every GPU object.
func (r *Renderer) Close() {
	if r.gpu == nil {
		return
	}
	g := r.gpu
	vk.deviceWaitIdle(g.device)

	for _, p := range []Pipeline{r.pipeOpaque, r.pipeUber[0], r.pipeUber[1], r.pipePath[0], r.pipePath[1]} {
		if p != 0 {
			vk.destroyPipeline(g.device, p, nil)
		}
	}
	if r.sampler != 0 {
		vk.destroySampler(g.device, r.sampler, nil)
	}
	if r.descPool != 0 {
		vk.destroyDescriptorPool(g.device, r.descPool, nil)
	}
	if r.pipeLayout != 0 {
		vk.destroyPipelineLayout(g.device, r.pipeLayout, nil)
	}
	if r.descLayout != 0 {
		vk.destroyDescriptorSetLayout(g.device, r.descLayout, nil)
	}
	if r.renderPass != 0 {
		vk.destroyRenderPass(g.device, r.renderPass, nil)
	}
	if r.cmdPool != 0 {
		vk.destroyCommandPool(g.device, r.cmdPool, nil)
	}
	if r.fence != 0 {
		vk.destroyFence(g.device, r.fence, nil)
	}
	if r.imageAvailable != 0 {
		vk.destroySemaphore(g.device, r.imageAvailable, nil)
	}
	for _, s := range r.renderFinished {
		vk.destroySemaphore(g.device, s, nil)
	}
	r.renderFinished = nil

	for k := range r.atlas {
		m := &r.atlas[k]
		if m.image != 0 {
			vk.destroyImageView(g.device, m.view, nil)
			vk.destroyImage(g.device, m.image, nil)
			vk.freeMemory(g.device, m.mem, nil)
		}
	}
	for _, b := range []*hostBuffer{&r.vbuf, &r.ubo, &r.inst, &r.tiles, &r.curves, &r.paints, &r.staging} {
		if b.buf != 0 {
			vk.destroyBuffer(g.device, b.buf, nil)
			vk.freeMemory(g.device, b.mem, nil)
			*b = hostBuffer{}
		}
	}
	r.sc.destroy(g)
	r.sc = swapchain{}
	r.gpu = nil
	g.Close()
}
