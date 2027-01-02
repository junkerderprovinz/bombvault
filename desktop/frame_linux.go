//go:build linux && cgo && gtk3

package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>
#include <stdlib.h>
#ifdef GDK_WINDOWING_WAYLAND
#include <gdk/gdkwayland.h>

#define FRAME_CHECK_SECONDS 2

// A frame_watch belongs to one window on screen. While tick is set, a frame is
// outstanding, and missed counts the checks it did not make.
typedef struct {
	GtkWidget *window;
	GtkWidget *focus;
	guint timer;
	guint tick;
	guint missed;
	gboolean resting;
} frame_watch;

static gboolean check_frame(gpointer data);

// GTK takes the keyboard focus from a widget it hides, so the page gets it back.
static void rest_page(frame_watch *w, gboolean resting) {
	GtkWidget *page = gtk_bin_get_child(GTK_BIN(w->window));
	w->resting = resting;
	if (page == NULL) {
		return;
	}
	if (resting) {
		w->focus = gtk_window_get_focus(GTK_WINDOW(w->window));
	}
	gtk_widget_set_child_visible(page, !resting);
	if (!resting && w->focus != NULL) {
		gtk_widget_grab_focus(w->focus);
	}
}

static gboolean frame_came(GtkWidget *window, GdkFrameClock *clock, gpointer data) {
	frame_watch *w = data;
	w->tick = 0;
	w->missed = 0;
	if (w->resting) {
		rest_page(w, FALSE);
		w->timer = g_timeout_add_seconds(FRAME_CHECK_SECONDS, check_frame, w);
	}
	return G_SOURCE_REMOVE;
}

static gboolean check_frame(gpointer data) {
	frame_watch *w = data;
	if (w->tick != 0) {
		// An app that was busy for a moment gets its frame right after this.
		if (++w->missed < 2) {
			return G_SOURCE_CONTINUE;
		}
		rest_page(w, TRUE);
		w->timer = 0;
		return G_SOURCE_REMOVE;
	}
	w->tick = gtk_widget_add_tick_callback(w->window, frame_came, w, NULL);
	return G_SOURCE_CONTINUE;
}

static void stop_watch(GtkWidget *window, gpointer data) {
	frame_watch *w = data;
	if (w->timer != 0) {
		g_source_remove(w->timer);
	}
	if (w->tick != 0) {
		gtk_widget_remove_tick_callback(window, w->tick);
	}
	if (w->resting) {
		rest_page(w, FALSE);
	}
	g_signal_handlers_disconnect_by_data(window, w);
	g_free(w);
}

static void watch_frames(GtkWidget *window) {
	frame_watch *w = g_new0(frame_watch, 1);
	w->window = window;
	w->timer = g_timeout_add_seconds(FRAME_CHECK_SECONDS, check_frame, w);
	g_signal_connect(window, "unmap", G_CALLBACK(stop_watch), w);
}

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
		if (gtk_window_get_window_type(GTK_WINDOW(widget)) == GTK_WINDOW_TOPLEVEL) {
			watch_frames(GTK_WIDGET(widget));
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
//
// It also lets the page of a window nobody sees rest. Wayland never says that a
// window is minimised, so WebKit would keep its animations running. The
// compositor stops asking such a window for frames, though, and hiding the page
// inside it makes WebKit pause until the next frame.
func prepareWindows(id string) {
	s := C.CString(id)
	defer C.free(unsafe.Pointer(s))
	C.prepare_windows(s)
}
