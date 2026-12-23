#include "../win32_window.h"
#include "../utils.h"
#include "../elevation.h"

#include <cstdlib>
#include <filesystem>
#include <iostream>
#include <shlobj.h>
#include <thread>
#include <utility>

namespace {
bool shell_available = true;
UINT tray_message;
std::wstring tooltip;
SIZE tray_size{};

BOOL WINAPI Notify(DWORD operation, PNOTIFYICONDATAW icon) {
  if (operation == NIM_ADD) tray_message = icon->uCallbackMessage;
  if (operation == NIM_MODIFY) {
    tooltip = icon->szTip;
    ICONINFO image{};
    if (GetIconInfo(icon->hIcon, &image)) {
      BITMAP bits{};
      if (GetObjectW(image.hbmColor, sizeof(bits), &bits)) tray_size = {bits.bmWidth, bits.bmHeight};
      DeleteObject(image.hbmColor);
      DeleteObject(image.hbmMask);
    }
  }
  return shell_available ? TRUE : FALSE;
}

class TestWindow : public Win32Window {
 public:
  TestWindow() : Win32Window(Notify) {}
  using Win32Window::RequestQuit;
  using Win32Window::UpdateTrayState;
  int teardowns = 0;
  bool associated_at_destroy = false;
  int menus = 0;
  int quit_actions = 0;
  int wakes = 0;
  bool dart_ready = false;
  bool accept_handoff = true;
  std::vector<std::string> handoff;

 protected:
  void OnPowerResume() override { ++wakes; }
  void ShowTrayMenu(POINT) override { ++menus; }
  bool OnLaunchHandoff(std::vector<std::string> args) override {
    if (!accept_handoff) return false;
    handoff = std::move(args);
    return true;
  }
  bool OnTrayAction(const char* action) override {
    if (!dart_ready || std::string(action) != "quit") return false;
    ++quit_actions;
    RequestQuit();  // Dart's acknowledgement after daemon disposal.
    return true;
  }
  void OnDestroy() override {
    ++teardowns;
    associated_at_destroy =
        GetHandle() && GetWindowLongPtrW(GetHandle(), GWLP_USERDATA) ==
                           reinterpret_cast<LONG_PTR>(this);
    Win32Window::OnDestroy();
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
bool TestTeardown() {
  TestWindow window;
  for (int cycle = 1; cycle <= 2; ++cycle) {
    if (!window.Create(L"NetPilot teardown test", {0, 0}, {800, 600})) {
      return false;
    }
    detached_in_nc_destroy = false;
    original = reinterpret_cast<WNDPROC>(SetWindowLongPtrW(
        window.GetHandle(), GWLP_WNDPROC, reinterpret_cast<LONG_PTR>(Observe)));
    if (!original) return false;
    if (cycle == 1) {
      window.Destroy();
    } else {
      DestroyWindow(window.GetHandle());
    }
    window.Destroy();
    if (!detached_in_nc_destroy || !window.associated_at_destroy ||
        window.teardowns != cycle) {
      return false;
    }
  }
  return true;
}

bool DrainMessages() {
  MSG msg{};
  bool quit = false;
  while (PeekMessageW(&msg, nullptr, 0, 0, PM_REMOVE)) {
    if (msg.message == WM_QUIT) {
      quit = true;
    } else {
      TranslateMessage(&msg);
      DispatchMessageW(&msg);
    }
  }
  return quit;
}

bool TestTrayAndSession() {
  TestWindow window;
  const auto create = [&]() { return window.Create(L"NetPilot tray test", {10, 10}, {800, 600}); };
  if (!create()) return false;
  const auto hwnd = window.GetHandle();
  SendMessageW(hwnd, WM_POWERBROADCAST, PBT_APMSUSPEND, 0);
  SendMessageW(hwnd, WM_POWERBROADCAST, PBT_APMPOWERSTATUSCHANGE, 0);
  if (window.wakes != 0) return false;
  SendMessageW(hwnd, WM_POWERBROADCAST, PBT_APMRESUMEAUTOMATIC, 0);
  SendMessageW(hwnd, WM_POWERBROADCAST, PBT_APMRESUMESUSPEND, 0);
  if (window.wakes != 1) return false;
  SendMessageW(hwnd, WM_POWERBROADCAST, PBT_APMSUSPEND, 0);
  SendMessageW(hwnd, WM_POWERBROADCAST, PBT_APMRESUMESUSPEND, 0);
  if (window.wakes != 2) return false;

  const auto metrics = reinterpret_cast<int(WINAPI*)(int, UINT)>(
      reinterpret_cast<void*>(GetProcAddress(GetModuleHandleW(L"user32.dll"), "GetSystemMetricsForDpi")));
  const auto taskbar = FindWindowW(L"Shell_TrayWnd", nullptr);
  MONITORINFO monitor{};
  monitor.cbSize = sizeof(monitor);
  if (!GetMonitorInfoW(MonitorFromWindow(taskbar ? taskbar : hwnd, MONITOR_DEFAULTTONEAREST), &monitor))
    return false;
  RECT bounds = monitor.rcWork;
  for (const UINT dpi : {96u, 192u}) {
    tray_size = {};
    SendMessageW(hwnd, WM_DPICHANGED, MAKEWPARAM(dpi, dpi), reinterpret_cast<LPARAM>(&bounds));
    if (tray_size.cx != (metrics ? metrics(SM_CXSMICON, dpi) : GetSystemMetrics(SM_CXSMICON)) ||
        tray_size.cy != (metrics ? metrics(SM_CYSMICON, dpi) : GetSystemMetrics(SM_CYSMICON)))
      return false;
  }
  window.SetQuitOnClose(true);
  TrayState state;
  state.tooltip = std::wstring(126, L'x') + L"\U0001F4BB";
  window.UpdateTrayState(state, true);
  if (tooltip != std::wstring(126, L'x')) return false;  // No split surrogate.
  window.Show(true);
  if (IsWindowVisible(hwnd)) return false;
  SendMessageW(hwnd, tray_message, 0, MAKELPARAM(NIN_KEYSELECT, 1));
  if (!IsWindowVisible(hwnd)) return false;
  SendMessageW(hwnd, tray_message, 0, MAKELPARAM(WM_RBUTTONUP, 1));
  SendMessageW(hwnd, tray_message, MAKELPARAM(-1, -1), MAKELPARAM(WM_CONTEXTMENU, 1));
  if (window.menus != 1) return false;
  SendMessageW(hwnd, WM_CLOSE, 0, 0);
  if (window.GetHandle() != hwnd || IsWindowVisible(hwnd) || DrainMessages()) return false;

  const UINT restarted = RegisterWindowMessageW(L"TaskbarCreated");
  shell_available = false;
  SendMessageW(hwnd, restarted, 0, 0);
  if (!IsWindowVisible(hwnd)) return false;
  shell_available = true;
  SendMessageW(hwnd, restarted, 0, 0);
  SendMessageW(hwnd, WM_CLOSE, 0, 0);
  if (IsWindowVisible(hwnd) || !window.GetHandle()) return false;
  window.RequestQuit();
  if (!DrainMessages() || window.GetHandle()) return false;

  shell_available = false;
  if (!create()) return false;
  window.UpdateTrayState({}, true);
  window.Show(true);
  if (!IsWindowVisible(window.GetHandle())) return false;
  SendMessageW(window.GetHandle(), WM_CLOSE, 0, 0);
  if (window.GetHandle() || !DrainMessages()) return false;
  shell_available = true;
  if (!create()) return false;
  window.Show();
  window.UpdateTrayState({}, false);
  SendMessageW(window.GetHandle(), WM_CLOSE, 0, 0);
  if (window.GetHandle() || !DrainMessages()) return false;

  for (const bool ready : {false, true}) {
    if (!create()) return false;
    window.dart_ready = ready;
    window.UpdateTrayState({}, true);
    const HWND session = window.GetHandle();
    if (SendMessageW(session, WM_QUERYENDSESSION, 0, ENDSESSION_LOGOFF) != TRUE) return false;
    SendMessageW(session, WM_ENDSESSION, FALSE, ENDSESSION_LOGOFF);
    if (!IsWindow(session) || window.quit_actions != 0) return false;
    SendMessageW(session, WM_ENDSESSION, TRUE, ENDSESSION_LOGOFF);
    if (window.GetHandle() || !DrainMessages() || window.quit_actions != (ready ? 1 : 0))
      return false;
  }
  return true;
}

bool TestLaunchHandoff() {
  TestWindow window;
  if (!window.Create(L"NetPilot", {0, 0}, {800, 600})) return false;
  const std::string uri = "netpilot://install-config?url=https%3A%2F%2Fexample.invalid";
  const std::string file = Utf8FromUtf16(std::filesystem::absolute(L"local.YmL").c_str());
  const std::vector<std::string> expected{uri, file};
  if (!VerifiedHandoffProcess(GetCurrentProcessId()) || VerifiedHandoffProcess(0)) return false;
  if (!Win32Window::RaiseExisting(expected) || window.handoff != expected) return false;
  window.accept_handoff = false;
  if (Win32Window::RaiseExisting(expected)) return false;
  window.accept_handoff = true;
  for (const bool relative : {false, true}) {
    if (!LaunchHandoffArguments({R"(\\host.invalid\share\external.yaml)",
                                 R"(\\\\host.invalid\share\external.yaml)",
                                 R"(//host.invalid/share/other.yml)",
                                 R"(/\host.invalid/share/mixed.yaml)",
                                 R"(\\?\UNC\host.invalid\share\external.yaml)",
                                 "file://host.invalid/x.yml"},
                                relative).empty())
      return false;
  }
  for (wchar_t letter = L'A'; letter <= L'Z'; ++letter) {
    const std::wstring drive = std::wstring(1, letter) + L":\\";
    const UINT type = GetDriveTypeW(drive.c_str());
    if (type != DRIVE_REMOTE && type != DRIVE_NO_ROOT_DIR && type != DRIVE_UNKNOWN) continue;
    const auto path = Utf8FromUtf16((drive + L"external.yaml").c_str());
    if (!LaunchHandoffArguments({path, "file:///" + path}, false).empty()) return false;
  }
  std::wstring names = Utf16FromUtf8(file);
  names.push_back(L'\0');
  names += L"C:\\ignored.txt";
  names.push_back(L'\0');  // c_str() supplies the second terminating NUL.
  auto block = GlobalAlloc(GHND, sizeof(DROPFILES) + (names.size() + 1) * sizeof(wchar_t));
  if (!block) return false;
  auto drop = static_cast<DROPFILES*>(GlobalLock(block));
  if (!drop) { GlobalFree(block); return false; }
  drop->pFiles = sizeof(DROPFILES);
  drop->fWide = TRUE;
  memcpy(drop + 1, names.c_str(), (names.size() + 1) * sizeof(wchar_t));
  GlobalUnlock(block);
  SendMessageW(window.GetHandle(), WM_DROPFILES, reinterpret_cast<WPARAM>(block), 0);
  if (window.handoff != std::vector<std::string>{file}) return false;
  if (LaunchHandoffArguments({"--minimized", uri, "local.YmL", "a\nb.yaml", "-x.yaml", "x.txt"},
                             true) != expected)
    return false;
  // Old-format window messages can only reach the default window procedure.
  window.handoff.clear();
  std::string payload = uri + "\n" + file;
  COPYDATASTRUCT data{0x4E504844, static_cast<DWORD>(payload.size()), payload.data()};
  if (SendMessageW(window.GetHandle(), WM_COPYDATA, 0, reinterpret_cast<LPARAM>(&data)) ||
      !window.handoff.empty()) return false;
  return Win32Window::RaiseExisting(expected) && window.handoff == expected;
}

bool TestFailedElevationStartup() {
  WinHandle mutex(CreateMutexW(nullptr, TRUE, nullptr));
  if (!mutex) return false;
  bool started = false;
  int result = EXIT_SUCCESS;
  std::thread blocked([&]() {
    result = RunElevationSuccessor(mutex.get(), 0, [&]() {
      started = true;
      return EXIT_SUCCESS;
    });
  });
  blocked.join();
  if (started || result != EXIT_FAILURE || !ReleaseMutex(mutex.get())) return false;

  class FailedWindow : public TestWindow {
    bool OnCreate() override { return false; }
  };
  std::thread successor([&]() {
    result = RunElevationSuccessor(mutex.get(), 0, [&]() {
      started = true;
      FailedWindow window;
      return window.Create(L"NetPilot elevation test", {0, 0}, {800, 600})
                 ? EXIT_SUCCESS : EXIT_FAILURE;
    });
  });
  successor.join();
  // No successor daemon exists in either case. The outgoing daemon's quit
  // has already restored the account settings before its mutex was released.
  if (!started || result != EXIT_FAILURE ||
      WaitForSingleObject(mutex.get(), 0) != WAIT_OBJECT_0) return false;
  return ReleaseMutex(mutex.get()) != FALSE;
}

bool TestElevationPolicy() {
  ElevationLaunch launch;
  if (launch.Start(nullptr, true) != ERROR_BAD_PATHNAME) return false;
  const auto portable = std::filesystem::temp_directory_path() / L"netpilot.exe";
  if (CheckProtectedInstallBeforeAppDlls(portable.native(), false) !=
          (portable.parent_path() / L"flutter_windows.dll").native() ||
      !CheckProtectedInstallBeforeAppDlls(portable.native(), true).empty() ||
      !CheckProtectedInstallBeforeAppDlls(portable.native(), std::nullopt).empty() ||
      !CheckProtectedInstallBeforeAppDlls(L"netpilot.exe", false).empty() ||
      !CheckProtectedInstallBeforeAppDlls(L"C:\\portable\\..\\netpilot.exe", false).empty())
    return false;
  // User environment variables cannot designate a protected installation.
  if (!SetEnvironmentVariableW(L"ProgramFiles", portable.parent_path().c_str()) ||
      !SetEnvironmentVariableW(L"NETPILOT_DESKTOPD_BIN", L"checkout\\netpilot-desktopd.exe") ||
      !ProtectedDaemonPath(portable.native()).empty() || !ProtectedDaemonPath(L"netpilot.exe").empty() ||
      !ClearDaemonOverride() || !ProcessIsElevated().has_value()) return false;
  wchar_t value[2];
  return GetEnvironmentVariableW(L"NETPILOT_DESKTOPD_BIN", value, 2) == 0 &&
         GetLastError() == ERROR_ENVVAR_NOT_FOUND;
}

bool TestPlacement() {
  constexpr wchar_t settings[] = L"Software\\NetPilot\\Desktop";
  POINT disconnected{1000000, 1000000};
  if (RegSetKeyValueW(HKEY_CURRENT_USER, settings, L"WindowOrigin", REG_BINARY, &disconnected,
                      sizeof(disconnected)) != ERROR_SUCCESS)
    return false;
  TestWindow window;
  const auto create = [&]() {
    return window.Create(L"NetPilot placement test", {0, 0}, {800, 600});
  };
  if (!create()) return false;
  window.Show();
  RECT bounds{};
  MONITORINFO monitor{};
  monitor.cbSize = sizeof(monitor);
  if (!GetWindowRect(window.GetHandle(), &bounds) ||
      !GetMonitorInfoW(MonitorFromWindow(window.GetHandle(), MONITOR_DEFAULTTONEAREST), &monitor) ||
      bounds.left < monitor.rcWork.left || bounds.top < monitor.rcWork.top ||
      bounds.right > monitor.rcWork.right || bounds.bottom > monitor.rcWork.bottom)
    return false;
  ShowWindow(window.GetHandle(), SW_MAXIMIZE);
  window.Destroy();
  if (!create()) return false;
  window.Show();
  if (!IsZoomed(window.GetHandle())) return false;
  ShowWindow(window.GetHandle(), SW_RESTORE);
  RECT restored{};
  // The saved logical size can round by one pixel on a scaled monitor.
  return GetWindowRect(window.GetHandle(), &restored) && bounds.left == restored.left &&
         bounds.top == restored.top && std::abs(bounds.right - restored.right) <= 1 &&
         std::abs(bounds.bottom - restored.bottom) <= 1;
}
}  // namespace

int main() {
  const std::wstring subkey =
      L"Software\\NetPilotWindowTest-" + std::to_wstring(GetCurrentProcessId());
  HKEY root = nullptr;
  if (RegCreateKeyExW(HKEY_CURRENT_USER, subkey.c_str(), 0, nullptr, 0, KEY_ALL_ACCESS, nullptr,
                      &root, nullptr) != ERROR_SUCCESS)
    return EXIT_FAILURE;
  bool passed = false;
  if (RegOverridePredefKey(HKEY_CURRENT_USER, root) == ERROR_SUCCESS) {
    passed = TestTeardown() && TestTrayAndSession() && TestLaunchHandoff() && TestPlacement() &&
             TestElevationPolicy() && TestFailedElevationStartup();
    RegOverridePredefKey(HKEY_CURRENT_USER, nullptr);
  }
  RegCloseKey(root);
  RegDeleteTreeW(HKEY_CURRENT_USER, subkey.c_str());
  if (!passed) std::cerr << "Win32 lifecycle test failed\n";
  return passed ? EXIT_SUCCESS : EXIT_FAILURE;
}
