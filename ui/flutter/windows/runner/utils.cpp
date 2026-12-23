#include "utils.h"

#include <flutter_windows.h>
#include <io.h>
#include <stdio.h>
#include <windows.h>
#include <shellapi.h>
#include <sddl.h>

#include <filesystem>
#include <iostream>
#include <limits>
#include <utility>

namespace {
std::vector<BYTE> ProcessUser(HANDLE process) {
  HANDLE raw = nullptr;
  if (!OpenProcessToken(process, TOKEN_QUERY, &raw)) return {};
  WinHandle token(raw);
  DWORD bytes = 0;
  GetTokenInformation(raw, TokenUser, nullptr, 0, &bytes);
  std::vector<BYTE> buffer(bytes);
  if (!bytes || !GetTokenInformation(raw, TokenUser, buffer.data(), bytes, &bytes)) return {};
  PSID sid = reinterpret_cast<TOKEN_USER*>(buffer.data())->User.Sid;
  std::vector<BYTE> copy(GetLengthSid(sid));
  if (!CopySid(static_cast<DWORD>(copy.size()), copy.data(), sid)) return {};
  return copy;
}

std::wstring ProcessImage(HANDLE process, DWORD flags) {
  std::wstring path(32768, L'\0');
  DWORD size = static_cast<DWORD>(path.size());
  if (!QueryFullProcessImageNameW(process, flags, path.data(), &size)) return {};
  path.resize(size);
  return path;
}

std::wstring NormalizedPath(std::wstring path) {
  if (path.rfind(L"\\\\?\\UNC\\", 0) == 0) path = L"\\\\" + path.substr(8);
  else if (path.rfind(L"\\\\?\\", 0) == 0) path.erase(0, 4);
  return std::filesystem::path(path).lexically_normal().native();
}

std::wstring HandoffPipeName(DWORD server, DesktopPipe kind) {
  return L"\\\\.\\pipe\\NetPilotDesktopHandoff-" + std::to_wstring(server) + (kind == DesktopPipe::launch ? L"-launch" : L"-elevation");
}

bool LocalDrivePath(const std::wstring& path) {
  if (path.size() < 3 || !((path[0] >= L'A' && path[0] <= L'Z') ||
                           (path[0] >= L'a' && path[0] <= L'z')) ||
      path[1] != L':' || (path[2] != L'\\' && path[2] != L'/')) return false;
  const wchar_t root[] = {path[0], L':', L'\\', L'\0'};
  const UINT type = GetDriveTypeW(root);
  return type == DRIVE_FIXED || type == DRIVE_REMOVABLE || type == DRIVE_CDROM ||
         type == DRIVE_RAMDISK;
}

// GetModuleFileNameW can retain a launch-time alias or different casing.
// Resolve ambiguous spellings only after comparing the kernel image names.
bool SameLocalImage(const std::wstring& self, const std::wstring& peer) {
  auto identify = [](const std::wstring& path, BY_HANDLE_FILE_INFORMATION& info) {
    if (!LocalDrivePath(path)) return false;
    HANDLE raw = CreateFileW(path.c_str(), FILE_READ_ATTRIBUTES,
                             FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE,
                             nullptr, OPEN_EXISTING, 0, nullptr);
    WinHandle file(raw == INVALID_HANDLE_VALUE ? nullptr : raw);
    return file && GetFileInformationByHandle(raw, &info) &&
           (info.nFileIndexHigh != 0 || info.nFileIndexLow != 0);
  };
  BY_HANDLE_FILE_INFORMATION a{}, b{};
  return identify(self, a) && identify(peer, b) && a.dwVolumeSerialNumber == b.dwVolumeSerialNumber &&
         a.nFileIndexHigh == b.nFileIndexHigh && a.nFileIndexLow == b.nFileIndexLow;
}
}  // namespace

WinHandle VerifiedHandoffProcess(DWORD pid) {
  WinHandle peer(OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, FALSE, pid));
  DWORD own_session, peer_session;
  if (!peer || !ProcessIdToSessionId(GetCurrentProcessId(), &own_session) ||
      !ProcessIdToSessionId(pid, &peer_session) || own_session != peer_session) return {};
  const auto self = NormalizedPath(ExecutablePath());
  const auto image = NormalizedPath(ProcessImage(peer.get(), 0));
  const auto native = ProcessImage(GetCurrentProcess(), PROCESS_NAME_NATIVE);
  const auto peer_native = ProcessImage(peer.get(), PROCESS_NAME_NATIVE);
  if (self.empty() || image.empty() || native.empty() ||
      CompareStringOrdinal(native.c_str(), -1, peer_native.c_str(), -1, TRUE) != CSTR_EQUAL)
    return {};
  if ((native != peer_native ||
       CompareStringOrdinal(self.c_str(), -1, image.c_str(), -1, TRUE) != CSTR_EQUAL) &&
      !SameLocalImage(self, image)) return {};
  auto own_user = ProcessUser(GetCurrentProcess());
  auto peer_user = ProcessUser(peer.get());
  if (own_user.empty() || peer_user.empty() || !EqualSid(own_user.data(), peer_user.data()))
    return {};
  return peer;
}

WinHandle CreateHandoffPipe(DesktopPipe kind) {
  auto user = ProcessUser(GetCurrentProcess());
  LPWSTR sid = nullptr;
  if (user.empty() || !ConvertSidToStringSidW(user.data(), &sid)) return {};
  // Only this user can connect, including their medium-integrity Explorer launch.
  const std::wstring acl = L"D:P(A;;GA;;;" + std::wstring(sid) + L")S:(ML;;NW;;;ME)";
  LocalFree(sid);
  PSECURITY_DESCRIPTOR descriptor = nullptr;
  if (!ConvertStringSecurityDescriptorToSecurityDescriptorW(acl.c_str(), SDDL_REVISION_1,
                                                            &descriptor, nullptr)) return {};
  SECURITY_ATTRIBUTES security{sizeof(SECURITY_ATTRIBUTES), descriptor, FALSE};
  HANDLE pipe = CreateNamedPipeW(HandoffPipeName(GetCurrentProcessId(), kind).c_str(),
      PIPE_ACCESS_DUPLEX | FILE_FLAG_FIRST_PIPE_INSTANCE,
      PIPE_TYPE_MESSAGE | PIPE_READMODE_MESSAGE | PIPE_NOWAIT | PIPE_REJECT_REMOTE_CLIENTS,
      1, 32, static_cast<DWORD>(kMaxLaunchHandoffBytes), 0, &security);
  LocalFree(descriptor);
  if (pipe == INVALID_HANDLE_VALUE) return {};
  ConnectNamedPipe(pipe, nullptr);  // PIPE_NOWAIT: arm the instance for its first client.
  return WinHandle(pipe);
}

void ResetHandoffPipe(HANDLE pipe) {
  DisconnectNamedPipe(pipe);
  ConnectNamedPipe(pipe, nullptr);
}

WinHandle OpenHandoffPipe(DWORD server, DesktopPipe kind) {
  HANDLE raw = CreateFileW(HandoffPipeName(server, kind).c_str(),
      FILE_WRITE_DATA | FILE_READ_DATA | FILE_READ_ATTRIBUTES, 0, nullptr, OPEN_EXISTING,
      SECURITY_SQOS_PRESENT | SECURITY_ANONYMOUS,
      nullptr);
  WinHandle pipe(raw == INVALID_HANDLE_VALUE ? nullptr : raw);
  ULONG actual = 0;
  if (!pipe || !GetNamedPipeServerProcessId(raw, &actual) || actual != server) return {};
  return pipe;
}

bool WritePipeMessage(HANDLE pipe, const void* data, DWORD size) {
  DWORD written = 0;
  return WriteFile(pipe, data, size, &written, nullptr) && written == size;
}

std::wstring ExecutablePath() {
  std::wstring path(32768, L'\0');
  const DWORD n = GetModuleFileNameW(nullptr, path.data(), static_cast<DWORD>(path.size()));
  if (n == 0 || n >= path.size()) return {};
  path.resize(n);
  return path;
}

void CreateAndAttachConsole() {
  if (::AllocConsole()) {
    FILE *unused;
    if (freopen_s(&unused, "CONOUT$", "w", stdout)) {
      _dup2(_fileno(stdout), 1);
    }
    if (freopen_s(&unused, "CONOUT$", "w", stderr)) {
      _dup2(_fileno(stdout), 2);
    }
    std::ios::sync_with_stdio();
    FlutterDesktopResyncOutputStreams();
  }
}

std::vector<std::string> GetCommandLineArguments() {
  // Convert the UTF-16 command line arguments to UTF-8 for the Engine to use.
  int argc;
  wchar_t** argv = ::CommandLineToArgvW(::GetCommandLineW(), &argc);
  if (argv == nullptr) {
    return std::vector<std::string>();
  }

  std::vector<std::string> command_line_arguments;

  // Skip the first argument as it's the binary name.
  for (int i = 1; i < argc; i++) {
    command_line_arguments.push_back(Utf8FromUtf16(argv[i]));
  }

  ::LocalFree(argv);

  return command_line_arguments;
}

std::string Utf8FromUtf16(const wchar_t* utf16_string) {
  if (utf16_string == nullptr) {
    return std::string();
  }
  // First, find the length of the string with a safe upper bound (CWE-126).
  // UNICODE_STRING_MAX_CHARS (32767) is the maximum length of a UNICODE_STRING.
  int input_length = static_cast<int>(wcsnlen(utf16_string, UNICODE_STRING_MAX_CHARS));
  // Now use that bounded length to determine the required buffer size.
  // When an explicit length is passed, WideCharToMultiByte does not include
  // the null terminator in its returned size.
  int target_length = ::WideCharToMultiByte(
      CP_UTF8, WC_ERR_INVALID_CHARS, utf16_string,
      input_length, nullptr, 0, nullptr, nullptr);
  std::string utf8_string;
  if (target_length == 0 || static_cast<size_t>(target_length) > utf8_string.max_size()) {
    return utf8_string;
  }
  utf8_string.resize(target_length);
  int converted_length = ::WideCharToMultiByte(
      CP_UTF8, WC_ERR_INVALID_CHARS, utf16_string,
      input_length, utf8_string.data(), target_length, nullptr, nullptr);
  if (converted_length == 0) {
    return std::string();
  }
  return utf8_string;
}

std::wstring Utf16FromUtf8(const std::string& text) {
  if (text.empty() || text.size() > std::numeric_limits<int>::max()) return {};
  const int bytes = static_cast<int>(text.size());
  const int count =
      MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, text.data(), bytes, nullptr, 0);
  std::wstring wide(count, L'\0');
  if (count > 0) {
    MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, text.data(), bytes, wide.data(), count);
  }
  return wide;
}

std::vector<std::string> LaunchHandoffArguments(const std::vector<std::string>& args,
                                                bool resolve_relative, size_t limit) {
  std::vector<std::string> result;
  size_t bytes = 0;
  for (auto arg : args) {
    if (arg.empty() || arg.front() == '-' || arg.size() > limit ||
        arg.find_first_of("\r\n\0", 0, 3) != std::string::npos)
      continue;
    const auto wide = Utf16FromUtf8(arg);
    if (wide.empty()) continue;
    if (arg.rfind("file://", 0) == 0) {
      // Keep the encoded name for Dart's URI parser. Require a literal local
      // drive root here, before forwarding, and check again just before open.
      const size_t drive = wide.rfind(L"file:///", 0) == 0 ? 8 :
                           wide.rfind(L"file://localhost/", 0) == 0 ? 17 : 0;
      if (!drive || !LocalDrivePath(wide.substr(drive))) continue;
    } else if (arg.rfind("clash://", 0) != 0 && arg.rfind("netpilot://", 0) != 0) {
      // Reject network and device prefixes before resolving a relative name.
      // Some filesystem implementations reinterpret repeated separators as a
      // rooted path on the current drive, losing the original authority.
      const auto separator = [](wchar_t c) { return c == L'\\' || c == L'/'; };
      if (wide.size() >= 2 && separator(wide[0]) && separator(wide[1])) continue;
      std::filesystem::path path(wide);
      const auto extension = path.extension().wstring();
      if (arg.find("://") != std::string::npos ||
          (_wcsicmp(extension.c_str(), L".yaml") != 0 && _wcsicmp(extension.c_str(), L".yml") != 0))
        continue;
      if (!path.is_absolute()) {
        if (!resolve_relative) continue;
        const DWORD size = GetCurrentDirectoryW(0, nullptr);
        if (!size) continue;
        std::wstring cwd(size, L'\0');
        const DWORD length = GetCurrentDirectoryW(size, cwd.data());
        if (!length || length >= size) continue;
        cwd.resize(length);
        // absolute also handles a drive-relative argument such as D:profile.yml.
        std::error_code error;
        const auto full = std::filesystem::absolute(std::filesystem::path(cwd) / path, error);
        if (error || !full.is_absolute()) continue;
        path = full.lexically_normal();
        arg = Utf8FromUtf16(path.c_str());
        if (arg.empty()) continue;
      }
      if (!LocalDrivePath(path.native())) continue;
    }
    const size_t extra = arg.size() + (result.empty() ? 0 : 1);
    if (extra > limit - bytes) continue;
    bytes += extra;
    result.push_back(std::move(arg));
  }
  return result;
}
