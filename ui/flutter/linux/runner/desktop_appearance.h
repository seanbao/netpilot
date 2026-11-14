#ifndef NETPILOT_DESKTOP_APPEARANCE_H_
#define NETPILOT_DESKTOP_APPEARANCE_H_

#include <gtk/gtk.h>
#include <cstring>

inline void use_light_gtk_theme(GtkSettings* settings) {
  if (!settings) return;
  g_object_set(settings, "gtk-application-prefer-dark-theme", FALSE, nullptr);
  // Ubuntu can select a separate named dark theme instead of the dark variant.
  g_autofree gchar* theme = nullptr;
  g_object_get(settings, "gtk-theme-name", &theme, nullptr);
  if (theme && g_str_has_suffix(theme, "-dark") &&
      (g_str_has_prefix(theme, "Yaru-") || g_str_equal(theme, "Adwaita-dark"))) {
    theme[strlen(theme) - strlen("-dark")] = '\0';
    g_object_set(settings, "gtk-theme-name", theme, nullptr);
  }
}

inline bool wayland_uses_header_bar(const gchar* desktop) {
  g_auto(GStrv) names = g_strsplit(desktop ? desktop : "", ":", -1);
  bool header = false;
  for (gchar** name = names; *name; ++name) {
    g_autofree gchar* lower = g_ascii_strdown(*name, -1);
    if (g_str_equal(lower, "kde") || g_str_equal(lower, "plasma") ||
        g_str_equal(lower, "sway") || g_str_equal(lower, "hyprland") ||
        g_str_equal(lower, "wlroots")) return false;
    header |= g_str_equal(lower, "gnome") || g_str_equal(lower, "ubuntu") ||
              g_str_equal(lower, "budgie") || g_str_equal(lower, "pantheon");
  }
  return header;
}

#endif  // NETPILOT_DESKTOP_APPEARANCE_H_
