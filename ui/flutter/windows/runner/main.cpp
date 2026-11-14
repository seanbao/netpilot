#include <flutter/dart_project.h>
#include <flutter/flutter_view_controller.h>
#include <windows.h>
#ifdef _MSC_VER
#include <delayimp.h>
#include <cstring>
#endif

#include <charconv>
#include <filesystem>
#include <string_view>
#include <utility>

#include "flutter_window.h"
#include "utils.h"

namespace {
constexpr wchar_t kInstanceMutex[] = L"Local\\NetPilotDesktopSingleInstance";
HMODULE flutter_engine = nullptr;

#ifdef _MSC_VER
FARPROC WINAPI ResolveDelayImport(unsigned notification, PDelayLoadInfo info) {
  if (notification == dliNotePreLoadLibrary &&
      _stricmp(info->szDll, "flutter_windows.dll") == 0) {
    if (!flutter_engine) ExitProcess(EXIT_FAILURE);
    return reinterpret_cast<FARPROC>(flutter_engine);
  }
  return nullptr;
}
#endif

int RunFlutter(const std::vector<std::string>& args, bool takeover) {
  const auto data = std::filesystem::path(ExecutablePath()).parent_path() / L"data";
  flutter::DartProject project(data.native());
  std::vector<std::string> startup;
  for (const auto& arg : args) {
    // Protocol and file handoffs are positional inputs, including any trailing
    // words supplied by their launcher. They cannot enable runtime features.
    if (arg.empty() || arg.front() != '-') break;
    if (arg == "--system-proxy" || arg == "--enable-tun" || (takeover && arg == "--resume-session"))
      startup.push_back(arg);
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

#ifdef _MSC_VER
extern "C" const PfnDliHook __pfnDliNotifyHook2 = ResolveDelayImport;
#endif

int APIENTRY wWinMain(_In_ HINSTANCE, _In_opt_ HINSTANCE, _In_ wchar_t*, _In_ int) {
  if (!SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32)) return EXIT_FAILURE;
  const auto gui = ExecutablePath();
  const auto elevated = ProcessIsElevated();
  const auto engine_path = CheckProtectedInstallBeforeAppDlls(gui, elevated);
  if (engine_path.empty()) {
    if (elevated != true) return EXIT_FAILURE;
    const bool zh = PRIMARYLANGID(GetUserDefaultUILanguage()) == LANG_CHINESE;
    MessageBoxW(
        nullptr,
        zh ? L"\u8bf7\u5c06\u5b8c\u6574\u7684 NetPilot \u5b89\u88c5\u5728\u53d7\u4fdd\u62a4\u7684 "
             L"Program Files "
             L"\u76ee\u5f55\uff0c\u518d\u4ee5\u7ba1\u7406\u5458\u8eab\u4efd\u542f\u52a8\u3002"
           : L"Install the complete NetPilot bundle in a protected Program Files directory before "
             L"running as Administrator.",
        L"NetPilot", MB_OK | MB_ICONINFORMATION);
    return EXIT_FAILURE;
  }
  if (*elevated && !ClearDaemonOverride()) return EXIT_FAILURE;
  // Keep the verified module alive for every delay-loaded import and destructor.
  flutter_engine = LoadLibraryExW(engine_path.c_str(), nullptr,
                                  LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR | LOAD_LIBRARY_SEARCH_SYSTEM32);
  if (!flutter_engine) return EXIT_FAILURE;
  const auto args = GetCommandLineArguments();
  WinHandle instance_mutex;
  bool takeover = false;
  constexpr std::string_view prefix = "--handoff-parent=";
  if (!args.empty() && args.back().compare(0, prefix.size(), prefix) == 0) {
    DWORD parent = 0;
    const auto end = args.back().data() + args.back().size();
    const auto parsed = std::from_chars(args.back().data() + prefix.size(), end, parent);
    // Pin the old instance object before acknowledging readiness. Ordinary
    // launches only create a new object, so cannot win the transfer.
    instance_mutex.reset(OpenMutexW(SYNCHRONIZE | MUTEX_MODIFY_STATE, FALSE, kInstanceMutex));
    if (!instance_mutex || parsed.ec != std::errc{} || parsed.ptr != end ||
        args.front() != "--enable-tun" ||
        !(args.size() == 2 || (args.size() == 3 && args[1] == "--resume-session")) ||
        !AwaitElevationCommit(parent, ProtectedDaemonPath(gui)))
      return EXIT_FAILURE;
    takeover = true;
  }
  const ULONGLONG deadline = GetTickCount64() + (takeover ? 30000 : 5000);
  for (;;) {
    if (!instance_mutex) {
      instance_mutex.reset(CreateMutexExW(nullptr, kInstanceMutex, CREATE_MUTEX_INITIAL_OWNER,
                                          SYNCHRONIZE | MUTEX_MODIFY_STATE));
      const DWORD status = GetLastError();
      if (instance_mutex && status != ERROR_ALREADY_EXISTS) break;
      if (!instance_mutex && status != ERROR_ACCESS_DENIED) return EXIT_FAILURE;
    }
    // An inaccessible mutex grants no authority. RaiseExisting verifies
    // the process and connects to its authenticated pipe on every attempt.
    if (!takeover) {
      instance_mutex.reset();
      if (Win32Window::RaiseExisting(args)) return EXIT_SUCCESS;
    }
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
  const int result = RunFlutter(args, takeover);
  if (SUCCEEDED(com)) CoUninitialize();
  ReleaseMutex(instance_mutex.get());
  return result;
}
