#include "my_application.h"

#include <fcntl.h>
#include <glib/gstdio.h>
#include <sys/stat.h>
#include <unistd.h>
#include <flutter_linux/flutter_linux.h>
#ifdef GDK_WINDOWING_X11
#include <gdk/gdkx.h>
#endif

#include "flutter/generated_plugin_registrant.h"
#include "status_notifier_item.h"

struct _MyApplication {
  GtkApplication parent_instance;
  GtkWindow* window;
  FlEngine* engine;
  StatusNotifierItem tray;
  char** dart_entrypoint_arguments;
  int normal_width;
  int normal_height;
};

G_DEFINE_TYPE(MyApplication, my_application, GTK_TYPE_APPLICATION)

// Called when first Flutter frame received.
static void first_frame_cb(FlView*, GtkWindow* window) {
  gtk_widget_show(GTK_WIDGET(window));
}

static gchar* window_state_path() {
  return g_build_filename(g_get_user_config_dir(), "netpilot",
                          "window-state.json", nullptr);
}

static void restore_size(MyApplication* self, GtkWindow* window) {
  GdkRectangle area = {0, 0, 1180, 780};
  GdkDisplay* display = gtk_widget_get_display(GTK_WIDGET(window));
  GdkMonitor* monitor = gdk_display_get_primary_monitor(display);
  if (!monitor) monitor = gdk_display_get_monitor(display, 0);
  if (monitor) gdk_monitor_get_workarea(monitor, &area);
  GtkWidget* titlebar = gtk_window_get_titlebar(window);
  if (titlebar) {
    gint title_height = 0;
    gtk_widget_get_preferred_height(titlebar, nullptr, &title_height);
    area.height = MAX(1, area.height - title_height);
  }

  gint64 width = 1180, height = 780;
  g_autofree gchar* path = window_state_path();
  int fd = g_open(path, O_RDONLY | O_NOFOLLOW | O_NONBLOCK | O_CLOEXEC, 0);
  if (fd >= 0) {
    struct stat st;
    char json[256] = {};
    if (fstat(fd, &st) == 0 && S_ISREG(st.st_mode) && st.st_size > 0 &&
        st.st_size < static_cast<off_t>(sizeof(json)) &&
        read(fd, json, st.st_size) == st.st_size) {
      g_autoptr(FlJsonMessageCodec) codec = fl_json_message_codec_new();
      g_autoptr(FlValue) state = fl_json_message_codec_decode(codec, json, nullptr);
      if (state && fl_value_get_type(state) == FL_VALUE_TYPE_MAP) {
        FlValue* w = fl_value_lookup_string(state, "width");
        FlValue* h = fl_value_lookup_string(state, "height");
        if (w && h && fl_value_get_type(w) == FL_VALUE_TYPE_INT &&
            fl_value_get_type(h) == FL_VALUE_TYPE_INT) {
          width = fl_value_get_int(w);
          height = fl_value_get_int(h);
        }
      }
    }
    close(fd);
  }
  GdkGeometry min = {};
  min.min_width = MIN(800, area.width);
  min.min_height = MIN(600, area.height);
  gtk_window_set_geometry_hints(window, nullptr, &min, GDK_HINT_MIN_SIZE);
  self->normal_width = CLAMP(width, min.min_width, area.width);
  self->normal_height = CLAMP(height, min.min_height, area.height);
  gtk_window_set_default_size(window, self->normal_width, self->normal_height);
}

static void remember_size(GtkWindow* window, GtkAllocation*, MyApplication* self) {
  GdkWindow* native = gtk_widget_get_window(GTK_WIDGET(window));
  if (!native || !gtk_widget_get_mapped(GTK_WIDGET(window))) return;
  auto state = gdk_window_get_state(native);
  if (!(state & (GDK_WINDOW_STATE_MAXIMIZED | GDK_WINDOW_STATE_FULLSCREEN |
                 GDK_WINDOW_STATE_ICONIFIED | GDK_WINDOW_STATE_TILED))) {
    gtk_window_get_size(window, &self->normal_width, &self->normal_height);
  }
}

static void save_size(MyApplication* self) {
  g_autofree gchar* path = window_state_path();
  g_autofree gchar* dir = g_path_get_dirname(path);
  if (g_mkdir_with_parents(dir, 0700) != 0) return;
  g_autoptr(GFile) file = g_file_new_for_path(path);
  g_autofree gchar* json = g_strdup_printf("{\"width\":%d,\"height\":%d}\n",
                                           self->normal_width, self->normal_height);
  g_autoptr(GError) error = nullptr;
  if (!g_file_replace_contents(file, json, strlen(json), nullptr, FALSE,
        static_cast<GFileCreateFlags>(G_FILE_CREATE_PRIVATE | G_FILE_CREATE_REPLACE_DESTINATION),
        nullptr, nullptr, &error)) {
    g_warning("Could not save window size: %s", error->message);
  }
}

// Implements GApplication::activate.
static void my_application_activate(GApplication* application) {
  MyApplication* self = MY_APPLICATION(application);
  if (self->window) {
    gtk_window_deiconify(self->window);
    gtk_window_present(self->window);
    return;
  }
  GtkWindow* window =
      GTK_WINDOW(gtk_application_window_new(GTK_APPLICATION(application)));
  g_set_weak_pointer(&self->window, window);
  gtk_window_set_title(window, "NetPilot");

  // Use a header bar when running in GNOME as this is the common style used
  // by applications and is the setup most users will be using (e.g. Ubuntu
  // desktop).
  // If running on X and not using GNOME then just use a traditional title bar
  // in case the window manager does more exotic layout, e.g. tiling.
  // If running on Wayland assume the header bar will work (may need changing
  // if future cases occur).
  gboolean use_header_bar = TRUE;
#ifdef GDK_WINDOWING_X11
  GdkScreen* screen = gtk_window_get_screen(window);
  if (GDK_IS_X11_SCREEN(screen)) {
    const gchar* wm_name = gdk_x11_screen_get_window_manager_name(screen);
    if (g_strcmp0(wm_name, "GNOME Shell") != 0) {
      use_header_bar = FALSE;
    }
  }
#endif
  if (use_header_bar) {
    GtkHeaderBar* header_bar = GTK_HEADER_BAR(gtk_header_bar_new());
    gtk_widget_show(GTK_WIDGET(header_bar));
    gtk_header_bar_set_title(header_bar, "NetPilot");
    gtk_header_bar_set_show_close_button(header_bar, TRUE);
    gtk_window_set_titlebar(window, GTK_WIDGET(header_bar));
  }

  restore_size(self, window);
  g_signal_connect_object(window, "size-allocate", G_CALLBACK(remember_size),
                          self, G_CONNECT_AFTER);

  g_autofree gchar* executable = g_file_read_link("/proc/self/exe", nullptr);
  if (executable != nullptr) {
    g_autofree gchar* bundle = g_path_get_dirname(executable);
    g_autofree gchar* icon = g_build_filename(bundle, "data", "netpilot.png", nullptr);
    gtk_window_set_icon_from_file(window, icon, nullptr);
  }

  g_autoptr(FlDartProject) project = fl_dart_project_new();
  fl_dart_project_set_dart_entrypoint_arguments(
      project, self->dart_entrypoint_arguments);

  FlView* view = fl_view_new(project);
  g_set_weak_pointer(&self->engine, fl_view_get_engine(view));
  GdkRGBA background_color;
  // Background defaults to black, override it here if necessary, e.g. #00000000
  // for transparent.
  gdk_rgba_parse(&background_color, "#F7F8FB");
  fl_view_set_background_color(view, &background_color);
  gtk_widget_show(GTK_WIDGET(view));
  gtk_container_add(GTK_CONTAINER(window), GTK_WIDGET(view));

  // Show the window when Flutter renders.
  // Requires the view to be realized so we can start rendering.
  g_signal_connect_object(view, "first-frame", G_CALLBACK(first_frame_cb),
                          window, G_CONNECT_AFTER);
  gtk_widget_realize(GTK_WIDGET(view));

  fl_register_plugins(FL_PLUGIN_REGISTRY(view));

  gtk_widget_grab_focus(GTK_WIDGET(view));
}

// Implements GApplication::local_command_line.
static gboolean my_application_local_command_line(GApplication* application,
                                                  gchar*** arguments,
                                                  int* exit_status) {
  MyApplication* self = MY_APPLICATION(application);
  // Strip out the first argument as it is the binary name.
  self->dart_entrypoint_arguments = g_strdupv(*arguments + 1);

  g_autoptr(GError) error = nullptr;
  if (!g_application_register(application, nullptr, &error)) {
    g_warning("Failed to register: %s", error->message);
    *exit_status = 1;
    return TRUE;
  }

  g_application_activate(application);
  *exit_status = 0;

  return TRUE;
}

// Implements GObject::dispose.
static void my_application_dispose(GObject* object) {
  MyApplication* self = MY_APPLICATION(object);
  status_notifier_item_stop(&self->tray);
  g_clear_weak_pointer(&self->window);
  g_clear_weak_pointer(&self->engine);
  g_clear_pointer(&self->dart_entrypoint_arguments, g_strfreev);
  G_OBJECT_CLASS(my_application_parent_class)->dispose(object);
}

static void my_application_startup(GApplication* application) {
  G_APPLICATION_CLASS(my_application_parent_class)->startup(application);
  status_notifier_item_start(&MY_APPLICATION(application)->tray, application);
}

static void my_application_shutdown(GApplication* application) {
  MyApplication* self = MY_APPLICATION(application);
  status_notifier_item_stop(&self->tray);
  if (self->normal_width > 0 && self->normal_height > 0) save_size(self);
  // Flutter detaches the window on quit. Its implicit view lives with the
  // engine. Stop rasterization before the GL driver runs its finalizers.
  if (self->engine) g_object_run_dispose(G_OBJECT(self->engine));
  G_APPLICATION_CLASS(my_application_parent_class)->shutdown(application);
}

static void my_application_class_init(MyApplicationClass* klass) {
  G_APPLICATION_CLASS(klass)->startup = my_application_startup;
  G_APPLICATION_CLASS(klass)->activate = my_application_activate;
  G_APPLICATION_CLASS(klass)->shutdown = my_application_shutdown;
  G_APPLICATION_CLASS(klass)->local_command_line =
      my_application_local_command_line;
  G_OBJECT_CLASS(klass)->dispose = my_application_dispose;
}

static void my_application_init(MyApplication* self) {}

MyApplication* my_application_new() {
  // Wayland's window ID and GApplication both use the installed desktop basename.
  g_set_prgname(APPLICATION_ID);

  return MY_APPLICATION(g_object_new(my_application_get_type(),
                                     "application-id", APPLICATION_ID, nullptr));
}
