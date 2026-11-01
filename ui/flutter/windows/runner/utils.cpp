#include "utils.h"

#include <flutter_windows.h>
#include <io.h>
#include <stdio.h>
#include <windows.h>
#include <shellapi.h>

#include <filesystem>
#include <iostream>
#include <limits>
#include <utility>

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
                                                bool resolve_relative) {
  std::vector<std::string> result;
  size_t bytes = 0;
  for (auto arg : args) {
    if (arg.empty() || arg.front() == '-' || arg.size() > kMaxLaunchHandoffBytes ||
        arg.find_first_of("\r\n\0", 0, 3) != std::string::npos)
      continue;
    const auto wide = Utf16FromUtf8(arg);
    if (wide.empty()) continue;
    if (arg.rfind("clash://", 0) != 0 && arg.rfind("netpilot://", 0) != 0 &&
        arg.rfind("file://", 0) != 0) {
      const std::filesystem::path path(wide);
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
        arg = Utf8FromUtf16(full.lexically_normal().c_str());
        if (arg.empty()) continue;
      }
    }
    const size_t extra = arg.size() + (result.empty() ? 0 : 1);
    if (extra > kMaxLaunchHandoffBytes - bytes) continue;
    bytes += extra;
    result.push_back(std::move(arg));
  }
  return result;
}
