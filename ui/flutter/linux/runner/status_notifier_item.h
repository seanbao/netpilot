#ifndef NETPILOT_STATUS_NOTIFIER_ITEM_H_
#define NETPILOT_STATUS_NOTIFIER_ITEM_H_

#include <gio/gio.h>

struct StatusNotifierItem {
  GWeakRef* app_ref;  // Owned by the exported object registration.
  GDBusConnection* connection;
  guint object_id;
  guint watcher_id;
};

void status_notifier_item_start(StatusNotifierItem* item, GApplication* app);
void status_notifier_item_stop(StatusNotifierItem* item);

#endif  // NETPILOT_STATUS_NOTIFIER_ITEM_H_
