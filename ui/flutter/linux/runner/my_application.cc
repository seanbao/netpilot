#include "my_application.h"

#include <fcntl.h>
#include <flutter_linux/flutter_linux.h>
#include <glib-unix.h>
#include <glib/gstdio.h>
#include <sys/stat.h>
#include <unistd.h>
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
  FlMethodChannel* channel;
  FlValue* pending_args;
  gboolean dart_ready;
  gboolean system_proxy;
  gboolean minimized;
  gboolean close_to_tray;
  gboolean hidden_to_tray;
  gboolean quitting;
  gboolean maximized;
  guint sigterm;
  guint sigint;
  int normal_width;
  int normal_height;
};

G_DEFINE_TYPE(MyApplication, my_application, GTK_TYPE_APPLICATION)

// Called when first Flutter frame received.
static void first_frame_cb(FlView*, MyApplication* self) {
  if (self->quitting || self->hidden_to_tray || !self->window) return;
  if (self->minimized) gtk_window_iconify(self->window);
  gtk_widget_show(GTK_WIDGET(self->window));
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
          FlValue* maximized = fl_value_lookup_string(state, "maximized");
          self->maximized =
              maximized && fl_value_get_type(maximized) == FL_VALUE_TYPE_BOOL &&
              fl_value_get_bool(maximized);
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
  if (self->maximized) gtk_window_maximize(window);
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

static gboolean window_state_changed(GtkWidget*, GdkEventWindowState* event,
                                     MyApplication* self) {
  if (event->changed_mask & GDK_WINDOW_STATE_MAXIMIZED)
    self->maximized =
        (event->new_window_state & GDK_WINDOW_STATE_MAXIMIZED) != 0;
  return FALSE;
}

static void save_size(MyApplication* self) {
  g_autofree gchar* path = window_state_path();
  g_autofree gchar* dir = g_path_get_dirname(path);
  if (g_mkdir_with_parents(dir, 0700) != 0) return;
  g_autoptr(GFile) file = g_file_new_for_path(path);
  g_autofree gchar* json = g_strdup_printf(
      "{\"width\":%d,\"height\":%d,\"maximized\":%s}\n", self->normal_width,
      self->normal_height, self->maximized ? "true" : "false");
  g_autoptr(GError) error = nullptr;
  if (!g_file_replace_contents(file, json, strlen(json), nullptr, FALSE,
        static_cast<GFileCreateFlags>(G_FILE_CREATE_PRIVATE | G_FILE_CREATE_REPLACE_DESTINATION),
        nullptr, nullptr, &error)) {
    g_warning("Could not save window size: %s", error->message);
  }
}

static void quit_application(MyApplication* self) {
  self->quitting = TRUE;
  g_application_quit(G_APPLICATION(self));
}

static gboolean delete_event(GtkWindow* window, GdkEvent*,
                             MyApplication* self) {
  if (self->close_to_tray && !self->quitting &&
      status_notifier_item_has_watcher(&self->tray)) {
    self->hidden_to_tray = TRUE;
    gtk_widget_hide(GTK_WIDGET(window));
    return TRUE;
  }
  return FALSE;
}

static void tray_action(GApplication* application, const char* action) {
  auto* self = MY_APPLICATION(application);
  if (self->quitting) return;
  if (!self->dart_ready) {
    if (g_str_equal(action, "quit")) quit_application(self);
    return;
  }
  if (g_str_equal(action, "quit")) self->quitting = TRUE;
  g_autoptr(FlValue) value = fl_value_new_string(action);
  fl_method_channel_invoke_method(self->channel, "trayAction", value, nullptr,
                                  nullptr, nullptr);
}

static void forward_handoffs(MyApplication* self) {
  if (!self->dart_ready || !self->pending_args) return;
  g_autoptr(FlValue) args = g_steal_pointer(&self->pending_args);
  fl_method_channel_invoke_method(self->channel, "launchHandoff", args, nullptr,
                                  nullptr, nullptr);
}

static bool read_tray_state(FlValue* args, TrayState* state,
                            bool* close_to_tray) {
  if (fl_value_get_type(args) != FL_VALUE_TYPE_MAP) return false;
  auto string_field = [&](const char* name, std::string& out) {
    FlValue* value = fl_value_lookup_string(args, name);
    if (!value || fl_value_get_type(value) != FL_VALUE_TYPE_STRING)
      return false;
    out = fl_value_get_string(value);
    return true;
  };
  auto bool_field = [&](const char* name, bool& out) {
    FlValue* value = fl_value_lookup_string(args, name);
    if (!value || fl_value_get_type(value) != FL_VALUE_TYPE_BOOL) return false;
    out = fl_value_get_bool(value);
    return true;
  };
  return string_field("statusLabel", state->status_label) &&
         string_field("tooltip", state->tooltip) &&
         string_field("showLabel", state->show_label) &&
         string_field("toggleConnectionLabel", state->connection_label) &&
         bool_field("toggleConnectionEnabled", state->connection_enabled) &&
         string_field("systemProxyLabel", state->proxy_label) &&
         bool_field("systemProxyChecked", state->proxy_checked) &&
         bool_field("systemProxyEnabled", state->proxy_enabled) &&
         string_field("quitLabel", state->quit_label) &&
         bool_field("closeToTrayEnabled", *close_to_tray);
}

static void window_method(FlMethodChannel*, FlMethodCall* call, gpointer data) {
  auto* self = MY_APPLICATION(data);
  const gchar* name = fl_method_call_get_name(call);
  if (g_str_equal(name, "updateTrayState")) {
    TrayState state;
    bool close_to_tray;
    if (!read_tray_state(fl_method_call_get_args(call), &state,
                         &close_to_tray)) {
      fl_method_call_respond_error(call, "invalid_state", "Invalid tray state",
                                   nullptr, nullptr);
      return;
    }
    self->close_to_tray = close_to_tray;
    status_notifier_item_update(&self->tray, state);
    fl_method_call_respond_success(call, nullptr, nullptr);
    // Dart installs its incoming handler before publishing the first state.
    self->dart_ready = TRUE;
    forward_handoffs(self);
  } else if (g_str_equal(name, "quitApplication")) {
    fl_method_call_respond_success(call, nullptr, nullptr);
    quit_application(self);
  } else {
    fl_method_call_respond_not_implemented(call, nullptr);
  }
}

// Implements GApplication::activate.
static void my_application_activate(GApplication* application) {
  MyApplication* self = MY_APPLICATION(application);
  if (self->quitting) return;
  if (self->window) {
    self->minimized = FALSE;
    self->hidden_to_tray = FALSE;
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

  g_signal_connect_object(window, "delete-event", G_CALLBACK(delete_event),
                          self, G_CONNECT_DEFAULT);
  g_signal_connect_object(window, "window-state-event",
                          G_CALLBACK(window_state_changed), self,
                          G_CONNECT_DEFAULT);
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
  if (self->system_proxy) {
    gchar option[] = "--system-proxy";
    gchar* args[] = {option, nullptr};
    fl_dart_project_set_dart_entrypoint_arguments(project, args);
  }

  FlView* view = fl_view_new(project);
  g_set_weak_pointer(&self->engine, fl_view_get_engine(view));
  g_autoptr(FlStandardMethodCodec) codec = fl_standard_method_codec_new();
  self->channel =
      fl_method_channel_new(fl_engine_get_binary_messenger(self->engine),
                            "netpilot/desktop-window", FL_METHOD_CODEC(codec));
  fl_method_channel_set_method_call_handler(self->channel, window_method, self,
                                            nullptr);
  GdkRGBA background_color;
  // Background defaults to black, override it here if necessary, e.g. #00000000
  // for transparent.
  gdk_rgba_parse(&background_color, "#F7F8FB");
  fl_view_set_background_color(view, &background_color);
  gtk_widget_show(GTK_WIDGET(view));
  gtk_container_add(GTK_CONTAINER(window), GTK_WIDGET(view));

  // Show the window when Flutter renders.
  // Requires the view to be realized so we can start rendering.
  g_signal_connect_object(view, "first-frame", G_CALLBACK(first_frame_cb), self,
                          G_CONNECT_AFTER);
  gtk_widget_realize(GTK_WIDGET(view));

  fl_register_plugins(FL_PLUGIN_REGISTRY(view));

  gtk_widget_grab_focus(GTK_WIDGET(view));
}

static gint my_application_command_line(GApplication* application,
                                        GApplicationCommandLine* command) {
  auto* self = MY_APPLICATION(application);
  GVariantDict* options = g_application_command_line_get_options_dict(command);
  bool minimized = g_variant_dict_contains(options, "minimized");
  g_auto(GStrv) args =
      g_application_command_line_get_arguments(command, nullptr);
  bool handoff = false;
  for (gchar** arg = args + 1; *arg; ++arg) {
    if (**arg == '-' || !g_utf8_validate(*arg, -1, nullptr)) continue;
    g_autofree gchar* path = nullptr;
    if (!g_str_has_prefix(*arg, "clash://") &&
        !g_str_has_prefix(*arg, "netpilot://") &&
        !g_str_has_prefix(*arg, "file://")) {
      const char* ext = strrchr(*arg, '.');
      if (!ext ||
          (g_ascii_strcasecmp(ext, ".yaml") && g_ascii_strcasecmp(ext, ".yml")))
        continue;
      if (g_uri_peek_scheme(*arg) && !g_path_is_absolute(*arg)) continue;
      if (!g_path_is_absolute(*arg)) {
        const gchar* cwd = g_application_command_line_get_cwd(command);
        if (!cwd) continue;
        path = g_build_filename(cwd, *arg, nullptr);
        if (!g_utf8_validate(path, -1, nullptr)) continue;
      }
    }
    if (!self->pending_args) self->pending_args = fl_value_new_list();
    fl_value_append_take(self->pending_args,
                         fl_value_new_string(path ? path : *arg));
    handoff = true;
  }
  if (!self->window) {
    self->system_proxy = g_variant_dict_contains(options, "system-proxy");
    self->minimized = minimized && !handoff;
    g_application_activate(application);
  } else if (!minimized || handoff) {
    g_application_activate(application);
  }
  forward_handoffs(self);
  return 0;
}

static gboolean signal_quit(gpointer data) {
  quit_application(MY_APPLICATION(data));
  return G_SOURCE_CONTINUE;  // shutdown removes both sources
}

static void detach(MyApplication* self) {
  status_notifier_item_stop(&self->tray);
  g_clear_handle_id(&self->sigterm, g_source_remove);
  g_clear_handle_id(&self->sigint, g_source_remove);
  if (self->channel)
    fl_method_channel_set_method_call_handler(self->channel, nullptr, nullptr,
                                              nullptr);
  g_clear_object(&self->channel);
  self->dart_ready = FALSE;
  g_clear_pointer(&self->pending_args, fl_value_unref);
}

// Implements GObject::dispose.
static void my_application_dispose(GObject* object) {
  MyApplication* self = MY_APPLICATION(object);
  detach(self);
  g_clear_weak_pointer(&self->window);
  g_clear_weak_pointer(&self->engine);
  G_OBJECT_CLASS(my_application_parent_class)->dispose(object);
}

static void my_application_startup(GApplication* application) {
  G_APPLICATION_CLASS(my_application_parent_class)->startup(application);
  auto* self = MY_APPLICATION(application);
  status_notifier_item_start(&self->tray, application, tray_action,
                             [](GApplication* app) {
                               if (MY_APPLICATION(app)->hidden_to_tray)
                                 g_application_activate(app);
                             });
  self->sigterm = g_unix_signal_add(SIGTERM, signal_quit, self);
  self->sigint = g_unix_signal_add(SIGINT, signal_quit, self);
}

static void my_application_shutdown(GApplication* application) {
  MyApplication* self = MY_APPLICATION(application);
  self->quitting = TRUE;
  detach(self);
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
  G_APPLICATION_CLASS(klass)->command_line = my_application_command_line;
  G_OBJECT_CLASS(klass)->dispose = my_application_dispose;
}

static void my_application_init(MyApplication* self) {
  g_application_add_main_option(G_APPLICATION(self), "minimized", 0,
                                G_OPTION_FLAG_NONE, G_OPTION_ARG_NONE,
                                "Start minimized", nullptr);
  g_application_add_main_option(G_APPLICATION(self), "system-proxy", 0,
                                G_OPTION_FLAG_NONE, G_OPTION_ARG_NONE,
                                "Enable system proxy at startup", nullptr);
}

MyApplication* my_application_new() {
  // Wayland's window ID and GApplication both use the installed desktop basename.
  g_set_prgname(APPLICATION_ID);

  return MY_APPLICATION(
      g_object_new(my_application_get_type(), "application-id", APPLICATION_ID,
                   "flags", G_APPLICATION_HANDLES_COMMAND_LINE, nullptr));
}
