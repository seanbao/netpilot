#include "status_notifier_item.h"

#include <tuple>
#include <memory>

struct TrayExport {
  TrayExport(GApplication* application, TrayAction callback)
      : action(callback) {
    g_ref_count_init(&refs);
    g_weak_ref_init(&app, application);
    g_autofree gchar* exe = g_file_read_link("/proc/self/exe", nullptr);
    if (exe) {
      g_autofree gchar* dir = g_path_get_dirname(exe);
      g_autofree gchar* data = g_build_filename(dir, "data", nullptr);
      if (g_file_test(data, G_FILE_TEST_IS_DIR)) icon_path = data;
    }
  }
  ~TrayExport() { g_weak_ref_clear(&app); }
  grefcount refs;
  GWeakRef app;
  TrayAction action;
  TrayHostChanged host_changed = nullptr;
  TrayState state;
  std::string icon_path;
  guint revision = 1;
  std::string watcher_owner;
  guint64 watcher_generation = 0;
  guint64 host_query = 0;
  bool registered = false;
  bool registering = false;
  TrayHost host = TrayHost::unknown;
  bool querying_host = false;
};

namespace {

constexpr char kWatcher[] = "org.kde.StatusNotifierWatcher";
constexpr char kWatcherPath[] = "/StatusNotifierWatcher";
constexpr char kProperties[] = "org.freedesktop.DBus.Properties";
constexpr char kHostProperty[] = "IsStatusNotifierHostRegistered";
constexpr char kItemPath[] = "/StatusNotifierItem";
constexpr char kItem[] = "org.kde.StatusNotifierItem";
constexpr char kMenuPath[] = "/StatusNotifierMenu";
constexpr char kMenu[] = "com.canonical.dbusmenu";
enum MenuId {
  kRoot,
  kStatus,
  kSeparator,
  kShow,
  kConnect,
  kProxy,
  kSeparator2,
  kQuit
};

constexpr char kXml[] = R"xml(
<node>
  <interface name="org.kde.StatusNotifierItem">
    <property name="Id" type="s" access="read"/>
    <property name="Category" type="s" access="read"/>
    <property name="Status" type="s" access="read"/>
    <property name="Title" type="s" access="read"/>
    <property name="IconName" type="s" access="read"/>
    <property name="ItemIsMenu" type="b" access="read"/>
    <property name="Menu" type="o" access="read"/>
    <property name="IconThemePath" type="s" access="read"/>
    <property name="ToolTip" type="(sa(iiay)ss)" access="read"/>
    <signal name="NewTitle"/>
    <signal name="NewToolTip"/>
    <method name="Activate"><arg type="i" direction="in"/><arg type="i" direction="in"/></method>
  </interface>
  <interface name="com.canonical.dbusmenu">
    <property name="Version" type="u" access="read"/>
    <method name="GetLayout">
      <arg type="i" direction="in"/><arg type="i" direction="in"/><arg type="as" direction="in"/>
      <arg type="u" direction="out"/><arg type="(ia{sv}av)" direction="out"/>
    </method>
    <method name="GetGroupProperties">
      <arg type="ai" direction="in"/><arg type="as" direction="in"/><arg type="a(ia{sv})" direction="out"/>
    </method>
    <method name="GetProperty">
      <arg type="i" direction="in"/><arg type="s" direction="in"/><arg type="v" direction="out"/>
    </method>
    <method name="Event">
      <arg type="i" direction="in"/><arg type="s" direction="in"/><arg type="v" direction="in"/><arg type="u" direction="in"/>
    </method>
    <method name="AboutToShow"><arg type="i" direction="in"/><arg type="b" direction="out"/></method>
    <signal name="LayoutUpdated"><arg type="u"/><arg type="i"/></signal>
  </interface>
</node>)xml";

TrayExport* retain(TrayExport* tray) {
  g_ref_count_inc(&tray->refs);
  return tray;
}

void release(gpointer data) {
  auto* tray = static_cast<TrayExport*>(data);
  if (g_ref_count_dec(&tray->refs)) delete tray;
}

GVariant* get_property(GDBusConnection*, const gchar*, const gchar*,
                       const gchar*, const gchar* name, GError**,
                       gpointer data) {
  auto* tray = static_cast<TrayExport*>(data);
  if (g_str_equal(name, "Id")) return g_variant_new_string(APPLICATION_ID);
  if (g_str_equal(name, "Category"))
    return g_variant_new_string("Communications");
  if (g_str_equal(name, "Status")) return g_variant_new_string("Active");
  if (g_str_equal(name, "Title")) return g_variant_new_string("NetPilot");
  if (g_str_equal(name, "IconName")) return g_variant_new_string("netpilot");
  if (g_str_equal(name, "ItemIsMenu")) return g_variant_new_boolean(FALSE);
  if (g_str_equal(name, "Menu")) return g_variant_new_object_path(kMenuPath);
  if (g_str_equal(name, "IconThemePath"))
    return g_variant_new_string(tray->icon_path.c_str());
  if (g_str_equal(name, "ToolTip"))
    return g_variant_new("(sa(iiay)ss)", "netpilot", nullptr, "NetPilot",
                         tray->state.tooltip.c_str());
  if (g_str_equal(name, "Version")) return g_variant_new_uint32(3);
  return nullptr;
}

bool enabled(const TrayState& state, gint id) {
  switch (id) {
    case kConnect:
      return state.connection_enabled;
    case kProxy:
      return state.proxy_enabled;
    default:
      return id == kShow || id == kQuit || id == kRoot;
  }
}

GVariant* properties(const TrayState& state, gint id,
                     const gchar* const* names) {
  GVariantDict dict;
  g_variant_dict_init(&dict, nullptr);
  auto wants = [names](const char* key) {
    return !names || !*names || g_strv_contains(names, key);
  };
  if (wants("enabled"))
    g_variant_dict_insert(&dict, "enabled", "b", enabled(state, id));
  if (wants("visible")) g_variant_dict_insert(&dict, "visible", "b", TRUE);
  if (wants("type"))
    g_variant_dict_insert(
        &dict, "type", "s",
        id == kSeparator || id == kSeparator2 ? "separator" : "standard");
  if (id == kRoot && wants("children-display"))
    g_variant_dict_insert(&dict, "children-display", "s", "submenu");
  const std::string* labels[] = {
      nullptr,           &state.status_label,     nullptr,
      &state.show_label, &state.connection_label, &state.proxy_label,
      nullptr,           &state.quit_label};
  if (labels[id] && wants("label"))
    g_variant_dict_insert(&dict, "label", "s", labels[id]->c_str());
  if (id == kProxy) {
    if (wants("toggle-type"))
      g_variant_dict_insert(&dict, "toggle-type", "s", "checkmark");
    if (wants("toggle-state"))
      g_variant_dict_insert(&dict, "toggle-state", "i",
                            state.proxy_checked ? 1 : 0);
  }
  return g_variant_dict_end(&dict);
}

GVariant* layout(const TrayState& state, gint id, gint depth,
                 const gchar* const* names) {
  GVariantBuilder children;
  g_variant_builder_init(&children, G_VARIANT_TYPE("av"));
  if (id == kRoot && depth != 0) {
    for (gint child = kStatus; child <= kQuit; ++child)
      g_variant_builder_add(&children, "v", layout(state, child, 0, names));
  }
  return g_variant_new("(i@a{sv}av)", id, properties(state, id, names),
                       &children);
}

void click(TrayExport* tray, gint id) {
  if (!enabled(tray->state, id)) return;
  g_autoptr(GApplication) app = G_APPLICATION(g_weak_ref_get(&tray->app));
  if (!app) return;
  switch (id) {
    case kShow:
      g_application_activate(app);
      break;
    case kConnect:
      if (tray->action) tray->action(app, "toggle_connection");
      break;
    case kProxy:
      if (tray->action) tray->action(app, "toggle_system_proxy");
      break;
    case kQuit:
      if (tray->action)
        tray->action(app, "quit");
      else
        g_application_quit(app);
      break;
  }
}

void method_call(GDBusConnection*, const gchar*, const gchar*, const gchar*,
                 const gchar* method, GVariant* args,
                 GDBusMethodInvocation* invocation, gpointer data) {
  auto* tray = static_cast<TrayExport*>(data);
  GVariant* reply = nullptr;
  gint id;
  if (g_str_equal(method, "Activate")) {
    click(tray, kShow);
  } else if (g_str_equal(method, "GetGroupProperties")) {
    g_autoptr(GVariant) ids = g_variant_get_child_value(args, 0);
    g_auto(GStrv) names = nullptr;
    g_variant_get_child(args, 1, "^as", &names);
    GVariantBuilder group;
    g_variant_builder_init(&group, G_VARIANT_TYPE("a(ia{sv})"));
    auto add = [&](gint child) {
      if (child >= kRoot && child <= kQuit)
        g_variant_builder_add(&group, "(i@a{sv})", child,
                              properties(tray->state, child, names));
    };
    if (g_variant_n_children(ids) == 0) {
      for (id = kRoot; id <= kQuit; ++id) add(id);
    } else {
      GVariantIter iter;
      g_variant_iter_init(&iter, ids);
      while (g_variant_iter_next(&iter, "i", &id)) add(id);
    }
    reply = g_variant_new("(a(ia{sv}))", &group);
  } else {
    g_variant_get_child(args, 0, "i", &id);
    if (id < kRoot || id > kQuit) {
      g_dbus_method_invocation_return_error_literal(invocation, G_DBUS_ERROR,
                                                    G_DBUS_ERROR_INVALID_ARGS,
                                                    "Unknown menu ID");
      return;
    }
    if (g_str_equal(method, "GetLayout")) {
      gint depth;
      g_auto(GStrv) names = nullptr;
      g_variant_get(args, "(ii^as)", &id, &depth, &names);
      reply = g_variant_new("(u@(ia{sv}av))", tray->revision,
                            layout(tray->state, id, depth, names));
    } else if (g_str_equal(method, "GetProperty")) {
      const gchar* name;
      g_variant_get_child(args, 1, "&s", &name);
      g_autoptr(GVariant) props =
          g_variant_ref_sink(properties(tray->state, id, nullptr));
      g_autoptr(GVariant) value = g_variant_lookup_value(props, name, nullptr);
      if (!value) {
        g_dbus_method_invocation_return_error_literal(
            invocation, G_DBUS_ERROR, G_DBUS_ERROR_UNKNOWN_PROPERTY,
            "Unknown menu property");
        return;
      }
      reply = g_variant_new("(v)", value);
    } else if (g_str_equal(method, "Event")) {
      const gchar* event;
      g_variant_get_child(args, 1, "&s", &event);
      if (g_str_equal(event, "clicked")) click(tray, id);
    } else if (g_str_equal(method, "AboutToShow")) {
      reply = g_variant_new("(b)", FALSE);
    }
  }
  g_dbus_method_invocation_return_value(invocation, reply);
}

// A reply may arrive after a watcher restart, a newer host signal, or teardown.
struct WatcherCall {
  explicit WatcherCall(TrayExport* item)
      : tray(retain(item)),
        generation(item->watcher_generation),
        query(item->host_query) {}
  ~WatcherCall() { release(tray); }
  TrayExport* tray;
  guint64 generation;
  guint64 query;
  bool current() const {
    return generation == tray->watcher_generation && query == tray->host_query;
  }
};

void set_host(TrayExport* tray, TrayHost host) {
  tray->querying_host = false;
  tray->host = host;
  g_autoptr(GApplication) app = G_APPLICATION(g_weak_ref_get(&tray->app));
  if (app && tray->host_changed) tray->host_changed(app, host);
}

void verify_host_owner(GDBusConnection* bus, TrayExport* tray) {
  // A host reply from a former owner must never authorize hiding the window.
  g_dbus_connection_call(
      bus, "org.freedesktop.DBus", "/org/freedesktop/DBus",
      "org.freedesktop.DBus", "GetNameOwner", g_variant_new("(s)", kWatcher),
      G_VARIANT_TYPE("(s)"), G_DBUS_CALL_FLAGS_NO_AUTO_START, 3000, nullptr,
      [](GObject* obj, GAsyncResult* result, gpointer data) {
        std::unique_ptr<WatcherCall> call(static_cast<WatcherCall*>(data));
        g_autoptr(GVariant) reply = g_dbus_connection_call_finish(
            G_DBUS_CONNECTION(obj), result, nullptr);
        if (!call->current()) return;
        const gchar* owner = nullptr;
        if (reply) g_variant_get(reply, "(&s)", &owner);
        set_host(call->tray, owner && call->tray->watcher_owner == owner
                                 ? TrayHost::available
                                 : TrayHost::unknown);
      },
      new WatcherCall(tray));
}

void query_host(GDBusConnection* bus, TrayExport* tray) {
  ++tray->host_query;
  tray->querying_host = true;
  g_dbus_connection_call(
      bus, tray->watcher_owner.c_str(), kWatcherPath, kProperties, "Get",
      g_variant_new("(ss)", kWatcher, kHostProperty), G_VARIANT_TYPE("(v)"),
      G_DBUS_CALL_FLAGS_NO_AUTO_START, 3000, nullptr,
      [](GObject* obj, GAsyncResult* result, gpointer data) {
        std::unique_ptr<WatcherCall> call(static_cast<WatcherCall*>(data));
        g_autoptr(GVariant) reply = g_dbus_connection_call_finish(
            G_DBUS_CONNECTION(obj), result, nullptr);
        auto* tray = call->tray;
        if (!call->current()) return;
        g_autoptr(GVariant) value = nullptr;
        if (reply) g_variant_get(reply, "(v)", &value);
        if (!value || !g_variant_is_of_type(value, G_VARIANT_TYPE_BOOLEAN))
          set_host(tray, TrayHost::unknown);
        else if (!g_variant_get_boolean(value))
          set_host(tray, TrayHost::unavailable);
        else
          verify_host_owner(G_DBUS_CONNECTION(obj), tray);
      },
      new WatcherCall(tray));
}

void host_signal(GDBusConnection* bus, const gchar* sender, const gchar*,
                 const gchar*, const gchar* signal, GVariant*, gpointer data) {
  auto* tray = static_cast<TrayExport*>(data);
  if (tray->watcher_owner == sender && tray->registered &&
      (g_str_equal(signal, "StatusNotifierHostRegistered") ||
       g_str_equal(signal, "StatusNotifierHostUnregistered")))
    query_host(bus, tray);
}

void register_item(GDBusConnection* bus, TrayExport* tray) {
  tray->registering = true;
  g_dbus_connection_call(
      bus, tray->watcher_owner.c_str(), kWatcherPath, kWatcher,
      "RegisterStatusNotifierItem", g_variant_new("(s)", APPLICATION_ID),
      G_VARIANT_TYPE_UNIT, G_DBUS_CALL_FLAGS_NO_AUTO_START, 3000, nullptr,
      [](GObject* obj, GAsyncResult* result, gpointer data) {
        std::unique_ptr<WatcherCall> call(static_cast<WatcherCall*>(data));
        auto* bus = G_DBUS_CONNECTION(obj);
        g_autoptr(GError) error = nullptr;
        g_autoptr(GVariant) reply =
            g_dbus_connection_call_finish(bus, result, &error);
        if (call->generation != call->tray->watcher_generation) return;
        call->tray->registering = false;
        if (!reply) {
          // Only an explicit rejection establishes that this tray cannot be
          // used.
          g_autofree gchar* name = g_dbus_error_get_remote_error(error);
          const bool rejected = (name && g_str_has_suffix(name, ".Rejected")) ||
                                g_error_matches(error, G_DBUS_ERROR,
                                                G_DBUS_ERROR_ACCESS_DENIED) ||
                                g_error_matches(error, G_DBUS_ERROR,
                                                G_DBUS_ERROR_UNKNOWN_METHOD) ||
                                g_error_matches(error, G_DBUS_ERROR,
                                                G_DBUS_ERROR_UNKNOWN_INTERFACE);
          set_host(call->tray,
                   rejected ? TrayHost::unavailable : TrayHost::unknown);
          return;
        }
        call->tray->registered = true;
        query_host(bus, call->tray);
      },
      new WatcherCall(tray));
}

void watcher_appeared(GDBusConnection* bus, const gchar*, const gchar* owner,
                      gpointer data) {
  auto* tray = static_cast<TrayExport*>(data);
  tray->watcher_owner = owner;
  ++tray->watcher_generation;
  tray->host = TrayHost::unknown;
  register_item(bus, tray);
}

void watcher_vanished(GDBusConnection*, const gchar*, gpointer data) {
  auto* tray = static_cast<TrayExport*>(data);
  ++tray->watcher_generation;
  tray->watcher_owner.clear();
  tray->registered = tray->registering = false;
  set_host(tray, TrayHost::unavailable);
}

auto menu_fields(const TrayState& s) {
  return std::tie(s.status_label, s.show_label, s.connection_label,
                  s.connection_enabled, s.proxy_label, s.proxy_checked,
                  s.proxy_enabled, s.quit_label);
}

}  // namespace

void status_notifier_item_start(StatusNotifierItem* item, GApplication* app,
                                TrayAction action,
                                TrayHostChanged host_changed) {
  GDBusConnection* bus = g_application_get_dbus_connection(app);
  if (!bus || item->connection) return;
  static const GDBusInterfaceVTable vtable = {
      method_call, get_property, nullptr, {}};
  g_autoptr(GDBusNodeInfo) node = g_dbus_node_info_new_for_xml(kXml, nullptr);
  auto* tray = new TrayExport(app, action);
  tray->host_changed = host_changed;
  item->exported = tray;
  item->connection = G_DBUS_CONNECTION(g_object_ref(bus));
  auto export_object = [&](const char* path, GDBusInterfaceInfo* interface) {
    g_autoptr(GError) error = nullptr;
    guint id = g_dbus_connection_register_object(bus, path, interface, &vtable,
                                                 retain(tray), release, &error);
    if (!id) {
      release(tray);
      g_warning("Could not export %s: %s", path, error->message);
    }
    return id;
  };
  item->object_id = export_object(kItemPath, node->interfaces[0]);
  if (item->object_id)
    item->menu_id = export_object(kMenuPath, node->interfaces[1]);
  if (!item->menu_id) {
    status_notifier_item_stop(item);
    return;
  }
  item->host_signals_id = g_dbus_connection_signal_subscribe(
      bus, kWatcher, kWatcher, nullptr, kWatcherPath, nullptr,
      G_DBUS_SIGNAL_FLAGS_NONE, host_signal, retain(tray), release);
  item->watcher_id = g_bus_watch_name_on_connection(
      bus, kWatcher, G_BUS_NAME_WATCHER_FLAGS_NONE, watcher_appeared,
      watcher_vanished, retain(tray), release);
}

void status_notifier_item_update(StatusNotifierItem* item,
                                 const TrayState& state) {
  auto* tray = item->exported;
  if (!tray) return;
  bool menu_changed = menu_fields(tray->state) != menu_fields(state);
  bool tooltip_changed = tray->state.tooltip != state.tooltip;
  if (!menu_changed && !tooltip_changed) return;
  tray->state = state;
  if (menu_changed)
    g_dbus_connection_emit_signal(
        item->connection, nullptr, kMenuPath, kMenu, "LayoutUpdated",
        g_variant_new("(ui)", ++tray->revision, kRoot), nullptr);
  if (tooltip_changed)
    g_dbus_connection_emit_signal(item->connection, nullptr, kItemPath, kItem,
                                  "NewToolTip", nullptr, nullptr);
}

TrayHost status_notifier_item_host(const StatusNotifierItem* item) {
  auto* tray = item->exported;
  if (!tray) return TrayHost::unavailable;
  return tray->querying_host || tray->registering ? TrayHost::unknown
                                                  : tray->host;
}

void status_notifier_item_refresh_host(const StatusNotifierItem* item) {
  auto* tray = item->exported;
  if (!tray || tray->watcher_owner.empty() || tray->registering ||
      tray->querying_host)
    return;
  if (tray->registered)
    query_host(item->connection, tray);
  else
    register_item(item->connection, tray);
}

void status_notifier_item_stop(StatusNotifierItem* item) {
  if (!item->exported) return;
  // Registrations can outlive the runner. Detach before unregistering, without
  // spinning the GTK main context to finish queued calls or destroy notifiers.
  g_weak_ref_set(&item->exported->app, nullptr);
  item->exported->action = nullptr;
  ++item->exported->watcher_generation;
  if (item->host_signals_id)
    g_dbus_connection_signal_unsubscribe(item->connection,
                                         item->host_signals_id);
  if (item->watcher_id) g_bus_unwatch_name(item->watcher_id);
  if (item->menu_id)
    g_dbus_connection_unregister_object(item->connection, item->menu_id);
  if (item->object_id)
    g_dbus_connection_unregister_object(item->connection, item->object_id);
  item->host_signals_id = item->watcher_id = item->menu_id = item->object_id =
      0;
  g_clear_pointer(&item->exported, release);
  g_clear_object(&item->connection);
}
