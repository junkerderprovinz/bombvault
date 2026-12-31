//go:build linux && cgo && gtk3

package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>
#include <stdlib.h>
#ifdef GDK_WINDOWING_WAYLAND
#include <gdk/gdkwayland.h>

static gboolean window_mapped(GSignalInvocationHint *hint, guint n, const GValue *args, gpointer data) {
	gpointer widget = g_value_get_object(&args[0]);
	if (!GTK_IS_WINDOW(widget)) {
		return TRUE;
	}
	GdkWindow *window = gtk_widget_get_window(GTK_WIDGET(widget));
	if (GDK_IS_WAYLAND_WINDOW(window)) {
		gdk_wayland_window_set_application_id(window, data);
		if (!gtk_window_get_decorated(GTK_WINDOW(widget))) {
			gdk_wayland_window_announce_csd(window);
		}
	}
	return TRUE;
}
#endif

static void prepare_windows(const char *id) {
#ifdef GDK_WINDOWING_WAYLAND
	if (!gtk_init_check(NULL, NULL)) {
		return;
	}
	g_type_class_ref(GTK_TYPE_WINDOW);
	g_signal_add_emission_hook(g_signal_lookup("map", GTK_TYPE_WIDGET), 0, window_mapped, g_strdup(id), g_free);
#endif
}
*/
import "C"

import "unsafe"

// prepareWindows tells a Wayland compositor two things about every window as
// it shows. The window belongs to the desktop file id, which is where KWin
// takes its icon from. And a frameless window draws its own title bar, or
// KWin would put one over it, since GTK 3 asks for one even then. The program
// name stays as it is, because WebKit names its data folder after it.
func prepareWindows(id string) {
	s := C.CString(id)
	defer C.free(unsafe.Pointer(s))
	C.prepare_windows(s)
}
