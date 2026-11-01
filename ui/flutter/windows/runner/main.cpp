#include <flutter/dart_project.h>
#include <flutter/flutter_view_controller.h>
#include <windows.h>

#include <utility>

#include "flutter_window.h"
#include "utils.h"

namespace {
int RunFlutter(const std::vector<std::string>& args) {
  flutter::DartProject project(L"data");
  std::vector<std::string> startup;
  for (const auto& arg : args) {
    // Protocol and file handoffs are positional inputs, including any trailing
    // words supplied by their launcher. They cannot enable runtime features.
    if (arg.empty() || arg.front() != '-') break;
    if (arg == "--system-proxy" || arg == "--enable-tun") startup.push_back(arg);
  }
  project.set_dart_entrypoint_arguments(std::move(startup));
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
  WinHandle instance_mutex;
  const bool takeover = args == std::vector<std::string>{"--enable-tun"};
  // The elevated child waits for the old GUI to finish daemon shutdown.
  const ULONGLONG deadline = GetTickCount64() + (takeover ? 30000 : 5000);
  for (;;) {
    if (!instance_mutex) {
      instance_mutex.reset(CreateMutexExW(nullptr, L"Local\\NetPilotDesktopSingleInstance",
                              CREATE_MUTEX_INITIAL_OWNER, SYNCHRONIZE | MUTEX_MODIFY_STATE));
      const DWORD status = GetLastError();
      if (instance_mutex && status != ERROR_ALREADY_EXISTS) break;
      if (!instance_mutex && status != ERROR_ACCESS_DENIED) return EXIT_FAILURE;
    }
    // An inaccessible mutex grants no authority. RaiseExisting verifies
    // the process and connects to its authenticated pipe on every attempt.
    if (!takeover && Win32Window::RaiseExisting(args)) return EXIT_SUCCESS;
    if (GetTickCount64() >= deadline) return EXIT_FAILURE;
    if (instance_mutex) {
      const DWORD wait = WaitForSingleObject(instance_mutex.get(), 50);
      if (wait == WAIT_ABANDONED || wait == WAIT_OBJECT_0) break;
      if (wait != WAIT_TIMEOUT) return EXIT_FAILURE;
    } else {
      Sleep(50);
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
  ReleaseMutex(instance_mutex.get());
  return result;
}
