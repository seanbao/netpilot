#ifndef RUNNER_ELEVATION_H_
#define RUNNER_ELEVATION_H_

#include <functional>
#include <optional>

#include "utils.h"

std::optional<bool> ProcessIsElevated();
// Empty on any uncertainty about the image, its sibling or their ACLs.
std::wstring ProtectedDaemonPath(const std::wstring& gui);
// Returns the absolute engine path allowed for this token, or empty on refusal.
std::wstring CheckProtectedInstallBeforeAppDlls(const std::wstring& gui,
                                               std::optional<bool> elevated);
bool ClearDaemonOverride();

class ElevationLaunch {
 public:
  // ERROR_CANCELLED is a normal UAC cancellation.
  DWORD Start(HWND owner, bool resume);
  bool Finish(bool commit);

 private:
  WinHandle pipe_;
  WinHandle child_;
};

// Only the exact child launched by the verified parent can complete this exchange.
bool AwaitElevationCommit(DWORD parent, const std::wstring& daemon);
int RunElevationSuccessor(HANDLE instance_mutex, DWORD timeout,
                          const std::function<int()>& start_window);

#endif  // RUNNER_ELEVATION_H_
