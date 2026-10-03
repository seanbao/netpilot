#include "../status_notifier_item.h"

int main() {
  g_autoptr(GApplication) app =
      g_application_new(APPLICATION_ID, G_APPLICATION_NON_UNIQUE);
  g_autoptr(GError) error = nullptr;
  g_assert_true(g_application_register(app, nullptr, &error));
  g_assert_no_error(error);

  bool dispatched = false;
  {
    StatusNotifierItem tray = {};
    status_notifier_item_start(&tray, app);
    g_assert_cmpuint(tray.object_id, !=, 0);
    g_idle_add_full(G_PRIORITY_HIGH, [](gpointer data) -> gboolean {
      *static_cast<bool*>(data) = true;
      return G_SOURCE_REMOVE;
    }, &dispatched, nullptr);
    status_notifier_item_stop(&tray);
    g_assert_false(dispatched);
    status_notifier_item_stop(&tray);
  }
  // GIO can finish unregistering after both the runner and its tray are gone.
  g_clear_object(&app);
  while (g_main_context_iteration(nullptr, FALSE)) {}
  g_assert_true(dispatched);
}
