#ifndef RUNNER_WIN32_WINDOW_H_
#define RUNNER_WIN32_WINDOW_H_

#include <windows.h>
#include <shellapi.h>

#include <string>
#include <vector>
#include "utils.h"

struct TrayState {
  std::wstring status_label = L"NetPilot";
  std::wstring tooltip = L"NetPilot";
  std::wstring show_label = L"Show NetPilot";
  std::wstring connection_label = L"Connect";
  bool connection_enabled = false;
  std::wstring proxy_label = L"System proxy";
  bool proxy_checked = false;
  bool proxy_enabled = false;
  std::wstring quit_label = L"Quit";
};

// A class abstraction for a high DPI-aware Win32 Window. Intended to be
// inherited from by classes that wish to specialize with custom
// rendering and input handling
class Win32Window {
 public:
  struct Point {
    LONG x;
    LONG y;
    Point(LONG x, LONG y) : x(x), y(y) {}
  };

  struct Size {
    unsigned int width;
    unsigned int height;
    Size(unsigned int width, unsigned int height)
        : width(width), height(height) {}
  };

  explicit Win32Window(decltype(&Shell_NotifyIconW) notify_icon = Shell_NotifyIconW);
  virtual ~Win32Window();

  // Restore the last normal bounds, using the supplied logical bounds on first
  // launch. The window stays invisible until the first Flutter frame.
  bool Create(const std::wstring& title, const Point& origin, const Size& size);

  void Show(bool start_minimized = false);
  static bool RaiseExisting(const std::vector<std::string>& args);

  // Release OS resources associated with window.
  void Destroy();

  // Inserts |content| into the window tree.
  void SetChildContent(HWND content);

  // Returns the backing Window handle to enable clients to set icon and other
  // window properties. Returns nullptr if the window has been destroyed.
  HWND GetHandle();

  // If true, closing this window will quit the application.
  void SetQuitOnClose(bool quit_on_close);

  // Return a RECT representing the bounds of the current client area.
  RECT GetClientArea();

 protected:
  // Processes and route salient window messages for mouse handling,
  // size change and DPI. Delegates handling of these to member overloads that
  // inheriting classes can handle.
  virtual LRESULT MessageHandler(HWND window,
                                 UINT const message,
                                 WPARAM const wparam,
                                 LPARAM const lparam) noexcept;

  // Called when CreateAndShow is called, allowing subclass window-related
  // setup. Subclasses should return false if setup fails.
  virtual bool OnCreate();

  // Called when Destroy is called.
  virtual void OnDestroy();
  virtual void OnPowerResume() {}
  virtual bool OnTrayAction(const char* action);
  virtual bool OnLaunchHandoff(std::vector<std::string> args);
  virtual void ShowTrayMenu(POINT location);
  void UpdateTrayState(TrayState state, bool close_to_tray);
  void RequestQuit();
  void BeginQuit() { quitting_ = true; }
  void Present();
  bool IsQuitting() const { return quitting_; }

 private:
  friend class WindowClassRegistrar;

  // OS callback called by message pump. Handles the WM_NCCREATE message which
  // is passed when the non-client area is being created and enables automatic
  // non-client DPI scaling so that the non-client area automatically
  // responds to changes in DPI. All other messages are handled by
  // MessageHandler.
  static LRESULT CALLBACK WndProc(HWND const window,
                                  UINT const message,
                                  WPARAM const wparam,
                                  LPARAM const lparam) noexcept;

  // Retrieves a class instance pointer for |window|
  static Win32Window* GetThisFromHandle(HWND const window) noexcept;

  // Keep the window frame consistent with the light Flutter canvas.
  static void UpdateTheme(HWND const window);

  void AddTrayIcon();
  void LoadTrayIcon(UINT window_dpi = 0);
  void CopyTooltip();
  void DropFiles(HDROP drop);
  void ReceiveHandoff();
  bool DeliverHandoff(const std::string& payload);
  void EndSession();
  void RememberNormalBounds(HWND window);
  decltype(&Shell_NotifyIconW) notify_icon_;
  NOTIFYICONDATAW tray_{};
  HICON owned_tray_icon_ = nullptr;
  TrayState tray_state_;
  bool tray_added_ = false;
  bool allow_file_drops_ = false;
  bool close_to_tray_ = false;
  bool hidden_to_tray_ = false;
  bool quitting_ = false;
  bool ending_session_ = false;
  bool automatic_resume_ = false;
  WinHandle handoff_pipe_;
  ULONGLONG handoff_deadline_ = 0;
  SIZE normal_size_{};
  POINT normal_origin_{};
  bool maximized_ = false;

  bool quit_on_close_ = false;

  // window handle for top level window.
  HWND window_handle_ = nullptr;

  // window handle for hosted content.
  HWND child_content_ = nullptr;
};

#endif  // RUNNER_WIN32_WINDOW_H_
