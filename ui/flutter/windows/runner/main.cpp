#include <flutter/dart_project.h>
#include <flutter/flutter_view_controller.h>
#include <windows.h>

#include <algorithm>
#include <memory>

#include "flutter_window.h"
#include "utils.h"

namespace {
int RunFlutter(const std::vector<std::string>& args) {
  flutter::DartProject project(L"data");
  if (std::find(args.begin(), args.end(), "--system-proxy") != args.end()) {
    project.set_dart_entrypoint_arguments({"--system-proxy"});
  }
  FlutterWindow window(project, args);
  window.SetQuitOnClose(true);
  if (!window.Create(L"NetPilot", {10, 10}, {1180, 780})) return EXIT_FAILURE;

  MSG msg{};
  BOOL status;
  while ((status = GetMessageW(&msg, nullptr, 0, 0)) > 0) {
    TranslateMessage(&msg);
    DispatchMessageW(&msg);
  }
  return status == -1 ? EXIT_FAILURE : EXIT_SUCCESS;
}
}  // namespace

int APIENTRY wWinMain(_In_ HINSTANCE instance, _In_opt_ HINSTANCE prev,
                      _In_ wchar_t *command_line, _In_ int show_command) {
  const auto args = GetCommandLineArguments();
  std::unique_ptr<void, decltype(&CloseHandle)> instance_mutex(
      CreateMutexExW(nullptr, L"Local\\NetPilotDesktopSingleInstance", CREATE_MUTEX_INITIAL_OWNER,
                     SYNCHRONIZE),
      CloseHandle);
  const DWORD mutex_status = GetLastError();
  if (!instance_mutex && mutex_status != ERROR_ACCESS_DENIED) return EXIT_FAILURE;
  if (!instance_mutex || mutex_status == ERROR_ALREADY_EXISTS) {
    // A concurrent first launch may still be registering its window class.
    const ULONGLONG deadline = GetTickCount64() + 5000;
    for (;;) {
      if (Win32Window::RaiseExisting(args)) return EXIT_SUCCESS;
      if (GetTickCount64() >= deadline) return EXIT_FAILURE;
      if (!instance_mutex) {
        Sleep(50);
        continue;
      }
      const DWORD wait = WaitForSingleObject(instance_mutex.get(), 50);
      if (wait == WAIT_ABANDONED || wait == WAIT_OBJECT_0) break;
      if (wait != WAIT_TIMEOUT) return EXIT_FAILURE;
    }
  }
  // Attach to console when present (e.g., 'flutter run') or create a
  // new console when running with a debugger.
  if (!::AttachConsole(ATTACH_PARENT_PROCESS) && ::IsDebuggerPresent()) {
    CreateAndAttachConsole();
  }

  // Initialize COM, so that it is available for use in the library and/or
  // plugins.
  const HRESULT com = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
  // Let the GUI request restoration while its default-priority daemon is alive.
  SetProcessShutdownParameters(0x281, 0);
  const int result = RunFlutter(args);
  if (SUCCEEDED(com)) CoUninitialize();
  return result;
}
