#include "win32_window.h"

#include <dwmapi.h>
#include <flutter_windows.h>
#include <windowsx.h>

#include <algorithm>
#include <utility>

#include "elevation.h"
#include "resource.h"
#include "utils.h"

namespace {

/// Window attribute that enables dark mode window decorations.
///
/// Redefined in case the developer's machine has a Windows SDK older than
/// version 10.0.22000.0.
/// See: https://docs.microsoft.com/windows/win32/api/dwmapi/ne-dwmapi-dwmwindowattribute
#ifndef DWMWA_USE_IMMERSIVE_DARK_MODE
#define DWMWA_USE_IMMERSIVE_DARK_MODE 20
#endif

constexpr wchar_t kWindowClassName[] = L"NetPilotDesktopWindow";
constexpr wchar_t kSettings[] = L"Software\\NetPilot\\Desktop";
constexpr UINT kTrayMessage = WM_APP + 1;
constexpr UINT kActivateMessage = WM_APP + 2;
constexpr UINT kQuitMessage = WM_APP + 3;
UINT TaskbarCreated() {
  static const UINT message = RegisterWindowMessageW(L"TaskbarCreated");
  return message;
}
enum TrayCommand : UINT { kShow = 1, kToggleConnection, kToggleProxy, kQuit };

RECT WorkArea(HMONITOR monitor) {
  MONITORINFO info{};
  info.cbSize = sizeof(info);
  if (GetMonitorInfoW(monitor, &info)) return info.rcWork;
  RECT area{0, 0, GetSystemMetrics(SM_CXSCREEN), GetSystemMetrics(SM_CYSCREEN)};
  SystemParametersInfoW(SPI_GETWORKAREA, 0, &area, 0);
  return area;
}

LONG WindowExtent(LONG logical, LONG minimum, LONG available, UINT dpi) {
  LONG maximum = std::max(1L, static_cast<LONG>(MulDiv(available, 96, dpi)));
  logical = std::clamp(logical, std::min(minimum, maximum), maximum);
  return std::min(available, static_cast<LONG>(MulDiv(logical, dpi, 96)));
}

// The number of Win32Window objects that currently exist.
static int g_active_window_count = 0;

using EnableNonClientDpiScaling = BOOL __stdcall(HWND hwnd);

template <typename Function>
Function ModuleFunction(HMODULE module, const char* name) {
  return module ? reinterpret_cast<Function>(reinterpret_cast<void*>(GetProcAddress(module, name)))
                : nullptr;
}

// Dynamically loads the |EnableNonClientDpiScaling| from the User32 module.
// This API is only needed for PerMonitor V1 awareness mode.
void EnableFullDpiSupportIfAvailable(HWND hwnd) {
  static const auto enable_non_client_dpi_scaling = ModuleFunction<EnableNonClientDpiScaling*>(
      GetModuleHandleW(L"user32.dll"), "EnableNonClientDpiScaling");
  if (enable_non_client_dpi_scaling != nullptr) {
    enable_non_client_dpi_scaling(hwnd);
  }
}

}  // namespace

// Manages the Win32Window's window class registration.
class WindowClassRegistrar {
 public:
  ~WindowClassRegistrar() = default;

  // Returns the singleton registrar instance.
  static WindowClassRegistrar* GetInstance() {
    if (!instance_) {
      instance_ = new WindowClassRegistrar();
    }
    return instance_;
  }

  // Returns the name of the window class, registering the class if it hasn't
  // previously been registered.
  const wchar_t* GetWindowClass();

  // Unregisters the window class. Should only be called if there are no
  // instances of the window.
  void UnregisterWindowClass();

 private:
  WindowClassRegistrar() = default;

  static WindowClassRegistrar* instance_;

  bool class_registered_ = false;
};

WindowClassRegistrar* WindowClassRegistrar::instance_ = nullptr;

const wchar_t* WindowClassRegistrar::GetWindowClass() {
  if (!class_registered_) {
    WNDCLASS window_class{};
    window_class.hCursor = LoadCursor(nullptr, IDC_ARROW);
    window_class.lpszClassName = kWindowClassName;
    window_class.style = CS_HREDRAW | CS_VREDRAW;
    window_class.cbClsExtra = 0;
    window_class.cbWndExtra = 0;
    window_class.hInstance = GetModuleHandle(nullptr);
    window_class.hIcon =
        LoadIcon(window_class.hInstance, MAKEINTRESOURCE(IDI_APP_ICON));
    window_class.hbrBackground = 0;
    window_class.lpszMenuName = nullptr;
    window_class.lpfnWndProc = Win32Window::WndProc;
    RegisterClass(&window_class);
    class_registered_ = true;
  }
  return kWindowClassName;
}

void WindowClassRegistrar::UnregisterWindowClass() {
  UnregisterClass(kWindowClassName, nullptr);
  class_registered_ = false;
}

Win32Window::Win32Window(decltype(&Shell_NotifyIconW) notify_icon) : notify_icon_(notify_icon) {
  ++g_active_window_count;
}

Win32Window::~Win32Window() {
  --g_active_window_count;
  Destroy();
}

bool Win32Window::Create(const std::wstring& title,
                         const Point& origin,
                         const Size& size) {
  Destroy();
  quitting_ = false;
  ending_session_ = false;
  automatic_resume_ = false;
  hidden_to_tray_ = false;
  close_to_tray_ = false;

  const wchar_t* window_class =
      WindowClassRegistrar::GetInstance()->GetWindowClass();

  POINT target_point{};
  DWORD bytes = sizeof(target_point);
  const bool saved_origin =
      RegGetValueW(HKEY_CURRENT_USER, kSettings, L"WindowOrigin", RRF_RT_REG_BINARY, nullptr,
                   &target_point, &bytes) == ERROR_SUCCESS &&
      bytes == sizeof(target_point);
  if (!saved_origin) target_point = {origin.x, origin.y};
  HMONITOR monitor = MonitorFromPoint(target_point, MONITOR_DEFAULTTONEAREST);
  const UINT dpi = FlutterDesktopGetDpiForMonitor(monitor);
  const RECT area = WorkArea(monitor);
  if (!saved_origin) {
    target_point = {MulDiv(origin.x, dpi, 96), MulDiv(origin.y, dpi, 96)};
  }
  SIZE saved{};
  bytes = sizeof(saved);
  if (RegGetValueW(HKEY_CURRENT_USER, kSettings, L"WindowSize", RRF_RT_REG_BINARY,
                   nullptr, &saved, &bytes) != ERROR_SUCCESS || bytes != sizeof(saved)) {
    saved = {static_cast<LONG>(size.width), static_cast<LONG>(size.height)};
  }
  const LONG width = WindowExtent(saved.cx, 800, area.right - area.left, dpi);
  const LONG height = WindowExtent(saved.cy, 600, area.bottom - area.top, dpi);
  normal_origin_ = {std::clamp(target_point.x, area.left, area.right - width),
                    std::clamp(target_point.y, area.top, area.bottom - height)};
  normal_size_ = {MulDiv(width, 96, dpi), MulDiv(height, 96, dpi)};

  HWND window = CreateWindow(window_class, title.c_str(), WS_OVERLAPPEDWINDOW, normal_origin_.x,
                             normal_origin_.y, width, height, nullptr, nullptr,
                             GetModuleHandle(nullptr), this);

  if (!window) {
    return false;
  }
  ChangeWindowMessageFilterEx(window, kActivateMessage, MSGFLT_ALLOW, nullptr);
  handoff_pipe_ = CreateHandoffPipe(DesktopPipe::launch);
  allow_file_drops_ = ProcessIsElevated() == false;
  if (!allow_file_drops_) {
    // HDROP carries no authenticated sender. If a process-wide filter
    // overrides UIPI, disable native drops in this window altogether.
    CHANGEFILTERSTRUCT filter{sizeof(CHANGEFILTERSTRUCT), 0};
    allow_file_drops_ = ChangeWindowMessageFilterEx(window, WM_DROPFILES, MSGFLT_DISALLOW, &filter) &&
                        filter.ExtStatus != MSGFLTINFO_ALLOWED_HIGHER;
  }
  DragAcceptFiles(window, allow_file_drops_);
  if (TaskbarCreated()) {
    ChangeWindowMessageFilterEx(window, TaskbarCreated(), MSGFLT_ALLOW, nullptr);
  }
  DWORD maximized = 0;
  bytes = sizeof(maximized);
  maximized_ = RegGetValueW(HKEY_CURRENT_USER, kSettings, L"WindowMaximized", RRF_RT_REG_DWORD,
                            nullptr, &maximized, &bytes) == ERROR_SUCCESS &&
               maximized == 1;

  UpdateTheme(window);

  return OnCreate();
}

void Win32Window::Show(bool start_minimized) {
  if (!window_handle_ || quitting_ || hidden_to_tray_ || IsWindowVisible(window_handle_)) return;
  if (start_minimized && tray_added_) {
    hidden_to_tray_ = true;
    return;
  }
  ShowWindow(window_handle_, maximized_ ? SW_SHOWMAXIMIZED : SW_SHOWNORMAL);
}

void Win32Window::Present() {
  if (quitting_) return;
  hidden_to_tray_ = false;
  const int show = maximized_ ? SW_SHOWMAXIMIZED : SW_SHOW;
  ShowWindow(window_handle_, IsIconic(window_handle_) ? SW_RESTORE : show);
  SetForegroundWindow(window_handle_);
}

bool Win32Window::RaiseExisting(const std::vector<std::string>& args) {
  std::string payload;
  for (const auto& arg : LaunchHandoffArguments(args, true)) {
    if (!payload.empty()) payload += '\n';
    payload += arg;
  }
  HWND window = nullptr;
  while ((window = FindWindowExW(nullptr, window, kWindowClassName, L"NetPilot")) != nullptr) {
    DWORD pid = 0;
    GetWindowThreadProcessId(window, &pid);
    auto peer = VerifiedHandoffProcess(pid);
    if (!peer) continue;
    const auto activate = [&]() {
      DWORD current = 0;
      DWORD_PTR result = 0;
      return GetWindowThreadProcessId(window, &current) && current == pid &&
             SendMessageTimeoutW(window, kActivateMessage, 0, 0, SMTO_ABORTIFHUNG | SMTO_ERRORONEXIT,
                                 2000, &result) != 0 && result != 0;
    };
    AllowSetForegroundWindow(pid);
    // Activation also lets the server reclaim a disconnected pipe instance.
    if (!activate()) continue;
    if (payload.empty()) return true;
    auto pipe = OpenHandoffPipe(pid, DesktopPipe::launch);
    if (!pipe || !WritePipeMessage(pipe.get(), payload.data(), static_cast<DWORD>(payload.size())) ||
        !activate()) continue;
    BYTE accepted = 0;
    DWORD available = 0, read = 0;
    if (PeekNamedPipe(pipe.get(), nullptr, 0, nullptr, &available, nullptr) && available == 1 &&
        ReadFile(pipe.get(), &accepted, 1, &read, nullptr) && read == 1 && accepted == 1)
      return true;
  }
  return false;
}

void Win32Window::DropFiles(HDROP drop) {
  const SIZE_T size = GlobalSize(reinterpret_cast<HGLOBAL>(drop));
  if (!size || size > kMaxDropBytes) {
    DragFinish(drop);
    return;
  }
  std::vector<std::string> files;
  const UINT count = DragQueryFileW(drop, 0xffffffff, nullptr, 0);
  if (count > kMaxDropFiles) {
    DragFinish(drop);
    return;
  }
  size_t bytes = 0;
  for (UINT i = 0; !quitting_ && i < count; ++i) {
    const UINT length = DragQueryFileW(drop, i, nullptr, 0);
    if (!length || length >= 32768) continue;
    std::wstring path(length + 1, L'\0');
    if (DragQueryFileW(drop, i, path.data(), length + 1) != length) continue;
    auto arg = Utf8FromUtf16(path.c_str());
    if (arg.find("://") != std::string::npos) continue;
    auto valid = LaunchHandoffArguments({arg}, false, kMaxDropBytes);
    if (valid.empty()) continue;
    const size_t extra = arg.size() + (files.empty() ? 0 : 1);
    if (extra > kMaxDropBytes - bytes) {
      DragFinish(drop);
      return;
    }
    bytes += extra;
    files.push_back(std::move(arg));
  }
  DragFinish(drop);
  if (!files.empty() && OnLaunchHandoff(std::move(files))) Present();
}

void Win32Window::ReceiveHandoff() {
  if (!handoff_pipe_ || quitting_) return;
  const auto pipe = handoff_pipe_.get();
  DWORD bytes = 0;
  if (!PeekNamedPipe(pipe, nullptr, 0, nullptr, &bytes, nullptr)) {
    if (GetLastError() != ERROR_PIPE_LISTENING) ResetHandoffPipe(pipe);
    handoff_deadline_ = 0;
    return;
  }
  if (!bytes) {
    if (!handoff_deadline_) handoff_deadline_ = GetTickCount64() + 2500;
    if (GetTickCount64() >= handoff_deadline_) {
      ResetHandoffPipe(pipe);
      handoff_deadline_ = 0;
    }
    return;
  }
  ULONG client = 0;
  auto peer = GetNamedPipeClientProcessId(pipe, &client) ? VerifiedHandoffProcess(client) : WinHandle{};
  if (!peer || bytes > kMaxLaunchHandoffBytes) {
    ResetHandoffPipe(pipe);
    return;
  }
  std::string payload(bytes, '\0');
  DWORD read = 0;
  const BYTE accepted = ReadFile(pipe, payload.data(), bytes, &read, nullptr) && read == bytes &&
                        DeliverHandoff(payload);
  WritePipeMessage(pipe, &accepted, 1);
  handoff_deadline_ = GetTickCount64() + 2500;
}

bool Win32Window::DeliverHandoff(const std::string& payload) {
  if (payload.find('\0') != std::string::npos) return false;
  std::vector<std::string> lines;
  for (size_t start = 0; start < payload.size();) {
    const size_t end = payload.find('\n', start);
    if (end != start) lines.push_back(payload.substr(start, end - start));
    if (end == std::string::npos) break;
    start = end + 1;
  }
  auto args = LaunchHandoffArguments(lines, false);
  if (args.empty() || !OnLaunchHandoff(std::move(args))) return false;
  Present();
  return true;
}

void Win32Window::CopyTooltip() {
  size_t count = std::min<size_t>(tray_state_.tooltip.size(), ARRAYSIZE(tray_.szTip) - 1);
  if (count && IS_HIGH_SURROGATE(tray_state_.tooltip[count - 1])) --count;
  tray_state_.tooltip.copy(tray_.szTip, count);
  tray_.szTip[count] = L'\0';
}

void Win32Window::UpdateTrayState(TrayState state, bool close_to_tray) {
  tray_state_ = std::move(state);
  close_to_tray_ = close_to_tray;
  CopyTooltip();
  if (tray_added_) notify_icon_(NIM_MODIFY, &tray_);
}

void Win32Window::LoadTrayIcon(UINT window_dpi) {
  // The notification area and the application window may be on different monitors.
  static const auto user32 = GetModuleHandleW(L"user32.dll");
  static const auto metrics = ModuleFunction<int(WINAPI*)(int, UINT)>(user32, "GetSystemMetricsForDpi");
  static const auto window_dpi_for = ModuleFunction<UINT(WINAPI*)(HWND)>(user32, "GetDpiForWindow");
  const auto window_monitor = MonitorFromWindow(tray_.hWnd, MONITOR_DEFAULTTONEAREST);
  auto monitor = window_monitor;
  NOTIFYICONIDENTIFIER id{};
  id.cbSize = sizeof(id);
  id.hWnd = tray_.hWnd;
  id.uID = tray_.uID;
  RECT rect{};
  if (SUCCEEDED(Shell_NotifyIconGetRect(&id, &rect))) {
    monitor = MonitorFromRect(&rect, MONITOR_DEFAULTTONEAREST);
  } else if (const HWND taskbar = FindWindowW(L"Shell_TrayWnd", nullptr)) {
    monitor = MonitorFromWindow(taskbar, MONITOR_DEFAULTTONEAREST);
  }
  UINT dpi = 0;
  if (monitor == window_monitor) {
    dpi = window_dpi;
    if (!dpi && window_dpi_for) dpi = window_dpi_for(tray_.hWnd);
  }
  if (!dpi && metrics) {
    // GetDpiForMonitor is exported by Shcore on Windows 8.1 and later.
    static const auto shcore = LoadLibraryExW(L"shcore.dll", nullptr, LOAD_LIBRARY_SEARCH_SYSTEM32);
    static const auto monitor_dpi = ModuleFunction<HRESULT(WINAPI*)(HMONITOR, int, UINT*, UINT*)>(
        shcore, "GetDpiForMonitor");
    UINT x = 0, y = 0;
    if (monitor_dpi && SUCCEEDED(monitor_dpi(monitor, 0 /* MDT_EFFECTIVE_DPI */, &x, &y))) dpi = x;
  }
  const auto size = [dpi](int which) {
    const int value = dpi && metrics ? metrics(which, dpi) : 0;
    return value > 0 ? value : GetSystemMetrics(which);
  };
  HICON icon = static_cast<HICON>(
      LoadImageW(GetModuleHandleW(nullptr), MAKEINTRESOURCEW(IDI_APP_ICON), IMAGE_ICON,
                 size(SM_CXSMICON), size(SM_CYSMICON), LR_DEFAULTCOLOR));
  if (owned_tray_icon_) DestroyIcon(owned_tray_icon_);
  owned_tray_icon_ = icon;
  tray_.hIcon = icon ? icon : LoadIconW(GetModuleHandleW(nullptr), MAKEINTRESOURCEW(IDI_APP_ICON));
}

void Win32Window::AddTrayIcon() {
  tray_.cbSize = sizeof(tray_);
  tray_.hWnd = window_handle_;
  tray_.uID = 1;
  tray_.uFlags = NIF_ICON | NIF_TIP | NIF_MESSAGE | NIF_SHOWTIP;
  tray_.uCallbackMessage = kTrayMessage;
  LoadTrayIcon();
  CopyTooltip();
  tray_added_ = notify_icon_(NIM_ADD, &tray_) != FALSE;
  if (tray_added_) {
    tray_.uVersion = NOTIFYICON_VERSION_4;
    if (!notify_icon_(NIM_SETVERSION, &tray_)) {
      notify_icon_(NIM_DELETE, &tray_);
      tray_added_ = false;
    }
  }
  if (!tray_added_ && hidden_to_tray_) Present();
}

void Win32Window::ShowTrayMenu(POINT location) {
  HMENU menu = CreatePopupMenu();
  if (!menu) return;
  AppendMenuW(menu, MF_STRING | MF_DISABLED | MF_GRAYED, 0, tray_state_.status_label.c_str());
  AppendMenuW(menu, MF_SEPARATOR, 0, nullptr);
  AppendMenuW(menu, MF_STRING, kShow, tray_state_.show_label.c_str());
  AppendMenuW(menu, MF_STRING | (tray_state_.connection_enabled ? MF_ENABLED : MF_GRAYED),
              kToggleConnection, tray_state_.connection_label.c_str());
  AppendMenuW(menu,
              MF_STRING | (tray_state_.proxy_enabled ? MF_ENABLED : MF_GRAYED) |
                  (tray_state_.proxy_checked ? MF_CHECKED : MF_UNCHECKED),
              kToggleProxy, tray_state_.proxy_label.c_str());
  AppendMenuW(menu, MF_SEPARATOR, 0, nullptr);
  AppendMenuW(menu, MF_STRING, kQuit, tray_state_.quit_label.c_str());
  SetForegroundWindow(window_handle_);
  const UINT command = TrackPopupMenu(menu, TPM_RETURNCMD | TPM_RIGHTBUTTON,
      location.x, location.y, 0, window_handle_, nullptr);
  DestroyMenu(menu);
  PostMessageW(window_handle_, WM_NULL, 0, 0);
  if (quitting_) return;
  switch (command) {
    case kShow:
      Present();
      break;
    case kToggleConnection:
      OnTrayAction("toggle_connection");
      break;
    case kToggleProxy:
      OnTrayAction("toggle_system_proxy");
      break;
    case kQuit:
      if (!OnTrayAction("quit")) RequestQuit();
      break;
    default:
      notify_icon_(NIM_SETFOCUS, &tray_);
  }
}

// static
LRESULT CALLBACK Win32Window::WndProc(HWND const window,
                                      UINT const message,
                                      WPARAM const wparam,
                                      LPARAM const lparam) noexcept {
  if (message == WM_NCCREATE) {
    auto window_struct = reinterpret_cast<CREATESTRUCT*>(lparam);
    SetWindowLongPtr(window, GWLP_USERDATA,
                     reinterpret_cast<LONG_PTR>(window_struct->lpCreateParams));

    auto that = static_cast<Win32Window*>(window_struct->lpCreateParams);
    EnableFullDpiSupportIfAvailable(window);
    that->window_handle_ = window;
  } else if (Win32Window* that = GetThisFromHandle(window)) {
    // Flutter's default WM_CLOSE asks Dart to dispose the daemon. Decide
    // whether this is only a hide before giving the engine that message.
    if (message == WM_CLOSE) {
      if (that->tray_added_ && that->close_to_tray_ && !that->quitting_) {
        that->hidden_to_tray_ = true;
        ShowWindow(window, SW_HIDE);
        return 0;
      }
      // The engine may redispatch WM_CLOSE after asynchronous daemon disposal.
      that->quitting_ = true;
    }
    // Complete the native lifetime even if a Flutter plugin handles messages.
    if (message == WM_DESTROY) {
      that->quitting_ = true;
      that->child_content_ = nullptr;
      that->OnDestroy();
      if (that->quit_on_close_) PostQuitMessage(0);
      return 0;
    }
    if (message == WM_NCDESTROY) {
      SetWindowLongPtr(window, GWLP_USERDATA, 0);
      that->window_handle_ = nullptr;
      return DefWindowProc(window, message, wparam, lparam);
    }
    if (message == WM_DROPFILES || message == kActivateMessage ||
        message == WM_POWERBROADCAST ||
        message == WM_QUERYENDSESSION || message == WM_ENDSESSION) {
      return that->Win32Window::MessageHandler(window, message, wparam, lparam);
    }
    return that->MessageHandler(window, message, wparam, lparam);
  }

  return DefWindowProc(window, message, wparam, lparam);
}

LRESULT
Win32Window::MessageHandler(HWND hwnd,
                            UINT const message,
                            WPARAM const wparam,
                            LPARAM const lparam) noexcept {
  if (TaskbarCreated() && message == TaskbarCreated()) {
    AddTrayIcon();
    return 0;
  }
  switch (message) {
    case kActivateMessage:
      if (quitting_) return FALSE;
      ReceiveHandoff();
      Present();
      return TRUE;
    case kQuitMessage:
      Destroy();
      return 0;
    case WM_QUERYENDSESSION:
      return TRUE;
    case WM_ENDSESSION:
      if (wparam != FALSE && !ending_session_) EndSession();
      return 0;
    case WM_POWERBROADCAST:
      if (wparam == PBT_APMSUSPEND) {
        automatic_resume_ = false;
      } else if (wparam == PBT_APMRESUMEAUTOMATIC || wparam == PBT_APMRESUMESUSPEND) {
        if (!quitting_ && (wparam == PBT_APMRESUMEAUTOMATIC || !automatic_resume_)) OnPowerResume();
        automatic_resume_ = wparam == PBT_APMRESUMEAUTOMATIC;
      } else {
        break;
      }
      return TRUE;
    case WM_DROPFILES:
      if (allow_file_drops_) DropFiles(reinterpret_cast<HDROP>(wparam));
      else DragFinish(reinterpret_cast<HDROP>(wparam));
      return 0;
    case kTrayMessage:
      if (!tray_added_ || quitting_) return 0;
      switch (LOWORD(lparam)) {
        case WM_CONTEXTMENU: {
          POINT location{GET_X_LPARAM(wparam), GET_Y_LPARAM(wparam)};
          if (location.x == -1 && location.y == -1) GetCursorPos(&location);
          ShowTrayMenu(location);
          break;
        }
        case NIN_SELECT:
        case NIN_KEYSELECT:
          Present();
          break;
      }
      return 0;
    case WM_GETMINMAXINFO: {
      HMONITOR monitor = MonitorFromWindow(hwnd, MONITOR_DEFAULTTONEAREST);
      const RECT area = WorkArea(monitor);
      const UINT dpi = FlutterDesktopGetDpiForMonitor(monitor);
      auto limits = reinterpret_cast<MINMAXINFO*>(lparam);
      limits->ptMinTrackSize = {
          WindowExtent(800, 800, area.right - area.left, dpi),
          WindowExtent(600, 600, area.bottom - area.top, dpi)};
      return 0;
    }
    case WM_DPICHANGED: {
      auto newRectSize = reinterpret_cast<RECT*>(lparam);
      LONG newWidth = newRectSize->right - newRectSize->left;
      LONG newHeight = newRectSize->bottom - newRectSize->top;

      SetWindowPos(hwnd, nullptr, newRectSize->left, newRectSize->top, newWidth,
                   newHeight, SWP_NOZORDER | SWP_NOACTIVATE);
      if (tray_added_) {
        LoadTrayIcon(LOWORD(wparam));
        notify_icon_(NIM_MODIFY, &tray_);
      }

      return 0;
    }
    case WM_DISPLAYCHANGE:
      if (tray_added_) {
        LoadTrayIcon();
        notify_icon_(NIM_MODIFY, &tray_);
      }
      break;
    case WM_MOVE:
      RememberNormalBounds(hwnd);
      return 0;
    case WM_SIZE: {
      if (wparam != SIZE_MINIMIZED) maximized_ = wparam == SIZE_MAXIMIZED;
      if (wparam == SIZE_RESTORED) RememberNormalBounds(hwnd);
      RECT rect = GetClientArea();
      if (child_content_ != nullptr) {
        // Size and position the child window.
        MoveWindow(child_content_, rect.left, rect.top, rect.right - rect.left,
                   rect.bottom - rect.top, TRUE);
      }
      return 0;
    }

    case WM_ACTIVATE:
      if (child_content_ != nullptr) {
        SetFocus(child_content_);
      }
      return 0;

    case WM_DWMCOLORIZATIONCOLORCHANGED:
      UpdateTheme(hwnd);
      return 0;
  }

  return DefWindowProc(hwnd, message, wparam, lparam);
}

void Win32Window::RememberNormalBounds(HWND window) {
  RECT outer{};
  if (!IsIconic(window) && !IsZoomed(window) && GetWindowRect(window, &outer)) {
    const auto dpi =
        FlutterDesktopGetDpiForMonitor(MonitorFromWindow(window, MONITOR_DEFAULTTONEAREST));
    normal_origin_ = {outer.left, outer.top};
    normal_size_ = {MulDiv(outer.right - outer.left, 96, dpi),
                    MulDiv(outer.bottom - outer.top, 96, dpi)};
  }
}

bool Win32Window::OnTrayAction(const char*) { return false; }
bool Win32Window::OnLaunchHandoff(std::vector<std::string>) { return false; }

void Win32Window::RequestQuit() {
  if (!window_handle_) return;
  BeginQuit();
  // Unwind the Flutter channel callback before tearing down its engine.
  PostMessageW(window_handle_, kQuitMessage, 0, 0);
}

void Win32Window::EndSession() {
  ending_session_ = true;
  const bool already_quitting = quitting_;
  quitting_ = true;
  if (already_quitting || OnTrayAction("quit")) {
    // Dart acknowledges quit after the daemon has restored the proxy. Windows
    // may terminate us when WM_ENDSESSION returns, so dispatch that handshake
    // here, bounded even if the engine or daemon is unresponsive.
    const ULONGLONG deadline = GetTickCount64() + 4000;
    while (window_handle_) {
      const ULONGLONG now = GetTickCount64();
      if (now >= deadline ||
          MsgWaitForMultipleObjectsEx(0, nullptr, static_cast<DWORD>(deadline - now), QS_ALLINPUT,
                                      MWMO_INPUTAVAILABLE) != WAIT_OBJECT_0)
        break;
      MSG msg{};
      if (PeekMessageW(&msg, nullptr, 0, 0, PM_REMOVE)) {
        if (msg.message == WM_QUIT) {
          PostQuitMessage(static_cast<int>(msg.wParam));
          break;
        }
        TranslateMessage(&msg);
        DispatchMessageW(&msg);
      }
    }
  }
  if (window_handle_) Destroy();
}

void Win32Window::Destroy() {
  if (window_handle_) {
    DestroyWindow(window_handle_);
  }
  if (g_active_window_count == 0) {
    WindowClassRegistrar::GetInstance()->UnregisterWindowClass();
  }
}

Win32Window* Win32Window::GetThisFromHandle(HWND const window) noexcept {
  return reinterpret_cast<Win32Window*>(
      GetWindowLongPtr(window, GWLP_USERDATA));
}

void Win32Window::SetChildContent(HWND content) {
  child_content_ = content;
  SetParent(content, window_handle_);
  RECT frame = GetClientArea();

  MoveWindow(content, frame.left, frame.top, frame.right - frame.left,
             frame.bottom - frame.top, true);

  SetFocus(child_content_);
}

RECT Win32Window::GetClientArea() {
  RECT frame;
  GetClientRect(window_handle_, &frame);
  return frame;
}

HWND Win32Window::GetHandle() {
  return window_handle_;
}

void Win32Window::SetQuitOnClose(bool quit_on_close) {
  quit_on_close_ = quit_on_close;
}

bool Win32Window::OnCreate() {
  AddTrayIcon();
  return true;
}

void Win32Window::OnDestroy() {
  handoff_pipe_.reset();
  handoff_deadline_ = 0;
  if (tray_.hWnd) {
    if (tray_added_) notify_icon_(NIM_DELETE, &tray_);
    tray_added_ = false;
    if (owned_tray_icon_) DestroyIcon(owned_tray_icon_);
    owned_tray_icon_ = nullptr;
    tray_ = {};
    if (normal_size_.cx > 0 && normal_size_.cy > 0) {
      RegSetKeyValueW(HKEY_CURRENT_USER, kSettings, L"WindowSize", REG_BINARY,
                      &normal_size_, sizeof(normal_size_));
      RegSetKeyValueW(HKEY_CURRENT_USER, kSettings, L"WindowOrigin", REG_BINARY, &normal_origin_,
                      sizeof(normal_origin_));
      const DWORD maximized = maximized_ ? 1 : 0;
      RegSetKeyValueW(HKEY_CURRENT_USER, kSettings, L"WindowMaximized", REG_DWORD, &maximized,
                      sizeof(maximized));
    }
  }
}

void Win32Window::UpdateTheme(HWND const window) {
  BOOL enable_dark_mode = FALSE;
  DwmSetWindowAttribute(window, DWMWA_USE_IMMERSIVE_DARK_MODE,
                        &enable_dark_mode, sizeof(enable_dark_mode));
}
