package main

import (
	"errors"
	"fmt"

	"github.com/ebitengine/purego"
)

// The functions of GTK and WebKitGTK that the window needs. They are loaded when the program starts,
// so it can be built without these libraries and say which one is missing.
var (
	gtkInitCheck            func(argc, argv uintptr) bool
	gtkWindowNew            func(kind int32) uintptr
	gtkWindowSetTitle       func(window uintptr, title string)
	gtkWindowSetDefaultSize func(window uintptr, width, height int32)
	gtkWindowSetIconName    func(window uintptr, name string)
	gtkWindowSetTransient   func(window, parent uintptr)
	gtkWindowSetModal       func(window uintptr, modal bool)
	gtkWindowSetResizable   func(window uintptr, resizable bool)
	gtkWindowSetDecorated   func(window uintptr, decorated bool)
	gtkWindowBeginMove      func(window uintptr, button, x, y int32, time uint32)
	gtkWindowBeginResize    func(window uintptr, edge, button, x, y int32, time uint32)
	gtkWindowIconify        func(window uintptr)
	gtkWindowMaximize       func(window uintptr)
	gtkWindowUnmaximize     func(window uintptr)
	gtkWindowIsMaximized    func(window uintptr) bool
	gtkWindowClose          func(window uintptr)
	gtkWindowGetSize        func(window uintptr, width, height *int32)
	gtkWidgetSetSizeRequest func(widget uintptr, width, height int32)
	gtkWidgetShowAll        func(widget uintptr)
	gtkWidgetDestroy        func(widget uintptr)
	gtkWidgetSetMargin      [4]func(widget uintptr, margin int32)
	gtkContainerAdd         func(container, widget uintptr)
	gtkMain                 func()
	gtkMainQuit             func()
	gtkSettingsGetDefault   func() uintptr
	gtkDialogNew            func() uintptr
	gtkDialogGetContentArea func(dialog uintptr) uintptr
	gtkDialogAddButton      func(dialog uintptr, text string, answer int32) uintptr
	gtkDialogRun            func(dialog uintptr) int32
	gtkLabelNew             func(text string) uintptr
	gtkLabelSetLineWrap     func(label uintptr, wrap bool)
	gtkLabelSetMaxWidth     func(label uintptr, characters int32)

	gdkDisplayGetDefault func() uintptr
	gdkDisplayGetSeat    func(display uintptr) uintptr
	gdkSeatGetPointer    func(seat uintptr) uintptr
	gdkDeviceGetPosition func(device, screen uintptr, x, y *int32)

	gIdleAdd           func(callback, data uintptr) uint32
	gSetPrgname        func(name string)
	gFree              func(memory uintptr)
	gSignalConnectData func(object uintptr, signal string, callback, data, destroy uintptr, flags int32) uint64
	gObjectSetProperty func(object uintptr, name string, value *gValue)
	gValueInit         func(value *gValue, kind uintptr) uintptr
	gValueSetBoolean   func(value *gValue, on bool)
	gGetUserSpecialDir func(directory int32) string
	gFilenameToURI     func(path string, host, err uintptr) uintptr

	webViewNew              func(manager uintptr) uintptr
	webViewLoadURI          func(view uintptr, address string)
	webViewSetBackground    func(view uintptr, colour *rgba)
	webViewSetZoom          func(view uintptr, level float64)
	contentManagerNew       func() uintptr
	contentManagerAddScript func(manager, script uintptr)
	contentManagerRegister  func(manager uintptr, name string) bool
	userScriptNew           func(source string, frames, time int32, allow, block uintptr) uintptr
	resultGetValue          func(result uintptr) uintptr
	valueToString           func(value uintptr) uintptr
	webContextGetDefault    func() uintptr
	webContextGetCookies    func(context uintptr) uintptr
	cookiesSetStorage       func(cookies uintptr, file string, kind int32)
	webViewRunScript        func(view uintptr, script string, cancellable, callback, data uintptr)
	downloadGetDestination  func(download uintptr) string
	downloadSetDestination  func(download uintptr, address string)
	policyDecisionDownload  func(decision uintptr)
	responseDecisionCanShow func(decision uintptr) bool
)

// gValue, gError and rgba have the layout of GValue, GError and GdkRGBA.
type gValue struct {
	kind uintptr
	data [2]uint64
}

type gError struct {
	domain  uint32
	code    int32
	message uintptr
}

type rgba struct{ red, green, blue, alpha float64 }

const typeBoolean = 5 << 2 // G_TYPE_BOOLEAN

func loadLibraries() error {
	webkit, err := openFirst("libwebkit2gtk-4.1.so.0", "libwebkit2gtk-4.0.so.37")
	if err != nil {
		return errors.New("WebKitGTK is missing. On Debian and Ubuntu: sudo apt install libwebkit2gtk-4.1-0")
	}
	gtk, err := openFirst("libgtk-3.so.0")
	if err != nil {
		return err
	}
	for name, function := range map[string]any{
		"gtk_init_check": &gtkInitCheck, "gtk_window_new": &gtkWindowNew, "gtk_window_set_title": &gtkWindowSetTitle,
		"gtk_window_set_default_size": &gtkWindowSetDefaultSize, "gtk_window_set_icon_name": &gtkWindowSetIconName,
		"gtk_window_set_transient_for": &gtkWindowSetTransient, "gtk_window_set_modal": &gtkWindowSetModal, "gtk_window_set_resizable": &gtkWindowSetResizable,
		"gtk_widget_set_size_request": &gtkWidgetSetSizeRequest, "gtk_widget_show_all": &gtkWidgetShowAll, "gtk_widget_destroy": &gtkWidgetDestroy,
		"gtk_widget_set_margin_top": &gtkWidgetSetMargin[0], "gtk_widget_set_margin_bottom": &gtkWidgetSetMargin[1],
		"gtk_widget_set_margin_start": &gtkWidgetSetMargin[2], "gtk_widget_set_margin_end": &gtkWidgetSetMargin[3],
		"gtk_container_add": &gtkContainerAdd, "gtk_main": &gtkMain, "gtk_main_quit": &gtkMainQuit, "gtk_settings_get_default": &gtkSettingsGetDefault,
		"gtk_dialog_new": &gtkDialogNew, "gtk_dialog_get_content_area": &gtkDialogGetContentArea, "gtk_dialog_add_button": &gtkDialogAddButton,
		"gtk_dialog_run": &gtkDialogRun, "gtk_label_new": &gtkLabelNew, "gtk_label_set_line_wrap": &gtkLabelSetLineWrap, "gtk_label_set_max_width_chars": &gtkLabelSetMaxWidth,
		"gtk_window_set_decorated": &gtkWindowSetDecorated, "gtk_window_begin_move_drag": &gtkWindowBeginMove, "gtk_window_begin_resize_drag": &gtkWindowBeginResize,
		"gtk_window_iconify": &gtkWindowIconify, "gtk_window_maximize": &gtkWindowMaximize, "gtk_window_unmaximize": &gtkWindowUnmaximize,
		"gtk_window_is_maximized": &gtkWindowIsMaximized, "gtk_window_close": &gtkWindowClose, "gtk_window_get_size": &gtkWindowGetSize,
		// GTK brings GDK and GLib along
		"gdk_display_get_default": &gdkDisplayGetDefault, "gdk_display_get_default_seat": &gdkDisplayGetSeat, "gdk_seat_get_pointer": &gdkSeatGetPointer, "gdk_device_get_position": &gdkDeviceGetPosition,
		"g_idle_add": &gIdleAdd, "g_set_prgname": &gSetPrgname, "g_free": &gFree, "g_signal_connect_data": &gSignalConnectData,
		"g_object_set_property": &gObjectSetProperty, "g_value_init": &gValueInit, "g_value_set_boolean": &gValueSetBoolean,
		"g_get_user_special_dir": &gGetUserSpecialDir, "g_filename_to_uri": &gFilenameToURI,
	} {
		purego.RegisterLibFunc(function, gtk, name)
	}
	for name, function := range map[string]any{
		"webkit_web_view_new_with_user_content_manager": &webViewNew, "webkit_web_view_load_uri": &webViewLoadURI, "webkit_web_view_set_background_color": &webViewSetBackground, "webkit_web_view_set_zoom_level": &webViewSetZoom,
		"webkit_user_content_manager_new": &contentManagerNew, "webkit_user_content_manager_add_script": &contentManagerAddScript,
		"webkit_user_content_manager_register_script_message_handler": &contentManagerRegister, "webkit_user_script_new": &userScriptNew,
		"webkit_javascript_result_get_js_value": &resultGetValue, "jsc_value_to_string": &valueToString,
		"webkit_web_context_get_default": &webContextGetDefault, "webkit_web_context_get_cookie_manager": &webContextGetCookies,
		"webkit_cookie_manager_set_persistent_storage": &cookiesSetStorage, "webkit_download_set_destination": &downloadSetDestination, "webkit_download_get_destination": &downloadGetDestination, "webkit_web_view_run_javascript": &webViewRunScript,
		"webkit_policy_decision_download": &policyDecisionDownload, "webkit_response_policy_decision_is_mime_type_supported": &responseDecisionCanShow,
	} {
		purego.RegisterLibFunc(function, webkit, name)
	}
	return nil
}

func openFirst(names ...string) (library uintptr, err error) {
	for _, name := range names {
		if library, err = purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_GLOBAL); err == nil {
			return library, nil
		}
	}
	return 0, fmt.Errorf("%s: %w", names[0], err)
}
