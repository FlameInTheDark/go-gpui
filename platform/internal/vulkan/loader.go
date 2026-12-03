//go:build linux

package vulkan

import (
	"fmt"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// vkAPI holds the resolved Vulkan entry points. Every field is a purego
// trampoline into libvulkan.so.1.
type vkAPI struct {
	createInstance                         func(*VkInstanceCreateInfo, unsafe.Pointer, *Instance) int32
	destroyInstance                        func(Instance, unsafe.Pointer)
	enumeratePhysicalDevices               func(Instance, *uint32, *PhysicalDevice) int32
	getPhysicalDeviceQueueFamilyProperties func(PhysicalDevice, *uint32, *VkQueueFamilyProperties)
	getPhysicalDeviceMemoryProperties      func(PhysicalDevice, *VkPhysicalDeviceMemoryProperties)
	getPhysicalDeviceFormatProperties      func(PhysicalDevice, int32, *VkFormatProperties)
	createDevice                           func(PhysicalDevice, *VkDeviceCreateInfo, unsafe.Pointer, *Device) int32
	destroyDevice                          func(Device, unsafe.Pointer)
	getDeviceQueue                         func(Device, uint32, uint32, *Queue)
	deviceWaitIdle                         func(Device) int32

	createXlibSurfaceKHR                    func(Instance, *VkXlibSurfaceCreateInfoKHR, unsafe.Pointer, *Surface) int32
	createWaylandSurfaceKHR                 func(Instance, *VkWaylandSurfaceCreateInfoKHR, unsafe.Pointer, *Surface) int32
	destroySurfaceKHR                       func(Instance, Surface, unsafe.Pointer)
	getPhysicalDeviceSurfaceSupportKHR      func(PhysicalDevice, uint32, Surface, *uint32) int32
	getPhysicalDeviceSurfaceCapabilitiesKHR func(PhysicalDevice, Surface, *VkSurfaceCapabilitiesKHR) int32
	getPhysicalDeviceSurfaceFormatsKHR      func(PhysicalDevice, Surface, *uint32, *VkSurfaceFormatKHR) int32
	getPhysicalDeviceSurfacePresentModesKHR func(PhysicalDevice, Surface, *uint32, *int32) int32

	createSwapchainKHR    func(Device, *VkSwapchainCreateInfoKHR, unsafe.Pointer, *Swapchain) int32
	destroySwapchainKHR   func(Device, Swapchain, unsafe.Pointer)
	getSwapchainImagesKHR func(Device, Swapchain, *uint32, *Image) int32
	acquireNextImageKHR   func(Device, Swapchain, uint64, Semaphore, Fence, *uint32) int32
	queuePresentKHR       func(Queue, *VkPresentInfoKHR) int32

	createImage                 func(Device, *VkImageCreateInfo, unsafe.Pointer, *Image) int32
	destroyImage                func(Device, Image, unsafe.Pointer)
	getImageMemoryRequirements  func(Device, Image, *VkMemoryRequirements)
	bindImageMemory             func(Device, Image, uintptr, uint64) int32
	createImageView             func(Device, *VkImageViewCreateInfo, unsafe.Pointer, *ImageView) int32
	destroyImageView            func(Device, ImageView, unsafe.Pointer)
	createBuffer                func(Device, *VkBufferCreateInfo, unsafe.Pointer, *Buffer) int32
	destroyBuffer               func(Device, Buffer, unsafe.Pointer)
	getBufferMemoryRequirements func(Device, Buffer, *VkMemoryRequirements)
	bindBufferMemory            func(Device, Buffer, uintptr, uint64) int32
	allocateMemory              func(Device, *VkMemoryAllocateInfo, unsafe.Pointer, *uintptr) int32
	freeMemory                  func(Device, uintptr, unsafe.Pointer)
	mapMemory                   func(Device, uintptr, uint64, uint64, uint32, *unsafe.Pointer) int32
	unmapMemory                 func(Device, uintptr)
	createSampler               func(Device, *VkSamplerCreateInfo, unsafe.Pointer, *Sampler) int32
	destroySampler              func(Device, Sampler, unsafe.Pointer)

	createShaderModule         func(Device, *VkShaderModuleCreateInfo, unsafe.Pointer, *ShaderModule) int32
	destroyShaderModule        func(Device, ShaderModule, unsafe.Pointer)
	createDescriptorSetLayout  func(Device, *VkDescriptorSetLayoutCreateInfo, unsafe.Pointer, *DescriptorSetLayout) int32
	destroyDescriptorSetLayout func(Device, DescriptorSetLayout, unsafe.Pointer)
	createPipelineLayout       func(Device, *VkPipelineLayoutCreateInfo, unsafe.Pointer, *PipelineLayout) int32
	destroyPipelineLayout      func(Device, PipelineLayout, unsafe.Pointer)
	createDescriptorPool       func(Device, *VkDescriptorPoolCreateInfo, unsafe.Pointer, *DescriptorPool) int32
	destroyDescriptorPool      func(Device, DescriptorPool, unsafe.Pointer)
	allocateDescriptorSets     func(Device, *VkDescriptorSetAllocateInfo, *DescriptorSet) int32
	updateDescriptorSets       func(Device, uint32, *VkWriteDescriptorSet, uint32, unsafe.Pointer)
	createRenderPass           func(Device, *VkRenderPassCreateInfo, unsafe.Pointer, *RenderPass) int32
	destroyRenderPass          func(Device, RenderPass, unsafe.Pointer)
	createFramebuffer          func(Device, *VkFramebufferCreateInfo, unsafe.Pointer, *Framebuffer) int32
	destroyFramebuffer         func(Device, Framebuffer, unsafe.Pointer)
	createGraphicsPipelines    func(Device, uintptr, uint32, *VkGraphicsPipelineCreateInfo, unsafe.Pointer, *Pipeline) int32
	destroyPipeline            func(Device, Pipeline, unsafe.Pointer)

	createCommandPool      func(Device, *VkCommandPoolCreateInfo, unsafe.Pointer, *CommandPool) int32
	destroyCommandPool     func(Device, CommandPool, unsafe.Pointer)
	allocateCommandBuffers func(Device, *VkCommandBufferAllocateInfo, *CommandBuffer) int32
	beginCommandBuffer     func(CommandBuffer, *VkCommandBufferBeginInfo) int32
	endCommandBuffer       func(CommandBuffer) int32
	cmdBeginRenderPass     func(CommandBuffer, *VkRenderPassBeginInfo, int32)
	cmdEndRenderPass       func(CommandBuffer)
	cmdBindPipeline        func(CommandBuffer, int32, Pipeline)
	cmdBindDescriptorSets  func(CommandBuffer, int32, PipelineLayout, uint32, uint32, *DescriptorSet, uint32, *uint32)
	cmdBindVertexBuffers   func(CommandBuffer, uint32, uint32, *Buffer, *uint64)
	cmdSetViewport         func(CommandBuffer, uint32, uint32, *VkViewport)
	cmdSetScissor          func(CommandBuffer, uint32, uint32, *VkRect2D)
	cmdDraw                func(CommandBuffer, uint32, uint32, uint32, uint32)
	cmdPipelineBarrier     func(CommandBuffer, uint32, uint32, uint32, uint32, *VkMemoryBarrier, uint32, unsafe.Pointer, uint32, *VkImageMemoryBarrier)
	cmdCopyBufferToImage   func(CommandBuffer, Buffer, Image, int32, uint32, *VkBufferImageCopy)

	createFence      func(Device, *VkFenceCreateInfo, unsafe.Pointer, *Fence) int32
	destroyFence     func(Device, Fence, unsafe.Pointer)
	waitForFences    func(Device, uint32, *Fence, uint32, uint64) int32
	resetFences      func(Device, uint32, *Fence) int32
	createSemaphore  func(Device, *VkSemaphoreCreateInfo, unsafe.Pointer, *Semaphore) int32
	destroySemaphore func(Device, Semaphore, unsafe.Pointer)
	queueSubmit      func(Queue, uint32, *VkSubmitInfo, Fence) int32
	queueWaitIdle    func(Queue) int32
}

var (
	vk       vkAPI
	vkHandle uintptr

	loadOnce sync.Once
	loadErr  error
)

// Available reports whether the Vulkan loader could be loaded.
func Available() bool { return load() == nil }

func load() error {
	loadOnce.Do(func() {
		lib, err := purego.Dlopen("libvulkan.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			loadErr = fmt.Errorf("vulkan: load libvulkan.so.1: %w", err)
			return
		}
		vkHandle = lib
		bindings := []struct {
			name string
			dest any
		}{
			{"vkCreateInstance", &vk.createInstance},
			{"vkDestroyInstance", &vk.destroyInstance},
			{"vkEnumeratePhysicalDevices", &vk.enumeratePhysicalDevices},
			{"vkGetPhysicalDeviceQueueFamilyProperties", &vk.getPhysicalDeviceQueueFamilyProperties},
			{"vkGetPhysicalDeviceMemoryProperties", &vk.getPhysicalDeviceMemoryProperties},
			{"vkGetPhysicalDeviceFormatProperties", &vk.getPhysicalDeviceFormatProperties},
			{"vkCreateDevice", &vk.createDevice},
			{"vkDestroyDevice", &vk.destroyDevice},
			{"vkGetDeviceQueue", &vk.getDeviceQueue},
			{"vkDeviceWaitIdle", &vk.deviceWaitIdle},

			{"vkDestroySurfaceKHR", &vk.destroySurfaceKHR},
			{"vkGetPhysicalDeviceSurfaceSupportKHR", &vk.getPhysicalDeviceSurfaceSupportKHR},
			{"vkGetPhysicalDeviceSurfaceCapabilitiesKHR", &vk.getPhysicalDeviceSurfaceCapabilitiesKHR},
			{"vkGetPhysicalDeviceSurfaceFormatsKHR", &vk.getPhysicalDeviceSurfaceFormatsKHR},
			{"vkGetPhysicalDeviceSurfacePresentModesKHR", &vk.getPhysicalDeviceSurfacePresentModesKHR},

			{"vkCreateSwapchainKHR", &vk.createSwapchainKHR},
			{"vkDestroySwapchainKHR", &vk.destroySwapchainKHR},
			{"vkGetSwapchainImagesKHR", &vk.getSwapchainImagesKHR},
			{"vkAcquireNextImageKHR", &vk.acquireNextImageKHR},
			{"vkQueuePresentKHR", &vk.queuePresentKHR},

			{"vkCreateImage", &vk.createImage},
			{"vkDestroyImage", &vk.destroyImage},
			{"vkGetImageMemoryRequirements", &vk.getImageMemoryRequirements},
			{"vkBindImageMemory", &vk.bindImageMemory},
			{"vkCreateImageView", &vk.createImageView},
			{"vkDestroyImageView", &vk.destroyImageView},
			{"vkCreateBuffer", &vk.createBuffer},
			{"vkDestroyBuffer", &vk.destroyBuffer},
			{"vkGetBufferMemoryRequirements", &vk.getBufferMemoryRequirements},
			{"vkBindBufferMemory", &vk.bindBufferMemory},
			{"vkAllocateMemory", &vk.allocateMemory},
			{"vkFreeMemory", &vk.freeMemory},
			{"vkMapMemory", &vk.mapMemory},
			{"vkUnmapMemory", &vk.unmapMemory},
			{"vkCreateSampler", &vk.createSampler},
			{"vkDestroySampler", &vk.destroySampler},

			{"vkCreateShaderModule", &vk.createShaderModule},
			{"vkDestroyShaderModule", &vk.destroyShaderModule},
			{"vkCreateDescriptorSetLayout", &vk.createDescriptorSetLayout},
			{"vkDestroyDescriptorSetLayout", &vk.destroyDescriptorSetLayout},
			{"vkCreatePipelineLayout", &vk.createPipelineLayout},
			{"vkDestroyPipelineLayout", &vk.destroyPipelineLayout},
			{"vkCreateDescriptorPool", &vk.createDescriptorPool},
			{"vkDestroyDescriptorPool", &vk.destroyDescriptorPool},
			{"vkAllocateDescriptorSets", &vk.allocateDescriptorSets},
			{"vkUpdateDescriptorSets", &vk.updateDescriptorSets},
			{"vkCreateRenderPass", &vk.createRenderPass},
			{"vkDestroyRenderPass", &vk.destroyRenderPass},
			{"vkCreateFramebuffer", &vk.createFramebuffer},
			{"vkDestroyFramebuffer", &vk.destroyFramebuffer},
			{"vkCreateGraphicsPipelines", &vk.createGraphicsPipelines},
			{"vkDestroyPipeline", &vk.destroyPipeline},

			{"vkCreateCommandPool", &vk.createCommandPool},
			{"vkDestroyCommandPool", &vk.destroyCommandPool},
			{"vkAllocateCommandBuffers", &vk.allocateCommandBuffers},
			{"vkBeginCommandBuffer", &vk.beginCommandBuffer},
			{"vkEndCommandBuffer", &vk.endCommandBuffer},
			{"vkCmdBeginRenderPass", &vk.cmdBeginRenderPass},
			{"vkCmdEndRenderPass", &vk.cmdEndRenderPass},
			{"vkCmdBindPipeline", &vk.cmdBindPipeline},
			{"vkCmdBindDescriptorSets", &vk.cmdBindDescriptorSets},
			{"vkCmdBindVertexBuffers", &vk.cmdBindVertexBuffers},
			{"vkCmdSetViewport", &vk.cmdSetViewport},
			{"vkCmdSetScissor", &vk.cmdSetScissor},
			{"vkCmdDraw", &vk.cmdDraw},
			{"vkCmdPipelineBarrier", &vk.cmdPipelineBarrier},
			{"vkCmdCopyBufferToImage", &vk.cmdCopyBufferToImage},

			{"vkCreateFence", &vk.createFence},
			{"vkDestroyFence", &vk.destroyFence},
			{"vkWaitForFences", &vk.waitForFences},
			{"vkResetFences", &vk.resetFences},
			{"vkCreateSemaphore", &vk.createSemaphore},
			{"vkDestroySemaphore", &vk.destroySemaphore},
			{"vkQueueSubmit", &vk.queueSubmit},
			{"vkQueueWaitIdle", &vk.queueWaitIdle},
		}
		for _, b := range bindings {
			sym, err := purego.Dlsym(vkHandle, b.name)
			if err != nil {
				loadErr = fmt.Errorf("vulkan: resolve %s: %w", b.name, err)
				return
			}
			purego.RegisterFunc(b.dest, sym)
		}
		// Platform surface entry points are optional: the loader always
		// provides the surface API, but an X11-only or Wayland-only build
		// may omit one of the platform constructors, and failing the whole
		// loader there would disable the other backend too.
		optional := []struct {
			name string
			dest any
		}{
			{"vkCreateXlibSurfaceKHR", &vk.createXlibSurfaceKHR},
			{"vkCreateWaylandSurfaceKHR", &vk.createWaylandSurfaceKHR},
		}
		for _, b := range optional {
			if sym, err := purego.Dlsym(vkHandle, b.name); err == nil {
				purego.RegisterFunc(b.dest, sym)
			}
		}
	})
	return loadErr
}

// cString returns a NUL-terminated copy of s.
func cString(s string) *byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return &b[0]
}

// cStringList builds the pointer array Vulkan expects for extension names and
// returns the backing bytes so the caller can keep them alive.
func cStringList(names []string) (**byte, []byte) {
	size := 0
	for _, name := range names {
		size += len(name) + 1
	}
	backing := make([]byte, 0, size)
	offsets := make([]int, len(names))
	for i, name := range names {
		offsets[i] = len(backing)
		backing = append(backing, name...)
		backing = append(backing, 0)
	}
	// Resolve pointers only after the backing slice reached its final
	// address: appending earlier would invalidate previously taken pointers.
	ptrs := make([]*byte, len(names))
	for i, off := range offsets {
		ptrs[i] = (*byte)(unsafe.Pointer(&backing[off]))
	}
	return &ptrs[0], backing
}
