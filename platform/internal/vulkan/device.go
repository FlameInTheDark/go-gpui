//go:build linux

package vulkan

import (
	"fmt"
	"runtime"
	"unsafe"
)

// GPU owns the instance, physical device, logical device and window surface for
// one window. It is the base the presenter builds its swapchain and pipelines
// on.
type GPU struct {
	instance    Instance
	physical    PhysicalDevice
	device      Device
	queue       Queue
	queueFamily uint32
	surface     Surface
	kind        surfaceKind
	display     uintptr // Display* / wl_display* used for surface creation
	owned       uintptr // Xlib Display* this GPU opened and must close
	memProps    VkPhysicalDeviceMemoryProperties
}

// surfaceKind selects the platform surface extension.
type surfaceKind int

const (
	surfaceX11 surfaceKind = iota
	surfaceWayland
)

// NewGPU creates a Vulkan instance and logical device for the X11 window XID.
func NewGPU(window uintptr) (*GPU, error) {
	return newGPU(surfaceX11, window, 0, 0)
}

// NewWaylandGPU creates a Vulkan instance and logical device for a Wayland
// surface. display and surface are the wl_display* and wl_surface* owned by
// the platform; the caller keeps them alive for the GPU's lifetime.
func NewWaylandGPU(display, surface uintptr) (*GPU, error) {
	return newGPU(surfaceWayland, 0, display, surface)
}

func newGPU(kind surfaceKind, window, wlDisplay, wlSurface uintptr) (*GPU, error) {
	if err := load(); err != nil {
		return nil, err
	}
	g := &GPU{kind: kind}

	appName := cString("go-gpui")
	engineName := cString("go-gpui")
	appInfo := VkApplicationInfo{
		SType:              StructureTypeApplicationInfo,
		PApplicationName:   appName,
		ApplicationVersion: MakeVersion(0, 1, 0),
		PEngineName:        engineName,
		EngineVersion:      MakeVersion(0, 1, 0),
		APIVersion:         MakeVersion(1, 0, 0),
	}
	surfaceExt := "VK_KHR_xlib_surface"
	if kind == surfaceWayland {
		surfaceExt = "VK_KHR_wayland_surface"
	}
	extNames := []string{"VK_KHR_surface", surfaceExt}
	ppExt, extBacking := cStringList(extNames)
	createInfo := VkInstanceCreateInfo{
		SType:                   StructureTypeInstanceCreateInfo,
		PApplicationInfo:        &appInfo,
		EnabledExtensionCount:   uint32(len(extNames)),
		PPEnabledExtensionNames: ppExt,
	}
	if res := vk.createInstance(&createInfo, nil, &g.instance); res != ResultSuccess {
		return nil, fmt.Errorf("vulkan: vkCreateInstance failed (result %d)", res)
	}
	runtime.KeepAlive(appName)
	runtime.KeepAlive(engineName)
	runtime.KeepAlive(extBacking)

	if kind == surfaceWayland && vk.createWaylandSurfaceKHR == nil {
		vk.destroyInstance(g.instance, nil)
		return nil, fmt.Errorf("vulkan: libvulkan does not provide vkCreateWaylandSurfaceKHR")
	}
	if kind == surfaceX11 && vk.createXlibSurfaceKHR == nil {
		vk.destroyInstance(g.instance, nil)
		return nil, fmt.Errorf("vulkan: libvulkan does not provide vkCreateXlibSurfaceKHR")
	}

	var res int32
	if kind == surfaceWayland {
		g.display = wlDisplay
		surfaceInfo := VkWaylandSurfaceCreateInfoKHR{
			SType:   StructureTypeWaylandSurfaceCreateInfoKHR,
			Display: wlDisplay,
			Surface: wlSurface,
		}
		res = vk.createWaylandSurfaceKHR(g.instance, &surfaceInfo, nil, &g.surface)
	} else {
		display, err := openXDisplay()
		if err != nil {
			vk.destroyInstance(g.instance, nil)
			return nil, err
		}
		g.display = display
		g.owned = display
		surfaceInfo := VkXlibSurfaceCreateInfoKHR{
			SType:  StructureTypeXlibSurfaceCreateInfoKHR,
			Dpy:    display,
			Window: window,
		}
		res = vk.createXlibSurfaceKHR(g.instance, &surfaceInfo, nil, &g.surface)
	}
	if res != ResultSuccess {
		g.Close()
		return nil, fmt.Errorf("vulkan: surface creation failed (result %d)", res)
	}

	if err := g.pickPhysicalDevice(); err != nil {
		g.Close()
		return nil, err
	}
	if err := g.createDevice(); err != nil {
		g.Close()
		return nil, err
	}
	return g, nil
}

func (g *GPU) pickPhysicalDevice() error {
	var count uint32
	if res := vk.enumeratePhysicalDevices(g.instance, &count, nil); res != ResultSuccess {
		return fmt.Errorf("vulkan: enumerate physical devices failed (result %d)", res)
	}
	if count == 0 {
		return fmt.Errorf("vulkan: no physical devices")
	}
	devices := make([]PhysicalDevice, count)
	if res := vk.enumeratePhysicalDevices(g.instance, &count, &devices[0]); res != ResultSuccess {
		return fmt.Errorf("vulkan: enumerate physical devices failed (result %d)", res)
	}
	for _, pd := range devices[:count] {
		if g.queueFamilyFor(pd) {
			g.physical = pd
			return nil
		}
	}
	return fmt.Errorf("vulkan: no device with a graphics queue that can present to the window surface")
}

// queueFamilyFor reports whether pd has a queue family with graphics and
// presentation support, and stores its index.
func (g *GPU) queueFamilyFor(pd PhysicalDevice) bool {
	var count uint32
	vk.getPhysicalDeviceQueueFamilyProperties(pd, &count, nil)
	if count == 0 {
		return false
	}
	props := make([]VkQueueFamilyProperties, count)
	vk.getPhysicalDeviceQueueFamilyProperties(pd, &count, &props[0])
	for i := uint32(0); i < count; i++ {
		if props[i].QueueFlags&QueueGraphics == 0 || props[i].QueueCount == 0 {
			continue
		}
		var supported uint32
		if res := vk.getPhysicalDeviceSurfaceSupportKHR(pd, i, g.surface, &supported); res != ResultSuccess {
			continue
		}
		if supported != 0 {
			g.queueFamily = i
			return true
		}
	}
	return false
}

func (g *GPU) createDevice() error {
	priority := float32(1)
	queueInfo := VkDeviceQueueCreateInfo{
		SType:            StructureTypeDeviceQueueCreateInfo,
		QueueFamilyIndex: g.queueFamily,
		QueueCount:       1,
		PQueuePriorities: &priority,
	}
	extNames := []string{"VK_KHR_swapchain"}
	ppExt, extBacking := cStringList(extNames)
	createInfo := VkDeviceCreateInfo{
		SType:                   StructureTypeDeviceCreateInfo,
		QueueCreateInfoCount:    1,
		PQueueCreateInfos:       &queueInfo,
		EnabledExtensionCount:   uint32(len(extNames)),
		PPEnabledExtensionNames: ppExt,
	}
	if res := vk.createDevice(g.physical, &createInfo, nil, &g.device); res != ResultSuccess {
		return fmt.Errorf("vulkan: vkCreateDevice failed (result %d)", res)
	}
	runtime.KeepAlive(extBacking)
	vk.getDeviceQueue(g.device, g.queueFamily, 0, &g.queue)
	vk.getPhysicalDeviceMemoryProperties(g.physical, &g.memProps)
	return nil
}

// Close releases the device, surface and instance.
func (g *GPU) Close() {
	if g.device != 0 {
		vk.deviceWaitIdle(g.device)
		vk.destroyDevice(g.device, nil)
		g.device = 0
	}
	if g.surface != 0 {
		vk.destroySurfaceKHR(g.instance, g.surface, nil)
		g.surface = 0
	}
	if g.instance != 0 {
		vk.destroyInstance(g.instance, nil)
		g.instance = 0
	}
	closeXDisplay(g.owned)
	g.owned = 0
	g.display = 0
}

// findMemoryType returns a memory type index matching bits and props.
func (g *GPU) findMemoryType(bits uint32, props uint32) (uint32, error) {
	for i := uint32(0); i < g.memProps.MemoryTypeCount; i++ {
		if bits&(1<<i) != 0 && g.memProps.MemoryTypes[i].PropertyFlags&props == props {
			return i, nil
		}
	}
	return 0, fmt.Errorf("vulkan: no memory type for 0x%x (property flags 0x%x)", bits, props)
}

// allocMemory allocates and binds a memory block for a resource.
func (g *GPU) allocMemory(req VkMemoryRequirements, props uint32, bind func(mem uintptr, offset uint64) int32) (uintptr, error) {
	index, err := g.findMemoryType(req.MemoryTypeBits, props)
	if err != nil {
		return 0, err
	}
	info := VkMemoryAllocateInfo{
		SType:           StructureTypeMemoryAllocateInfo,
		AllocationSize:  req.Size,
		MemoryTypeIndex: index,
	}
	var mem uintptr
	if res := vk.allocateMemory(g.device, &info, nil, &mem); res != ResultSuccess {
		return 0, fmt.Errorf("vulkan: vkAllocateMemory failed (result %d)", res)
	}
	if res := bind(mem, 0); res != ResultSuccess {
		vk.freeMemory(g.device, mem, nil)
		return 0, fmt.Errorf("vulkan: bind memory failed (result %d)", res)
	}
	return mem, nil
}

// createHostBuffer creates a host-visible, coherent buffer of size bytes.
func (g *GPU) createHostBuffer(size uint64, usage uint32) (Buffer, uintptr, error) {
	info := VkBufferCreateInfo{
		SType:       StructureTypeBufferCreateInfo,
		Size:        size,
		Usage:       usage,
		SharingMode: SharingModeExclusive,
	}
	var buf Buffer
	if res := vk.createBuffer(g.device, &info, nil, &buf); res != ResultSuccess {
		return 0, 0, fmt.Errorf("vulkan: vkCreateBuffer failed (result %d)", res)
	}
	var req VkMemoryRequirements
	vk.getBufferMemoryRequirements(g.device, buf, &req)
	mem, err := g.allocMemory(req, MemoryPropertyHostVisible|MemoryPropertyHostCoherent,
		func(m uintptr, off uint64) int32 { return vk.bindBufferMemory(g.device, buf, m, off) })
	if err != nil {
		vk.destroyBuffer(g.device, buf, nil)
		return 0, 0, err
	}
	return buf, mem, nil
}

// mapBuffer maps a whole host buffer.
func (g *GPU) mapBuffer(mem uintptr, size uint64) (unsafe.Pointer, error) {
	var ptr unsafe.Pointer
	if res := vk.mapMemory(g.device, mem, 0, size, 0, &ptr); res != ResultSuccess {
		return nil, fmt.Errorf("vulkan: vkMapMemory failed (result %d)", res)
	}
	return ptr, nil
}
