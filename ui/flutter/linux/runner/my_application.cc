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

#include "desktop_appearance.h"
#include "flutter/generated_plugin_registrant.h"
#include "status_notifier_item.h"

struct _MyApplication {
  GtkApplication parent_instance;
  GtkWindow* window;
  FlEngine* engine;
  StatusNotifierItem tray;
  FlMethodChannel* channel;
  GtkFileChooserNative* chooser;
  GtkWidget* replace_dialog;
  FlMethodCall* chooser_call;
  FlValue* pending_args;
  gboolean drop_rejected;
  gboolean dart_ready;
  gboolean system_proxy;
  gboolean minimized;
  gboolean close_to_tray;
  gboolean checking_tray_close;
  gboolean pending_quit;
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

static void tray_action(GApplication* application, const char* action) {
  auto* self = MY_APPLICATION(application);
  if (self->quitting) return;
  if (!self->dart_ready) {
    if (g_str_equal(action, "quit")) self->pending_quit = TRUE;
    return;
  }
  g_autoptr(FlValue) value = fl_value_new_string(action);
  fl_method_channel_invoke_method(self->channel, "trayAction", value, nullptr,
                                  nullptr, nullptr);
}

static void tray_host_changed(GApplication* app, TrayHost host) {
  auto* self = MY_APPLICATION(app);
  if (self->quitting || !self->window) return;
  if (self->hidden_to_tray && host != TrayHost::available)
    g_application_activate(app);
  if (!self->checking_tray_close) return;
  self->checking_tray_close = FALSE;
  if (host == TrayHost::unknown) {
    tray_action(app, "tray_host_unknown");
    status_notifier_item_refresh_host(&self->tray);
  } else if (self->close_to_tray && host == TrayHost::available) {
    self->hidden_to_tray = TRUE;
    gtk_widget_hide(GTK_WIDGET(self->window));
  } else {
    tray_action(app, "quit");
  }
}

static gboolean delete_event(GtkWindow*, GdkEvent*, MyApplication* self) {
  if (self->quitting) return FALSE;
  if (self->close_to_tray &&
      status_notifier_item_host(&self->tray) != TrayHost::unavailable) {
    self->checking_tray_close = TRUE;
    status_notifier_item_refresh_host(&self->tray);
  } else {
    tray_action(G_APPLICATION(self), "quit");
  }
  return TRUE;
}

static void forward_handoffs(MyApplication* self) {
  if (!self->dart_ready) return;
  if (self->drop_rejected) {
    self->drop_rejected = FALSE;
    fl_method_channel_invoke_method(self->channel, "dropRejected", nullptr,
                                    nullptr, nullptr, nullptr);
  }
  if (!self->pending_args) return;
  g_autoptr(FlValue) args = g_steal_pointer(&self->pending_args);
  fl_method_channel_invoke_method(self->channel, "launchHandoff", args, nullptr,
                                  nullptr, nullptr);
}

static bool yaml_filename(const gchar* name) {
  const gchar* ext = strrchr(name, '.');
  return ext && (!g_ascii_strcasecmp(ext, ".yaml") ||
                 !g_ascii_strcasecmp(ext, ".yml"));
}

constexpr gsize kMaxHandoffFiles = 16;
constexpr gint kMaxDropBytes = 64 * 1024;

static void queue_handoff(MyApplication* self, const gchar* arg) {
  if (!self->pending_args) self->pending_args = fl_value_new_list();
  if (fl_value_get_length(self->pending_args) >= kMaxHandoffFiles ||
      strlen(arg) > kMaxDropBytes) {
    self->drop_rejected = TRUE;
    return;
  }
  fl_value_append_take(self->pending_args, fl_value_new_string(arg));
}

static gboolean drag_drop(GtkWidget* widget, GdkDragContext* drag, gint, gint,
                          guint time, gpointer) {
  GdkAtom target = gtk_drag_dest_find_target(widget, drag, nullptr);
  if (target == GDK_NONE) return FALSE;
  gtk_drag_get_data(widget, drag, target, time);
  return TRUE;
}

static void drag_data_received(GtkWidget*, GdkDragContext* drag, gint, gint,
                               GtkSelectionData* data, guint, guint time,
                               MyApplication* self) {
  const gint bytes = gtk_selection_data_get_length(data);
  g_auto(GStrv) uris = bytes > 0 && bytes <= kMaxDropBytes
                           ? gtk_selection_data_get_uris(data)
                           : nullptr;
  if (bytes > kMaxDropBytes ||
      (uris && g_strv_length(uris) > kMaxHandoffFiles)) {
    gtk_drag_finish(drag, FALSE, FALSE, time);
    self->drop_rejected = TRUE;
    forward_handoffs(self);
    return;
  }
  bool accepted = false;
  for (gchar** uri = uris; uri && *uri; ++uri) {
    if (strpbrk(*uri, "?#")) continue;
    g_autofree gchar* host = nullptr;
    g_autofree gchar* path = g_filename_from_uri(*uri, &host, nullptr);
    if (!path || (host && g_ascii_strcasecmp(host, "localhost")) ||
        !g_utf8_validate(path, -1, nullptr) || !yaml_filename(path))
      continue;
    queue_handoff(self, path);
    accepted = true;
  }
  gtk_drag_finish(drag, accepted, FALSE, time);
  if (accepted) {
    g_application_activate(G_APPLICATION(self));
    forward_handoffs(self);
  }
}

static void reply_save_selection(FlMethodCall* call, const gchar* path,
                                 bool allow_overwrite) {
  g_autoptr(FlValue) result = fl_value_new_map();
  fl_value_set_string_take(result, "path", fl_value_new_string(path));
  fl_value_set_string_take(result, "allowOverwrite",
                           fl_value_new_bool(allow_overwrite));
  fl_method_call_respond_success(call, result, nullptr);
}

static void finish_replace(GtkDialog* dialog, gint response,
                           MyApplication* self) {
  g_autoptr(FlMethodCall) call = g_steal_pointer(&self->chooser_call);
  g_clear_weak_pointer(&self->replace_dialog);
  if (response == GTK_RESPONSE_ACCEPT) {
    const auto* path = static_cast<const gchar*>(
        g_object_get_data(G_OBJECT(dialog), "save-path"));
    reply_save_selection(call, path, true);
  } else {
    fl_method_call_respond_success(call, nullptr, nullptr);
  }
  gtk_widget_destroy(GTK_WIDGET(dialog));
}

static void finish_chooser(GtkNativeDialog*, gint response,
                           MyApplication* self) {
  g_autoptr(GtkFileChooserNative) chooser = g_steal_pointer(&self->chooser);
  g_autoptr(FlMethodCall) call = g_steal_pointer(&self->chooser_call);
  if (!call) return;
  g_autofree gchar* path =
      response == GTK_RESPONSE_ACCEPT
          ? gtk_file_chooser_get_filename(GTK_FILE_CHOOSER(chooser))
          : nullptr;
  if (response == GTK_RESPONSE_ACCEPT &&
      (!path || !g_utf8_validate(path, -1, nullptr))) {
    fl_method_call_respond_error(
        call, "invalid_path", "Expected a local file path", nullptr, nullptr);
  } else if (path && gtk_file_chooser_get_action(GTK_FILE_CHOOSER(chooser)) ==
                         GTK_FILE_CHOOSER_ACTION_SAVE) {
    struct stat st;
    if (g_lstat(path, &st) == 0 && S_ISREG(st.st_mode)) {
      // GtkFileChooserNative (including the portal) does not expose its
      // confirm-overwrite signal. A late appearance alone is never consent.
      g_autofree gchar* name = g_path_get_basename(path);
      GtkWidget* dialog = gtk_message_dialog_new(
          self->window, GTK_DIALOG_MODAL, GTK_MESSAGE_QUESTION, GTK_BUTTONS_NONE,
          "%s", g_dgettext("gtk30", "A file with that name already exists"));
      gtk_message_dialog_format_secondary_text(GTK_MESSAGE_DIALOG(dialog),
                                               "%s", name);
      gtk_dialog_add_buttons(GTK_DIALOG(dialog), g_dgettext("gtk30", "_Cancel"),
                             GTK_RESPONSE_CANCEL, g_dgettext("gtk30", "_Replace"),
                             GTK_RESPONSE_ACCEPT, nullptr);
      gtk_dialog_set_default_response(GTK_DIALOG(dialog), GTK_RESPONSE_CANCEL);
      g_object_set_data_full(G_OBJECT(dialog), "save-path", g_strdup(path), g_free);
      g_set_weak_pointer(&self->replace_dialog, dialog);
      self->chooser_call = g_steal_pointer(&call);
      g_signal_connect_object(dialog, "response", G_CALLBACK(finish_replace),
                              self, G_CONNECT_DEFAULT);
      gtk_widget_show(dialog);
    } else {
      reply_save_selection(call, path, false);
    }
  } else {
    g_autoptr(FlValue) value = path ? fl_value_new_string(path) : nullptr;
    fl_method_call_respond_success(call, value, nullptr);
  }
  gtk_native_dialog_destroy(GTK_NATIVE_DIALOG(chooser));
}

static void choose_file(MyApplication* self, FlMethodCall* call, bool save) {
  if (self->quitting || self->chooser_call) {
    fl_method_call_respond_success(call, nullptr, nullptr);
    return;
  }
  if (!self->window) {
    fl_method_call_respond_error(call, "dialog_unavailable",
                                 "File chooser unavailable", nullptr, nullptr);
    return;
  }
  FlValue* args = fl_method_call_get_args(call);
  if (save && (fl_value_get_type(args) != FL_VALUE_TYPE_STRING ||
               !g_path_is_absolute(fl_value_get_string(args)))) {
    fl_method_call_respond_error(call, "invalid_path",
                                 "Expected a suggested save path", nullptr,
                                 nullptr);
    return;
  }
  self->chooser = gtk_file_chooser_native_new(
      "NetPilot", self->window,
      save ? GTK_FILE_CHOOSER_ACTION_SAVE : GTK_FILE_CHOOSER_ACTION_OPEN,
      nullptr, nullptr);
  auto* chooser = GTK_FILE_CHOOSER(self->chooser);
  gtk_file_chooser_set_local_only(chooser, TRUE);
  if (save) {
    gtk_file_chooser_set_do_overwrite_confirmation(chooser, TRUE);
    const gchar* path = fl_value_get_string(args);
    g_autofree gchar* folder = g_path_get_dirname(path);
    g_autofree gchar* name = g_path_get_basename(path);
    gtk_file_chooser_set_current_folder(chooser, folder);
    gtk_file_chooser_set_current_name(chooser, name);
  } else {
    GtkFileFilter* yaml = gtk_file_filter_new();
    gtk_file_filter_set_name(yaml, "YAML (*.yaml, *.yml)");
    gtk_file_filter_add_pattern(yaml, "*.yaml");
    gtk_file_filter_add_pattern(yaml, "*.yml");
    gtk_file_chooser_add_filter(chooser, yaml);
    GtkFileFilter* all = gtk_file_filter_new();
    gtk_file_filter_set_name(all, "All files");
    gtk_file_filter_add_pattern(all, "*");
    gtk_file_chooser_add_filter(chooser, all);
  }
  self->chooser_call = FL_METHOD_CALL(g_object_ref(call));
  gtk_native_dialog_set_modal(GTK_NATIVE_DIALOG(chooser), TRUE);
  g_signal_connect_object(chooser, "response", G_CALLBACK(finish_chooser), self,
                          G_CONNECT_DEFAULT);
  gtk_native_dialog_show(GTK_NATIVE_DIALOG(chooser));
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

static constexpr char kGrantTun[] = "/opt/netpilot/netpilot-grant-tun";
static constexpr char kPkexec[] = "/usr/bin/pkexec";

static bool protected_entry(const char* path, mode_t type) {
  struct stat info;
  return lstat(path, &info) == 0 && (info.st_mode & S_IFMT) == type &&
         info.st_uid == 0 && (info.st_mode & 0022) == 0 &&
         access(path, X_OK) == 0;
}

static bool tun_grant_available() {
  g_autofree gchar* running = g_file_read_link("/proc/self/exe", nullptr);
  return g_strcmp0(running, "/opt/netpilot/netpilot") == 0 &&
         protected_entry("/opt", S_IFDIR) &&
         protected_entry("/opt/netpilot", S_IFDIR) &&
         protected_entry("/opt/netpilot/netpilot", S_IFREG) &&
         protected_entry("/opt/netpilot/netpilot-desktopd", S_IFREG) &&
         protected_entry("/opt/netpilot/netpilot-tun-launch", S_IFREG) &&
         protected_entry(kGrantTun, S_IFREG) && protected_entry(kPkexec, S_IFREG);
}

static void tun_grant_finished(GObject* source, GAsyncResult* result,
                               gpointer data) {
  g_autoptr(FlMethodCall) call = FL_METHOD_CALL(data);
  auto* child = G_SUBPROCESS(source);
  if (g_subprocess_wait_finish(child, result, nullptr) &&
      g_subprocess_get_if_exited(child)) {
    const int status = g_subprocess_get_exit_status(child);
    if (status == 0 || status == 126) {  // pkexec returns 126 on cancellation.
      g_autoptr(FlValue) granted = fl_value_new_bool(status == 0);
      fl_method_call_respond_success(call, granted, nullptr);
      return;
    }
  }
  fl_method_call_respond_error(call, "grant_failed", "TUN permission grant failed",
                               nullptr, nullptr);
}

static void grant_tun_permission(FlMethodCall* call) {
  g_autoptr(GSubprocess) child = nullptr;
  if (tun_grant_available()) {
    child = g_subprocess_new(G_SUBPROCESS_FLAGS_NONE, nullptr, kPkexec, kGrantTun,
                             nullptr);
  }
  if (!child) {
    fl_method_call_respond_error(call, "grant_unavailable",
                                 "Packaged TUN permission helper unavailable",
                                 nullptr, nullptr);
    return;
  }
  g_subprocess_wait_async(child, nullptr, tun_grant_finished, g_object_ref(call));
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
    if (self->pending_quit) {
      self->pending_quit = FALSE;
      tray_action(G_APPLICATION(self), "quit");
    }
    forward_handoffs(self);
  } else if (g_str_equal(name, "canGrantTunPermission")) {
    g_autoptr(FlValue) available = fl_value_new_bool(tun_grant_available());
    fl_method_call_respond_success(call, available, nullptr);
  } else if (g_str_equal(name, "grantTunPermission")) {
    grant_tun_permission(call);
  } else if (g_str_equal(name, "pickFile") || g_str_equal(name, "saveFile")) {
    choose_file(self, call, g_str_equal(name, "saveFile"));
  } else if (g_str_equal(name, "showWindow")) {
    g_application_activate(G_APPLICATION(self));
    fl_method_call_respond_success(call, nullptr, nullptr);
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
    self->checking_tray_close = FALSE;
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

  bool use_header_bar = wayland_uses_header_bar(g_getenv("XDG_CURRENT_DESKTOP"));
#ifdef GDK_WINDOWING_X11
  GdkScreen* screen = gtk_window_get_screen(window);
  if (GDK_IS_X11_SCREEN(screen)) {
    const gchar* wm_name = gdk_x11_screen_get_window_manager_name(screen);
    use_header_bar = g_strcmp0(wm_name, "GNOME Shell") == 0;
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
  GtkTargetEntry uri_target = {const_cast<gchar*>("text/uri-list"), 0, 0};
  gtk_drag_dest_set(GTK_WIDGET(view),
                    static_cast<GtkDestDefaults>(GTK_DEST_DEFAULT_MOTION |
                                                 GTK_DEST_DEFAULT_HIGHLIGHT),
                    &uri_target, 1, GDK_ACTION_COPY);
  g_signal_connect_object(view, "drag-drop", G_CALLBACK(drag_drop), self,
                          G_CONNECT_DEFAULT);
  g_signal_connect_object(view, "drag-data-received",
                          G_CALLBACK(drag_data_received), self,
                          G_CONNECT_DEFAULT);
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
      if (!yaml_filename(*arg)) continue;
      if (g_uri_peek_scheme(*arg) && !g_path_is_absolute(*arg)) continue;
      if (!g_path_is_absolute(*arg)) {
        const gchar* cwd = g_application_command_line_get_cwd(command);
        if (!cwd) continue;
        path = g_build_filename(cwd, *arg, nullptr);
        if (!g_utf8_validate(path, -1, nullptr)) continue;
      }
    }
    queue_handoff(self, path ? path : *arg);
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

static void my_application_open(GApplication* application, GFile** files,
                                gint n_files, const gchar*) {
  auto* self = MY_APPLICATION(application);
  for (gint i = 0; i < n_files; ++i) {
    g_autofree gchar* uri = g_file_get_uri(files[i]);
    if (uri) queue_handoff(self, uri);
  }
  self->minimized = FALSE;
  g_application_activate(application);
  forward_handoffs(self);
}

static gboolean signal_quit(gpointer data) {
  quit_application(MY_APPLICATION(data));
  return G_SOURCE_CONTINUE;  // shutdown removes both sources
}

static void detach(MyApplication* self) {
  if (self->chooser) finish_chooser(nullptr, GTK_RESPONSE_CANCEL, self);
  if (self->replace_dialog)
    gtk_dialog_response(GTK_DIALOG(self->replace_dialog), GTK_RESPONSE_CANCEL);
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
  use_light_gtk_theme(gtk_settings_get_default());
  auto* self = MY_APPLICATION(application);
  status_notifier_item_start(&self->tray, application, tray_action,
                             tray_host_changed);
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
  G_APPLICATION_CLASS(klass)->open = my_application_open;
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

  return MY_APPLICATION(g_object_new(
      my_application_get_type(), "application-id", APPLICATION_ID, "flags",
      G_APPLICATION_HANDLES_COMMAND_LINE | G_APPLICATION_HANDLES_OPEN,
      nullptr));
}
