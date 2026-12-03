//go:build linux

package wayland

import (
	"sync"
	"unsafe"
)

// ---------------------------------------------------------------------------
// xdg-shell protocol interfaces
//
// libwayland does not ship the xdg-shell interfaces; a normal client links
// generated code. This package builds the same wl_interface tables at runtime.
// Signatures and opcodes follow the stable xdg-shell protocol, version 1, which
// is all this backend uses.
// ---------------------------------------------------------------------------

// xdgShell holds the interface tables for the version of xdg-shell we bind.
type xdgShell struct {
	wmBase     *wlInterface
	surface    *wlInterface
	toplevel   *wlInterface
	positioner *wlInterface
	popup      *wlInterface
}

var (
	xdgOnce   sync.Once
	xdgTables xdgShell

	// Keeps the C strings and type arrays the interface tables point at alive.
	xdgStrings [][]byte
	xdgTypes   [][]*wlInterface
	xdgMsgs    [][]wlMessage
)

func xdg() *xdgShell {
	xdgOnce.Do(buildXDG)
	return &xdgTables
}

func xdgMessage(name, signature string, types ...*wlInterface) wlMessage {
	m := wlMessage{
		Name:      cstr(name, &xdgStrings),
		Signature: cstr(signature, &xdgStrings),
	}
	if len(types) > 0 {
		arr := make([]*wlInterface, len(types))
		copy(arr, types)
		xdgTypes = append(xdgTypes, arr)
		m.Types = uintptr(unsafe.Pointer(&arr[0]))
	}
	return m
}

func xdgMessages(msgs []wlMessage) (int32, uintptr) {
	if len(msgs) == 0 {
		return 0, 0
	}
	xdgMsgs = append(xdgMsgs, msgs)
	return int32(len(msgs)), uintptr(unsafe.Pointer(&msgs[0]))
}

func xdgInterface(name string, version int32, reqs, events []wlMessage) wlInterface {
	methodCount, methods := xdgMessages(reqs)
	eventCount, evs := xdgMessages(events)
	return wlInterface{
		Name:        cstr(name, &xdgStrings),
		Version:     version,
		MethodCount: methodCount,
		Methods:     methods,
		EventCount:  eventCount,
		Events:      evs,
	}
}

func buildXDG() {
	// xdg_positioner (v1)
	positioner := xdgInterface("xdg_positioner", 1, []wlMessage{
		xdgMessage("destroy", ""),
		xdgMessage("set_size", "ii"),
		xdgMessage("set_anchor_rect", "iiii"),
		xdgMessage("set_anchor", "u"),
		xdgMessage("set_gravity", "u"),
		xdgMessage("set_constraint_adjustment", "u"),
		xdgMessage("set_offset", "ii"),
	}, nil)

	// xdg_toplevel (v1)
	var toplevel wlInterface
	toplevel = xdgInterface("xdg_toplevel", 1, []wlMessage{
		xdgMessage("destroy", ""),
		xdgMessage("set_parent", "?o", &toplevel),
		xdgMessage("set_title", "s"),
		xdgMessage("set_app_id", "s"),
		xdgMessage("show_window_menu", "ouii", ifaceSeat),
		xdgMessage("move", "ou", ifaceSeat),
		xdgMessage("resize", "ouu", ifaceSeat),
		xdgMessage("set_max_size", "ii"),
		xdgMessage("set_min_size", "ii"),
		xdgMessage("set_maximized", ""),
		xdgMessage("unset_maximized", ""),
		xdgMessage("set_fullscreen", "?o", ifaceOutput),
		xdgMessage("unset_fullscreen", ""),
		xdgMessage("set_minimized", ""),
	}, []wlMessage{
		xdgMessage("configure", "iia"),
		xdgMessage("close", ""),
	})

	// xdg_popup (v1) is only referenced by get_popup, which is never called.
	popup := xdgInterface("xdg_popup", 1, []wlMessage{
		xdgMessage("destroy", ""),
		xdgMessage("grab", "ou", ifaceSeat),
	}, []wlMessage{
		xdgMessage("configure", "iiii"),
		xdgMessage("popup_done", ""),
	})

	// xdg_surface (v1)
	var surface wlInterface
	surface = xdgInterface("xdg_surface", 1, []wlMessage{
		xdgMessage("destroy", ""),
		xdgMessage("get_toplevel", "n", &toplevel),
		xdgMessage("get_popup", "n?oo", &popup, &surface, &positioner),
		xdgMessage("set_window_geometry", "iiii"),
		xdgMessage("ack_configure", "u"),
	}, []wlMessage{
		xdgMessage("configure", "u"),
	})

	// xdg_wm_base (v1)
	wmBase := xdgInterface("xdg_wm_base", 1, []wlMessage{
		xdgMessage("destroy", ""),
		xdgMessage("create_positioner", "n", &positioner),
		xdgMessage("get_xdg_surface", "no", &surface, ifaceSurface),
		xdgMessage("pong", "u"),
	}, []wlMessage{
		xdgMessage("ping", "u"),
	})

	xdgTables = xdgShell{
		wmBase:     &wmBase,
		surface:    &surface,
		toplevel:   &toplevel,
		positioner: &positioner,
		popup:      &popup,
	}
}
