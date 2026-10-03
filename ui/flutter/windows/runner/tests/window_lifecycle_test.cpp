#include "../win32_window.h"

#include <cstdlib>

namespace {
class TestWindow : public Win32Window {
 public:
  int teardowns = 0;
  bool associated_at_destroy = false;

 protected:
  bool OnCreate() override { return true; }
  void OnDestroy() override {
    ++teardowns;
    associated_at_destroy =
        GetHandle() && GetWindowLongPtrW(GetHandle(), GWLP_USERDATA) ==
                           reinterpret_cast<LONG_PTR>(this);
  }
};

WNDPROC original;
bool detached_in_nc_destroy;

LRESULT CALLBACK Observe(HWND hwnd, UINT message, WPARAM wp, LPARAM lp) {
  auto* window = reinterpret_cast<TestWindow*>(
      GetWindowLongPtrW(hwnd, GWLP_USERDATA));
  LRESULT result = CallWindowProcW(original, hwnd, message, wp, lp);
  if (message == WM_NCDESTROY && window) {
    detached_in_nc_destroy = window->GetHandle() == nullptr &&
                             GetWindowLongPtrW(hwnd, GWLP_USERDATA) == 0;
  }
  return result;
}
}  // namespace

int main() {
  TestWindow window;
  for (int cycle = 1; cycle <= 2; ++cycle) {
    if (!window.Create(L"NetPilot teardown test", {0, 0}, {800, 600})) {
      return EXIT_FAILURE;
    }
    detached_in_nc_destroy = false;
    original = reinterpret_cast<WNDPROC>(SetWindowLongPtrW(
        window.GetHandle(), GWLP_WNDPROC, reinterpret_cast<LONG_PTR>(Observe)));
    if (!original) return EXIT_FAILURE;
    if (cycle == 1) {
      window.Destroy();
    } else {
      DestroyWindow(window.GetHandle());
    }
    window.Destroy();
    if (!detached_in_nc_destroy || !window.associated_at_destroy ||
        window.teardowns != cycle) {
      return EXIT_FAILURE;
    }
  }
  return EXIT_SUCCESS;
}
