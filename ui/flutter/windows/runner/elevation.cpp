#include "elevation.h"

#include <aclapi.h>
#include <sddl.h>
#include <shellapi.h>

#include <cstdlib>
#include <filesystem>

namespace {
using std::filesystem::path;
constexpr wchar_t kOverride[] = L"NETPILOT_DESKTOPD_BIN";

bool Equal(const std::wstring& a, const std::wstring& b) {
  return CompareStringOrdinal(a.c_str(), -1, b.c_str(), -1, TRUE) == CSTR_EQUAL;
}

bool InstallPrincipal(PSID sid, PSID installer) {
  return IsWellKnownSid(sid, WinLocalSystemSid) ||
         IsWellKnownSid(sid, WinBuiltinAdministratorsSid) || EqualSid(sid, installer);
}

bool ProtectedEntry(const path& entry, bool directory, PSID installer, DWORD mutations) {
  HANDLE raw =
      CreateFileW(entry.c_str(), READ_CONTROL | FILE_READ_ATTRIBUTES,
                  FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE, nullptr, OPEN_EXISTING,
                  FILE_FLAG_OPEN_REPARSE_POINT | FILE_FLAG_BACKUP_SEMANTICS, nullptr);
  WinHandle file(raw == INVALID_HANDLE_VALUE ? nullptr : raw);
  BY_HANDLE_FILE_INFORMATION info{};
  if (!file || !GetFileInformationByHandle(raw, &info) ||
      (info.dwFileAttributes & FILE_ATTRIBUTE_REPARSE_POINT) ||
      ((info.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY) != 0) != directory)
    return false;
  PSID owner = nullptr;
  PACL acl = nullptr;
  PSECURITY_DESCRIPTOR descriptor = nullptr;
  if (GetSecurityInfo(raw, SE_FILE_OBJECT, OWNER_SECURITY_INFORMATION | DACL_SECURITY_INFORMATION,
                      &owner, nullptr, &acl, nullptr, &descriptor) != ERROR_SUCCESS)
    return false;
  bool safe = owner && acl && InstallPrincipal(owner, installer);
  for (DWORD i = 0; safe && i < acl->AceCount; ++i) {
    void* ace = nullptr;
    if (!GetAce(acl, i, &ace)) {
      safe = false;
      break;
    }
    auto* allow = static_cast<ACCESS_ALLOWED_ACE*>(ace);
    if ((allow->Header.AceFlags & INHERIT_ONLY_ACE) ||
        allow->Header.AceType == ACCESS_DENIED_ACE_TYPE)
      continue;
    // Unknown granting ACE formats cannot establish a protected path.
    safe = allow->Header.AceType == ACCESS_ALLOWED_ACE_TYPE &&
           (!(allow->Mask & mutations) || InstallPrincipal(&allow->SidStart, installer));
  }
  LocalFree(descriptor);
  return safe;
}

bool InProgramFiles(const path& dir, path& root) {
  for (auto name : {L"ProgramFilesDir", L"ProgramFilesDir (x86)"}) {
    wchar_t value[32768];
    DWORD bytes = sizeof(value);
    if (RegGetValueW(HKEY_LOCAL_MACHINE, L"SOFTWARE\\Microsoft\\Windows\\CurrentVersion", name,
                     RRF_RT_REG_SZ | RRF_SUBKEY_WOW6464KEY, nullptr, value,
                     &bytes) != ERROR_SUCCESS)
      continue;
    for (path parent = dir; parent != parent.root_path(); parent = parent.parent_path()) {
      if (Equal(parent.native(), value)) {
        root = parent;
        return true;
      }
    }
  }
  return false;
}

bool DaemonReady(const std::wstring& daemon) {
  std::wstring args = L"\"" + daemon + L"\" --check-elevation-ready";
  STARTUPINFOW startup{};
  startup.cb = sizeof(startup);
  PROCESS_INFORMATION process{};
  const auto dir = path(daemon).parent_path();
  if (!CreateProcessW(daemon.c_str(), args.data(), nullptr, nullptr, FALSE, CREATE_NO_WINDOW,
                      nullptr, dir.c_str(), &startup, &process))
    return false;
  WinHandle thread(process.hThread), child(process.hProcess);
  DWORD code = 1;
  if (WaitForSingleObject(child.get(), 10000) != WAIT_OBJECT_0) {
    TerminateProcess(child.get(), EXIT_FAILURE);  // This probe never opens a session.
    return false;
  }
  return GetExitCodeProcess(child.get(), &code) && code == 0;
}
}  // namespace

std::optional<bool> ProcessIsElevated() {
  HANDLE raw = nullptr;
  if (!OpenProcessToken(GetCurrentProcess(), TOKEN_QUERY, &raw)) return std::nullopt;
  WinHandle token(raw);
  TOKEN_ELEVATION elevation{};
  DWORD bytes = 0;
  if (!GetTokenInformation(raw, TokenElevation, &elevation, sizeof(elevation), &bytes) ||
      bytes != sizeof(elevation))
    return std::nullopt;
  return elevation.TokenIsElevated != 0;
}

std::wstring ProtectedDaemonPath(const std::wstring& gui) {
  const path image(gui);
  if (!image.is_absolute() || image != image.lexically_normal() ||
      !Equal(image.filename(), L"netpilot.exe") || gui.size() < 3 || gui[1] != L':' ||
      gui[2] != L'\\' || GetDriveTypeW(image.root_path().c_str()) != DRIVE_FIXED)
    return {};
  path root;
  const auto dir = image.parent_path();
  if (!InProgramFiles(dir, root)) return {};
  const auto daemon = dir / L"netpilot-desktopd.exe";
  PSID installer = nullptr;  // NT SERVICE\TrustedInstaller, independent of OS language.
  if (!ConvertStringSidToSidW(L"S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464",
                              &installer))
    return {};
  constexpr DWORD replace = DELETE | WRITE_DAC | WRITE_OWNER | FILE_DELETE_CHILD | FILE_WRITE_EA |
                            FILE_WRITE_ATTRIBUTES | GENERIC_ALL | GENERIC_WRITE;
  constexpr DWORD modify = replace | FILE_WRITE_DATA | FILE_APPEND_DATA;
  // Validate ancestors first. Once an ancestor passes, an ordinary user
  // cannot swap or redirect the child we are about to inspect.
  path parent = image.root_path();
  bool safe = ProtectedEntry(parent, true, installer, replace);
  bool in_install = false;
  for (const path& component : dir.relative_path()) {
    if (!safe) break;
    parent /= component;
    in_install = in_install || parent == root;
    safe = ProtectedEntry(parent, true, installer, in_install ? modify : replace);
  }
  if (safe) {
    safe = ProtectedEntry(image, false, installer, modify) &&
           ProtectedEntry(daemon, false, installer, modify);
  }
  // The elevated runner loads the packaged Flutter engine and AOT code before
  // Dart can select a daemon. Check those executable payloads at the same boundary.
  if (safe) {
    for (const auto* module :
         {L"flutter_windows.dll", L"msvcp140.dll", L"vcruntime140.dll", L"vcruntime140_1.dll"}) {
      if (!ProtectedEntry(dir / module, false, installer, modify)) {
        safe = false;
        break;
      }
    }
  }
  safe = safe && ProtectedEntry(dir / L"data", true, installer, modify) &&
         ProtectedEntry(dir / L"data" / L"app.so", false, installer, modify);
  LocalFree(installer);
  return safe ? daemon.native() : std::wstring{};
}

bool ClearDaemonOverride() {
  return SetEnvironmentVariableW(kOverride, nullptr) || GetLastError() == ERROR_ENVVAR_NOT_FOUND;
}

std::wstring CheckProtectedInstallBeforeAppDlls(const std::wstring& gui,
                                               std::optional<bool> elevated) {
  const path image(gui);
  if (!elevated.has_value() || !image.is_absolute() || !image.has_filename() ||
      image != image.lexically_normal() || (*elevated && ProtectedDaemonPath(gui).empty()))
    return {};
  return (image.parent_path() / L"flutter_windows.dll").native();
}

DWORD ElevationLaunch::Start(HWND owner, bool resume) {
  const auto gui = ExecutablePath();
  if (ProtectedDaemonPath(gui).empty()) return ERROR_BAD_PATHNAME;
  if (ProcessIsElevated() != false) return ERROR_ACCESS_DENIED;
  pipe_ = CreateHandoffPipe(DesktopPipe::elevation);
  if (!pipe_) return ERROR_PIPE_BUSY;
  const auto dir = path(gui).parent_path();
  const std::wstring args = std::wstring(L"--enable-tun ") + (resume ? L"--resume-session " : L"") +
                            L"--handoff-parent=" + std::to_wstring(GetCurrentProcessId());
  SHELLEXECUTEINFOW launch{};
  launch.cbSize = sizeof(launch);
  launch.fMask = SEE_MASK_NOCLOSEPROCESS | SEE_MASK_NOASYNC | SEE_MASK_FLAG_NO_UI;
  launch.hwnd = owner;
  launch.lpVerb = L"runas";
  launch.lpFile = gui.c_str();
  launch.lpDirectory = dir.c_str();
  launch.lpParameters = args.c_str();
  launch.nShow = SW_SHOWNORMAL;
  // ShellExecuteEx has no environment parameter. Also strip independently in
  // the child, since the elevation broker can construct its own environment.
  wchar_t prior[32768];
  const DWORD size = GetEnvironmentVariableW(kOverride, prior, ARRAYSIZE(prior));
  if (size >= ARRAYSIZE(prior) || !ClearDaemonOverride()) return ERROR_BAD_ENVIRONMENT;
  const BOOL launched = ShellExecuteExW(&launch);
  const DWORD error = launched ? ERROR_SUCCESS : GetLastError();
  if (size) SetEnvironmentVariableW(kOverride, prior);
  child_.reset(launch.hProcess);
  if (!launched) return error;
  const DWORD pid = child_ ? GetProcessId(child_.get()) : 0;
  if (!pid || !VerifiedHandoffProcess(pid)) return ERROR_INVALID_DATA;
  const auto deadline = GetTickCount64() + 15000;
  while (GetTickCount64() < deadline && WaitForSingleObject(child_.get(), 20) == WAIT_TIMEOUT) {
    DWORD bytes = 0, read = 0;
    if (!PeekNamedPipe(pipe_.get(), nullptr, 0, nullptr, &bytes, nullptr)) {
      if (GetLastError() != ERROR_PIPE_LISTENING) ResetHandoffPipe(pipe_.get());
      continue;
    }
    ULONG actual = 0;
    if (!GetNamedPipeClientProcessId(pipe_.get(), &actual) || actual != pid) {
      ResetHandoffPipe(pipe_.get());
      continue;
    }
    if (bytes == 0) continue;
    BYTE ready = 0;
    if (bytes == 1 && ReadFile(pipe_.get(), &ready, 1, &read, nullptr) && ready == 1 && read == 1)
      return ERROR_SUCCESS;
    break;
  }
  return ERROR_NOT_READY;
}

bool ElevationLaunch::Finish(bool commit) {
  const BYTE decision = commit ? 1 : 0;
  bool accepted = child_ && WaitForSingleObject(child_.get(), 0) == WAIT_TIMEOUT && pipe_ &&
                  WritePipeMessage(pipe_.get(), &decision, 1);
  if (commit && accepted) {
    accepted = false;
    const auto deadline = GetTickCount64() + 3000;
    while (GetTickCount64() < deadline && WaitForSingleObject(child_.get(), 10) == WAIT_TIMEOUT) {
      DWORD bytes = 0, read = 0;
      BYTE receipt = 0;
      if (!PeekNamedPipe(pipe_.get(), nullptr, 0, nullptr, &bytes, nullptr)) break;
      if (bytes == 0) continue;
      accepted =
          bytes == 1 && ReadFile(pipe_.get(), &receipt, 1, &read, nullptr) && read == 1 && receipt == 1;
      break;
    }
  }
  pipe_.reset();
  child_.reset();
  return accepted;
}

bool AwaitElevationCommit(DWORD parent, const std::wstring& daemon) {
  if (!parent || ProcessIsElevated() != true || daemon.empty() || !ClearDaemonOverride())
    return false;
  auto peer = VerifiedHandoffProcess(parent);
  if (!peer || !DaemonReady(daemon)) return false;
  auto pipe = OpenHandoffPipe(parent, DesktopPipe::elevation);
  BYTE ready = 1, decision = 0;
  if (!pipe || !WritePipeMessage(pipe.get(), &ready, 1)) return false;
  const auto deadline = GetTickCount64() + 30000;
  while (GetTickCount64() < deadline) {
    DWORD bytes = 0, read = 0;
    if (!PeekNamedPipe(pipe.get(), nullptr, 0, nullptr, &bytes, nullptr)) return false;
    // This receipt only confirms delivery of the launch decision. The parent
    // still owns its listener and restores the proxy on normal shutdown.
    if (bytes)
      return bytes == 1 && ReadFile(pipe.get(), &decision, 1, &read, nullptr) && read == 1 &&
             decision == 1 && WritePipeMessage(pipe.get(), &decision, 1);
    Sleep(10);
  }
  return false;
}

int RunElevationSuccessor(HANDLE instance_mutex, DWORD timeout,
                          const std::function<int()>& start_window) {
  const DWORD wait = WaitForSingleObject(instance_mutex, timeout);
  if (wait != WAIT_OBJECT_0 && wait != WAIT_ABANDONED) return EXIT_FAILURE;
  const int result = start_window();
  ReleaseMutex(instance_mutex);
  return result;
}
