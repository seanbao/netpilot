#include <functional>
#include <string>
#include <vector>

#include "../status_notifier_item.h"

namespace {
constexpr char kMenu[] = "com.canonical.dbusmenu";
constexpr char kItem[] = "org.kde.StatusNotifierItem";
constexpr char kWatcher[] = "org.kde.StatusNotifierWatcher";
std::vector<std::string> actions;
int host_losses = 0;

struct Watcher {
  GDBusMethodInvocation* pending = nullptr;
  bool hosted = false;
  int queries = 0;
};

guint export_watcher(GDBusConnection* bus, Watcher* watcher) {
  g_autoptr(GDBusNodeInfo) node = g_dbus_node_info_new_for_xml(
      "<node><interface name='org.kde.StatusNotifierWatcher'>"
      "<method name='RegisterStatusNotifierItem'><arg type='s' "
      "direction='in'/></method>"
      "<property name='IsStatusNotifierHostRegistered' type='b' access='read'/>"
      "</interface></node>",
      nullptr);
  static const GDBusInterfaceVTable vtable = {
      [](GDBusConnection*, const gchar*, const gchar*, const gchar*,
         const gchar*, GVariant*, GDBusMethodInvocation* invocation,
         gpointer data) { static_cast<Watcher*>(data)->pending = invocation; },
      [](GDBusConnection*, const gchar*, const gchar*, const gchar*,
         const gchar*, GError**, gpointer data) -> GVariant* {
        auto* mock = static_cast<Watcher*>(data);
        ++mock->queries;
        return g_variant_new_boolean(mock->hosted);
      },
      nullptr,
      {}};
  return g_dbus_connection_register_object(bus, "/StatusNotifierWatcher",
                                           node->interfaces[0], &vtable,
                                           watcher, nullptr, nullptr);
}

struct Reply {
  bool done = false;
  GVariant* value = nullptr;
  GError* error = nullptr;
  ~Reply() {
    g_clear_pointer(&value, g_variant_unref);
    g_clear_error(&error);
  }
};

void wait_for(const std::function<bool()>& ready) {
  const gint64 deadline = g_get_monotonic_time() + 5 * G_TIME_SPAN_SECOND;
  while (!ready()) {
    g_assert_cmpint(g_get_monotonic_time(), <, deadline);
    g_main_context_iteration(nullptr, FALSE);
    g_usleep(1000);
  }
}

void request(GDBusConnection* bus, const char* path, const char* interface,
             const char* method, GVariant* args, Reply* reply) {
  g_dbus_connection_call(
      bus, g_dbus_connection_get_unique_name(bus), path, interface, method,
      args, nullptr, G_DBUS_CALL_FLAGS_NONE, 3000, nullptr,
      [](GObject* source, GAsyncResult* result, gpointer data) {
        auto* out = static_cast<Reply*>(data);
        out->value = g_dbus_connection_call_finish(G_DBUS_CONNECTION(source),
                                                   result, &out->error);
        out->done = true;
      },
      reply);
}

GVariant* call(GDBusConnection* bus, const char* method, GVariant* args,
               const char* path = "/StatusNotifierMenu",
               const char* interface = kMenu) {
  Reply reply;
  request(bus, path, interface, method, args, &reply);
  wait_for([&] { return reply.done; });
  g_assert_no_error(reply.error);
  return g_steal_pointer(&reply.value);
}

GVariant* clicked(gint id, const char* event = "clicked") {
  return g_variant_new("(isvu)", id, event, g_variant_new_int32(0), 0u);
}

void check_menu(GDBusConnection* bus, StatusNotifierItem* tray) {
  g_autoptr(GVariant) initial =
      call(bus, "GetLayout", g_variant_new("(iias)", 0, -1, nullptr));
  g_assert_true(g_variant_is_of_type(initial, G_VARIANT_TYPE("(u(ia{sv}av))")));
  g_autoptr(GVariant) root = g_variant_get_child_value(initial, 1);
  g_autoptr(GVariant) children = g_variant_get_child_value(root, 2);
  g_assert_cmpuint(g_variant_n_children(children), ==, 7);
  for (gint i = 1; i <= 7; ++i) {
    g_autoptr(GVariant) box = g_variant_get_child_value(children, i - 1);
    g_autoptr(GVariant) node = g_variant_get_variant(box);
    gint id;
    g_variant_get_child(node, 0, "i", &id);
    g_assert_cmpint(id, ==, i);
  }
  g_autoptr(GVariant) shallow =
      call(bus, "GetLayout", g_variant_new("(iias)", 0, 0, nullptr));
  g_autoptr(GVariant) shallow_root = g_variant_get_child_value(shallow, 1);
  g_autoptr(GVariant) empty = g_variant_get_child_value(shallow_root, 2);
  g_assert_cmpuint(g_variant_n_children(empty), ==, 0);

  for (int id : {1, 2, 4, 5, 6}) {
    g_autoptr(GVariant) ignored = call(bus, "Event", clicked(id));
  }
  g_assert_true(actions.empty());
  std::vector<std::string> signals;
  auto subscribe = [&](const char* interface) {
    return g_dbus_connection_signal_subscribe(
        bus, g_dbus_connection_get_unique_name(bus), interface, nullptr,
        nullptr, nullptr, G_DBUS_SIGNAL_FLAGS_NONE,
        [](GDBusConnection*, const gchar*, const gchar*, const gchar*,
           const gchar* name, GVariant*, gpointer data) {
          static_cast<std::vector<std::string>*>(data)->emplace_back(name);
        },
        &signals, nullptr);
  };
  guint menu_signals = subscribe(kMenu);
  guint item_signals = subscribe(kItem);
  TrayState state;
  state.status_label = "NetPilot · 已连接";
  state.tooltip = "已连接";
  state.proxy_checked = state.proxy_enabled = state.connection_enabled = true;
  status_notifier_item_update(tray, state);
  status_notifier_item_update(tray, state);
  wait_for([&] { return signals.size() >= 2; });
  g_assert_true(
      (signals == std::vector<std::string>{"LayoutUpdated", "NewToolTip"}));
  g_dbus_connection_signal_unsubscribe(bus, menu_signals);
  g_dbus_connection_signal_unsubscribe(bus, item_signals);

  const char* names[] = {"label", nullptr};
  g_autoptr(GVariant) filtered =
      call(bus, "GetLayout", g_variant_new("(ii^as)", 1, -1, names));
  guint revision;
  g_variant_get_child(filtered, 0, "u", &revision);
  g_assert_cmpuint(revision, ==, 2);
  g_autoptr(GVariant) header = g_variant_get_child_value(filtered, 1);
  g_autoptr(GVariant) props = g_variant_get_child_value(header, 1);
  const gchar* label;
  g_assert_cmpuint(g_variant_n_children(props), ==, 1);
  g_assert_true(g_variant_lookup(props, "label", "&s", &label));
  g_assert_cmpstr(label, ==, state.status_label.c_str());
  g_autoptr(GVariant) group = call(bus, "GetGroupProperties",
                                   g_variant_new("(aias)", nullptr, nullptr));
  g_autoptr(GVariant) rows = g_variant_get_child_value(group, 0);
  g_assert_cmpuint(g_variant_n_children(rows), ==, 8);
  g_autoptr(GVariant) checked =
      call(bus, "GetProperty", g_variant_new("(is)", 5, "toggle-state"));
  g_autoptr(GVariant) toggle = nullptr;
  g_variant_get(checked, "(v)", &toggle);
  g_assert_cmpint(g_variant_get_int32(toggle), ==, 1);
  g_autoptr(GVariant) about = call(bus, "AboutToShow", g_variant_new("(i)", 0));
  gboolean update;
  g_variant_get(about, "(b)", &update);
  g_assert_false(update);

  g_autoptr(GVariant) properties =
      call(bus, "GetAll", g_variant_new("(s)", kItem), "/StatusNotifierItem",
           "org.freedesktop.DBus.Properties");
  g_autoptr(GVariant) all = g_variant_get_child_value(properties, 0);
  const gchar* path;
  g_assert_true(g_variant_lookup(all, "Menu", "&o", &path));
  g_assert_cmpstr(path, ==, "/StatusNotifierMenu");
  g_autoptr(GVariant) tip =
      g_variant_lookup_value(all, "ToolTip", G_VARIANT_TYPE("(sa(iiay)ss)"));
  g_assert_nonnull(tip);
  const gchar* text;
  g_variant_get_child(tip, 3, "&s", &text);
  g_assert_cmpstr(text, ==, state.tooltip.c_str());

  for (int id : {3, 4, 5, 7}) {
    g_autoptr(GVariant) delivered = call(bus, "Event", clicked(id));
  }
  g_autoptr(GVariant) ignored = call(bus, "Event", clicked(4, "hovered"));
  g_assert_true(
      (actions == std::vector<std::string>{"show", "toggle_connection",
                                           "toggle_system_proxy", "quit"}));
}
}  // namespace

int main() {
  g_autoptr(GApplication) app =
      g_application_new(APPLICATION_ID, G_APPLICATION_NON_UNIQUE);
  g_autoptr(GError) error = nullptr;
  g_assert_true(g_application_register(app, nullptr, &error));
  g_assert_no_error(error);
  g_signal_connect(app, "activate", G_CALLBACK(+[](GApplication*, gpointer) {
                     actions.emplace_back("show");
                   }),
                   nullptr);

  bool dispatched = false;
  Reply pending_menu, pending_item;
  {
    StatusNotifierItem tray = {};
    status_notifier_item_start(
        &tray, app,
        [](GApplication*, const char* action) { actions.emplace_back(action); },
        [](GApplication*) { ++host_losses; });
    g_assert_cmpuint(tray.object_id, !=, 0);
    g_assert_cmpuint(tray.menu_id, !=, 0);
    g_assert_false(status_notifier_item_has_watcher(&tray));
    Watcher mock;
    guint object = export_watcher(tray.connection, &mock);
    g_assert_cmpuint(object, !=, 0);
    auto own = [&] {
      return g_bus_own_name_on_connection(tray.connection, kWatcher,
                                          G_BUS_NAME_OWNER_FLAGS_NONE, nullptr,
                                          nullptr, nullptr, nullptr);
    };
    guint watcher = own();
    wait_for([&] { return mock.pending != nullptr; });
    g_assert_false(status_notifier_item_has_watcher(&tray));
    g_dbus_method_invocation_return_dbus_error(g_steal_pointer(&mock.pending),
                                               "org.kde.Error.Rejected",
                                               "Fixture registration failure");
    g_bus_unown_name(watcher);
    watcher = own();
    wait_for([&] { return mock.pending != nullptr; });
    g_dbus_method_invocation_return_value(g_steal_pointer(&mock.pending),
                                          nullptr);
    wait_for([&] { return mock.queries > 0; });
    g_assert_false(status_notifier_item_has_watcher(&tray));
    auto set_host = [&](bool hosted) {
      mock.hosted = hosted;
      g_dbus_connection_emit_signal(tray.connection, nullptr,
                                    "/StatusNotifierWatcher", kWatcher,
                                    hosted ? "StatusNotifierHostRegistered"
                                           : "StatusNotifierHostUnregistered",
                                    nullptr, nullptr);
    };
    set_host(true);
    wait_for([&] { return status_notifier_item_has_watcher(&tray); });
    set_host(false);
    wait_for([&] { return host_losses == 1; });
    g_assert_false(status_notifier_item_has_watcher(&tray));
    set_host(true);
    wait_for([&] { return status_notifier_item_has_watcher(&tray); });
    g_bus_unown_name(watcher);
    wait_for([&] { return host_losses == 2; });
    g_assert_false(status_notifier_item_has_watcher(&tray));
    check_menu(tray.connection, &tray);
    actions.clear();
    watcher = own();
    wait_for([&] { return mock.pending != nullptr; });
    request(tray.connection, "/StatusNotifierMenu", kMenu, "Event", clicked(7),
            &pending_menu);
    request(tray.connection, "/StatusNotifierItem", kItem, "Activate",
            g_variant_new("(ii)", 0, 0), &pending_item);
    g_dbus_connection_flush_sync(tray.connection, nullptr, nullptr);
    g_idle_add_full(
        G_PRIORITY_HIGH,
        [](gpointer data) -> gboolean {
          *static_cast<bool*>(data) = true;
          return G_SOURCE_REMOVE;
        },
        &dispatched, nullptr);
    status_notifier_item_stop(&tray);
    g_assert_false(dispatched);
    g_dbus_method_invocation_return_value(mock.pending, nullptr);
    g_bus_unown_name(watcher);
    g_dbus_connection_unregister_object(g_application_get_dbus_connection(app),
                                        object);
    status_notifier_item_stop(&tray);
  }
  g_clear_object(&app);
  wait_for(
      [&] { return pending_menu.done && pending_item.done && dispatched; });
  g_assert_true(actions.empty());
}
