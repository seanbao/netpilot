#include "../desktop_appearance.h"

#include <initializer_list>

int main(int argc, char** argv) {
  gtk_init(&argc, &argv);
  GtkSettings* settings = gtk_settings_get_default();
  for (const auto* theme : {"Yaru-dark", "Yaru-blue-dark", "Adwaita-dark", "Yaru"}) {
    g_object_set(settings, "gtk-theme-name", theme,
                 "gtk-application-prefer-dark-theme", TRUE, nullptr);
    use_light_gtk_theme(settings);
    gboolean dark = TRUE;
    g_autofree gchar* actual = nullptr;
    g_object_get(settings, "gtk-application-prefer-dark-theme", &dark,
                 "gtk-theme-name", &actual, nullptr);
    g_assert_false(dark);
    g_autofree gchar* light = g_strdup(theme);
    if (g_str_has_suffix(light, "-dark")) light[strlen(light) - 5] = '\0';
    g_assert_cmpstr(actual, ==, light);
  }
  for (const auto* desktop : {"ubuntu:GNOME", "gnome", "Ubuntu", "Budgie", "Pantheon"}) {
    g_assert_true(wayland_uses_header_bar(desktop));
  }
  for (const auto* desktop : {"KDE", "Plasma", "ubuntu:KDE", "sway", "Hyprland",
                              "wlroots", "other", "not-gnome", ""}) {
    g_assert_false(wayland_uses_header_bar(desktop));
  }
  g_assert_false(wayland_uses_header_bar(nullptr));
}
