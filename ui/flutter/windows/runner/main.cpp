#include <flutter/dart_project.h>
#include <flutter/flutter_view_controller.h>
#include <windows.h>

#include <memory>

#include "flutter_window.h"
#include "utils.h"

int APIENTRY wWinMain(_In_ HINSTANCE instance, _In_opt_ HINSTANCE prev,
                      _In_ wchar_t *command_line, _In_ int show_command) {
  std::unique_ptr<void, decltype(&CloseHandle)> instance_mutex(
      CreateMutexW(nullptr, TRUE, L"Local\\NetPilotDesktopSingleInstance"),
      CloseHandle);
  const DWORD mutex_status = GetLastError();
  if (!instance_mutex) return EXIT_FAILURE;
  if (mutex_status == ERROR_ALREADY_EXISTS) {
    // A concurrent first launch may still be registering its window class.
    for (int attempt = 0; ; ++attempt) {
      if (Win32Window::RaiseExisting()) return EXIT_SUCCESS;
      const DWORD wait = WaitForSingleObject(instance_mutex.get(), 50);
      if (wait == WAIT_ABANDONED || wait == WAIT_OBJECT_0) break;
      if (wait != WAIT_TIMEOUT || attempt >= 99) return EXIT_FAILURE;
    }
  }
  // Attach to console when present (e.g., 'flutter run') or create a
  // new console when running with a debugger.
  if (!::AttachConsole(ATTACH_PARENT_PROCESS) && ::IsDebuggerPresent()) {
    CreateAndAttachConsole();
  }

  // Initialize COM, so that it is available for use in the library and/or
  // plugins.
  ::CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);

  flutter::DartProject project(L"data");

  std::vector<std::string> command_line_arguments =
      GetCommandLineArguments();

  project.set_dart_entrypoint_arguments(std::move(command_line_arguments));

  FlutterWindow window(project);
  Win32Window::Point origin(10, 10);
  Win32Window::Size size(1180, 780);
  if (!window.Create(L"NetPilot", origin, size)) {
    return EXIT_FAILURE;
  }
  window.SetQuitOnClose(true);

  ::MSG msg;
  while (::GetMessage(&msg, nullptr, 0, 0) > 0) {
    ::TranslateMessage(&msg);
    ::DispatchMessage(&msg);
  }

  ::CoUninitialize();
  return EXIT_SUCCESS;
}
