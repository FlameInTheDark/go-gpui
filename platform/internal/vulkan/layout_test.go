package vulkan

import (
	"testing"
	"unsafe"
)

// TestStructLayouts pins every struct passed to the Vulkan loader against its
// C size on 64-bit hosts. A mismatch would make the driver read or write the
// wrong bytes, so these sizes are part of the binding's contract.
func TestStructLayouts(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("layout sizes are pinned for 64-bit hosts")
	}
	cases := []struct {
		name string
		got  uintptr
		want uintptr
	}{
		{"VkApplicationInfo", unsafe.Sizeof(VkApplicationInfo{}), 48},
		{"VkInstanceCreateInfo", unsafe.Sizeof(VkInstanceCreateInfo{}), 64},
		{"VkQueueFamilyProperties", unsafe.Sizeof(VkQueueFamilyProperties{}), 24},
		{"VkDeviceQueueCreateInfo", unsafe.Sizeof(VkDeviceQueueCreateInfo{}), 40},
		{"VkDeviceCreateInfo", unsafe.Sizeof(VkDeviceCreateInfo{}), 72},
		{"VkXlibSurfaceCreateInfoKHR", unsafe.Sizeof(VkXlibSurfaceCreateInfoKHR{}), 40},
		{"VkWaylandSurfaceCreateInfoKHR", unsafe.Sizeof(VkWaylandSurfaceCreateInfoKHR{}), 40},
		{"VkSurfaceCapabilitiesKHR", unsafe.Sizeof(VkSurfaceCapabilitiesKHR{}), 52},
		{"VkSurfaceFormatKHR", unsafe.Sizeof(VkSurfaceFormatKHR{}), 8},
		{"VkSwapchainCreateInfoKHR", unsafe.Sizeof(VkSwapchainCreateInfoKHR{}), 104},
		{"VkImageCreateInfo", unsafe.Sizeof(VkImageCreateInfo{}), 88},
		{"VkImageSubresourceRange", unsafe.Sizeof(VkImageSubresourceRange{}), 20},
		{"VkImageViewCreateInfo", unsafe.Sizeof(VkImageViewCreateInfo{}), 80},
		{"VkBufferCreateInfo", unsafe.Sizeof(VkBufferCreateInfo{}), 56},
		{"VkMemoryRequirements", unsafe.Sizeof(VkMemoryRequirements{}), 24},
		{"VkMemoryAllocateInfo", unsafe.Sizeof(VkMemoryAllocateInfo{}), 32},
		{"VkPhysicalDeviceMemoryProperties", unsafe.Sizeof(VkPhysicalDeviceMemoryProperties{}), 520},
		{"VkImageMemoryBarrier", unsafe.Sizeof(VkImageMemoryBarrier{}), 72},
		{"VkBufferImageCopy", unsafe.Sizeof(VkBufferImageCopy{}), 56},
		{"VkShaderModuleCreateInfo", unsafe.Sizeof(VkShaderModuleCreateInfo{}), 40},
		{"VkPipelineShaderStageCreateInfo", unsafe.Sizeof(VkPipelineShaderStageCreateInfo{}), 48},
		{"VkVertexInputBindingDescription", unsafe.Sizeof(VkVertexInputBindingDescription{}), 12},
		{"VkVertexInputAttributeDescription", unsafe.Sizeof(VkVertexInputAttributeDescription{}), 16},
		{"VkPipelineVertexInputStateCreateInfo", unsafe.Sizeof(VkPipelineVertexInputStateCreateInfo{}), 48},
		{"VkPipelineInputAssemblyStateCreateInfo", unsafe.Sizeof(VkPipelineInputAssemblyStateCreateInfo{}), 32},
		{"VkPipelineViewportStateCreateInfo", unsafe.Sizeof(VkPipelineViewportStateCreateInfo{}), 48},
		{"VkPipelineRasterizationStateCreateInfo", unsafe.Sizeof(VkPipelineRasterizationStateCreateInfo{}), 64},
		{"VkPipelineMultisampleStateCreateInfo", unsafe.Sizeof(VkPipelineMultisampleStateCreateInfo{}), 48},
		{"VkPipelineDepthStencilStateCreateInfo", unsafe.Sizeof(VkPipelineDepthStencilStateCreateInfo{}), 104},
		{"VkPipelineColorBlendAttachmentState", unsafe.Sizeof(VkPipelineColorBlendAttachmentState{}), 32},
		{"VkPipelineColorBlendStateCreateInfo", unsafe.Sizeof(VkPipelineColorBlendStateCreateInfo{}), 56},
		{"VkPipelineDynamicStateCreateInfo", unsafe.Sizeof(VkPipelineDynamicStateCreateInfo{}), 32},
		{"VkGraphicsPipelineCreateInfo", unsafe.Sizeof(VkGraphicsPipelineCreateInfo{}), 144},
		{"VkDescriptorSetLayoutBinding", unsafe.Sizeof(VkDescriptorSetLayoutBinding{}), 24},
		{"VkDescriptorSetLayoutCreateInfo", unsafe.Sizeof(VkDescriptorSetLayoutCreateInfo{}), 32},
		{"VkPipelineLayoutCreateInfo", unsafe.Sizeof(VkPipelineLayoutCreateInfo{}), 48},
		{"VkDescriptorPoolSize", unsafe.Sizeof(VkDescriptorPoolSize{}), 8},
		{"VkDescriptorPoolCreateInfo", unsafe.Sizeof(VkDescriptorPoolCreateInfo{}), 40},
		{"VkDescriptorSetAllocateInfo", unsafe.Sizeof(VkDescriptorSetAllocateInfo{}), 40},
		{"VkDescriptorImageInfo", unsafe.Sizeof(VkDescriptorImageInfo{}), 24},
		{"VkDescriptorBufferInfo", unsafe.Sizeof(VkDescriptorBufferInfo{}), 24},
		{"VkWriteDescriptorSet", unsafe.Sizeof(VkWriteDescriptorSet{}), 64},
		{"VkSamplerCreateInfo", unsafe.Sizeof(VkSamplerCreateInfo{}), 80},
		{"VkAttachmentDescription", unsafe.Sizeof(VkAttachmentDescription{}), 36},
		{"VkAttachmentReference", unsafe.Sizeof(VkAttachmentReference{}), 8},
		{"VkSubpassDescription", unsafe.Sizeof(VkSubpassDescription{}), 72},
		{"VkSubpassDependency", unsafe.Sizeof(VkSubpassDependency{}), 28},
		{"VkRenderPassCreateInfo", unsafe.Sizeof(VkRenderPassCreateInfo{}), 64},
		{"VkFramebufferCreateInfo", unsafe.Sizeof(VkFramebufferCreateInfo{}), 64},
		{"VkCommandPoolCreateInfo", unsafe.Sizeof(VkCommandPoolCreateInfo{}), 24},
		{"VkCommandBufferAllocateInfo", unsafe.Sizeof(VkCommandBufferAllocateInfo{}), 32},
		{"VkCommandBufferBeginInfo", unsafe.Sizeof(VkCommandBufferBeginInfo{}), 32},
		{"VkSubmitInfo", unsafe.Sizeof(VkSubmitInfo{}), 72},
		{"VkPresentInfoKHR", unsafe.Sizeof(VkPresentInfoKHR{}), 64},
		{"VkFenceCreateInfo", unsafe.Sizeof(VkFenceCreateInfo{}), 24},
		{"VkSemaphoreCreateInfo", unsafe.Sizeof(VkSemaphoreCreateInfo{}), 24},
		{"VkMemoryBarrier", unsafe.Sizeof(VkMemoryBarrier{}), 24},
		{"VkClearValue", unsafe.Sizeof(VkClearValue{}), 16},
		{"VkRenderPassBeginInfo", unsafe.Sizeof(VkRenderPassBeginInfo{}), 64},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("sizeof %s = %d, want %d", c.name, c.got, c.want)
		}
	}
}
