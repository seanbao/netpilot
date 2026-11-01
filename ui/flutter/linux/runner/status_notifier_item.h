#ifndef NETPILOT_STATUS_NOTIFIER_ITEM_H_
#define NETPILOT_STATUS_NOTIFIER_ITEM_H_

#include <gio/gio.h>

#include <string>

struct TrayState {
  std::string status_label = "NetPilot · Disconnected";
  std::string tooltip = "Disconnected";
  std::string show_label = "Show NetPilot";
  std::string connection_label = "Connect";
  bool connection_enabled = false;
  std::string proxy_label = "System proxy";
  bool proxy_checked = false;
  bool proxy_enabled = false;
  std::string quit_label = "Quit";
};

using TrayAction = void (*)(GApplication*, const char*);
struct TrayExport;
struct StatusNotifierItem {
  TrayExport* exported;
  GDBusConnection* connection;
  guint object_id;
  guint menu_id;
  guint watcher_id;
  guint host_signals_id;
};

void status_notifier_item_start(StatusNotifierItem* item, GApplication* app,
                                TrayAction action = nullptr,
                                void (*watcher_lost)(GApplication*) = nullptr);
void status_notifier_item_update(StatusNotifierItem* item,
                                 const TrayState& state);
bool status_notifier_item_has_watcher(const StatusNotifierItem* item);
bool status_notifier_item_can_hide(const StatusNotifierItem* item);
void status_notifier_item_stop(StatusNotifierItem* item);

#endif  // NETPILOT_STATUS_NOTIFIER_ITEM_H_
