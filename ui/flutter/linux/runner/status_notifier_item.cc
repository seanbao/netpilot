#include "status_notifier_item.h"

namespace {

constexpr char kWatcher[] = "org.kde.StatusNotifierWatcher";
constexpr char kItemPath[] = "/StatusNotifierItem";
constexpr char kItemXml[] = R"(
<node>
  <interface name="org.kde.StatusNotifierItem">
    <property name="Id" type="s" access="read"/>
    <property name="Category" type="s" access="read"/>
    <property name="Status" type="s" access="read"/>
    <property name="Title" type="s" access="read"/>
    <property name="IconName" type="s" access="read"/>
    <property name="ItemIsMenu" type="b" access="read"/>
    <method name="Activate">
      <arg name="x" type="i" direction="in"/>
      <arg name="y" type="i" direction="in"/>
    </method>
  </interface>
</node>)";

GVariant* get_property(GDBusConnection*, const gchar*, const gchar*,
                       const gchar*, const gchar* name, GError**, gpointer) {
  if (g_str_equal(name, "Id")) return g_variant_new_string(APPLICATION_ID);
  if (g_str_equal(name, "Category")) return g_variant_new_string("Communications");
  if (g_str_equal(name, "Status")) return g_variant_new_string("Active");
  if (g_str_equal(name, "Title")) return g_variant_new_string("NetPilot");
  if (g_str_equal(name, "IconName")) return g_variant_new_string("netpilot");
  if (g_str_equal(name, "ItemIsMenu")) return g_variant_new_boolean(FALSE);
  return nullptr;
}

void method_call(GDBusConnection*, const gchar*, const gchar*, const gchar*,
                 const gchar*, GVariant*, GDBusMethodInvocation* invocation,
                 gpointer data) {
  // Only Activate(ii) is exported. GDBus checks its signature before dispatch.
  auto* item = static_cast<StatusNotifierItem*>(data);
  if (item->app) g_application_activate(item->app);
  g_dbus_method_invocation_return_value(invocation, nullptr);
}

void watcher_appeared(GDBusConnection* connection, const gchar*,
                      const gchar* owner, gpointer data) {
  // Register with this specific watcher incarnation. Its successor will
  // trigger a new appearance notification. The watcher drops the item when
  // GApplication releases its bus name on exit.
  if (!static_cast<StatusNotifierItem*>(data)->app) return;
  g_dbus_connection_call(connection, owner, "/StatusNotifierWatcher", kWatcher,
                         "RegisterStatusNotifierItem",
                         g_variant_new("(s)", APPLICATION_ID),
                         nullptr, G_DBUS_CALL_FLAGS_NO_AUTO_START, 3000,
                         nullptr, nullptr, nullptr);
}

}  // namespace

void status_notifier_item_start(StatusNotifierItem* item, GApplication* app) {
  GDBusConnection* bus = g_application_get_dbus_connection(app);
  if (!bus) return;
  static const GDBusInterfaceVTable vtable = {method_call, get_property, nullptr, {}};
  g_autoptr(GDBusNodeInfo) node = g_dbus_node_info_new_for_xml(kItemXml, nullptr);
  g_autoptr(GError) error = nullptr;
  item->object_id = g_dbus_connection_register_object(
      bus, kItemPath, node->interfaces[0], &vtable, item,
      [](gpointer data) { static_cast<StatusNotifierItem*>(data)->object_id = 0; },
      &error);
  if (!item->object_id) {
    g_warning("Could not export NetPilot tray item: %s", error->message);
    return;
  }
  item->app = app;
  item->connection = G_DBUS_CONNECTION(g_object_ref(bus));
  item->watcher_id = g_bus_watch_name_on_connection(
      bus, kWatcher, G_BUS_NAME_WATCHER_FLAGS_NONE, watcher_appeared, nullptr, item,
      [](gpointer data) { static_cast<StatusNotifierItem*>(data)->watcher_id = 0; });
}

void status_notifier_item_stop(StatusNotifierItem* item) {
  if (!item->connection) return;
  item->app = nullptr;
  g_bus_unwatch_name(item->watcher_id);
  g_dbus_connection_unregister_object(item->connection, item->object_id);
  // GIO may already have queued callbacks on the GTK main context. Drain
  // both registrations' destroy notifications before the runner goes away.
  while (item->watcher_id || item->object_id) {
    g_main_context_iteration(g_main_context_get_thread_default(), TRUE);
  }
  g_clear_object(&item->connection);
}
