#ifndef RUNNER_UTILS_H_
#define RUNNER_UTILS_H_

#include <windows.h>
#include <cstddef>
#include <memory>
#include <string>
#include <vector>

// Creates a console for the process, and redirects stdout and stderr to
// it for both the runner and the Flutter library.
void CreateAndAttachConsole();

// Takes a null-terminated wchar_t* encoded in UTF-16 and returns a std::string
// encoded in UTF-8. Returns an empty std::string on failure.
std::string Utf8FromUtf16(const wchar_t* utf16_string);
std::wstring Utf16FromUtf8(const std::string& text);
std::wstring ExecutablePath();

struct CloseWinHandle {
  void operator()(HANDLE handle) const { CloseHandle(handle); }
};
using WinHandle = std::unique_ptr<void, CloseWinHandle>;

WinHandle VerifiedHandoffProcess(DWORD pid);
enum class DesktopPipe { launch, elevation };
WinHandle CreateHandoffPipe(DesktopPipe kind);
void ResetHandoffPipe(HANDLE pipe);
WinHandle OpenHandoffPipe(DWORD server, DesktopPipe kind);
bool WritePipeMessage(HANDLE pipe, const void* data, DWORD size);

constexpr std::size_t kMaxLaunchHandoffBytes = 32 * 1024;
constexpr std::size_t kMaxDropBytes = 64 * 1024;
constexpr std::size_t kMaxDropFiles = 16;
// Only the launching process may resolve paths against its working directory.
std::vector<std::string> LaunchHandoffArguments(const std::vector<std::string>& args,
                                                bool resolve_relative, std::size_t limit = kMaxLaunchHandoffBytes);

// Gets the command line arguments passed in as a std::vector<std::string>,
// encoded in UTF-8. Returns an empty std::vector<std::string> on failure.
std::vector<std::string> GetCommandLineArguments();

#endif  // RUNNER_UTILS_H_
