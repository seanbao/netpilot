#include "flutter_window.h"

#include <flutter/method_result_functions.h>
#include <flutter/standard_method_codec.h>
#include <shobjidl.h>
#include <wrl/client.h>

#include <algorithm>
#include <filesystem>
#include <optional>
#include <string_view>
#include <utility>

#include "flutter/generated_plugin_registrant.h"
#include "utils.h"

namespace {
using flutter::EncodableMap;
using flutter::EncodableValue;
using Microsoft::WRL::ComPtr;

bool ReadTrayState(const EncodableValue* value, TrayState& state, bool& close_to_tray) {
  const auto* fields = std::get_if<EncodableMap>(value);
  if (!fields) return false;
  auto label = [&](const char* key, std::wstring& out) {
    const auto it = fields->find(EncodableValue(key));
    if (it == fields->end()) return false;
    const auto* text = std::get_if<std::string>(&it->second);
    if (!text) return false;
    out = Utf16FromUtf8(*text);
    return text->empty() || !out.empty();
  };
  auto flag = [&](const char* key, bool& out) {
    const auto it = fields->find(EncodableValue(key));
    if (it == fields->end()) return false;
    const auto* enabled = std::get_if<bool>(&it->second);
    if (!enabled) return false;
    out = *enabled;
    return true;
  };
  return label("statusLabel", state.status_label) && label("tooltip", state.tooltip) &&
         label("showLabel", state.show_label) &&
         label("toggleConnectionLabel", state.connection_label) &&
         flag("toggleConnectionEnabled", state.connection_enabled) &&
         label("systemProxyLabel", state.proxy_label) &&
         flag("systemProxyChecked", state.proxy_checked) &&
         flag("systemProxyEnabled", state.proxy_enabled) && label("quitLabel", state.quit_label) &&
         flag("closeToTrayEnabled", close_to_tray);
}

// IFileOpenDialog and IFileSaveDialog share all the operations needed here.
HRESULT ChooseFile(HWND owner, const std::string* suggested, std::string& path) {
  ComPtr<IFileDialog> dialog;
  HRESULT hr = CoCreateInstance(suggested ? CLSID_FileSaveDialog : CLSID_FileOpenDialog, nullptr,
                                CLSCTX_INPROC_SERVER, IID_PPV_ARGS(dialog.GetAddressOf()));
  if (FAILED(hr)) return hr;
  FILEOPENDIALOGOPTIONS options{};
  const COMDLG_FILTERSPEC filters[] = {{L"YAML files (*.yaml;*.yml)", L"*.yaml;*.yml"},
                                       {L"All files (*.*)", L"*.*"}};
  if (FAILED(hr = dialog->GetOptions(&options)) ||
      FAILED(hr = dialog->SetOptions(options | FOS_FORCEFILESYSTEM | FOS_NOCHANGEDIR)) ||
      FAILED(hr = dialog->SetTitle(L"NetPilot")) ||
      FAILED(hr = dialog->SetFileTypes(ARRAYSIZE(filters), filters)))
    return hr;
  if (suggested) {
    const std::filesystem::path save_path(Utf16FromUtf8(*suggested));
    if (!save_path.is_absolute() || save_path.filename().empty()) return E_INVALIDARG;
    if (FAILED(hr = dialog->SetFileName(save_path.filename().c_str()))) return hr;
    const auto ext = save_path.extension().wstring();
    if (_wcsicmp(ext.c_str(), L".yaml") && _wcsicmp(ext.c_str(), L".yml")) {
      dialog->SetFileTypeIndex(2);
    }
    ComPtr<IShellItem> folder;
    if (SUCCEEDED(SHCreateItemFromParsingName(save_path.parent_path().c_str(), nullptr,
                                              IID_PPV_ARGS(folder.GetAddressOf())))) {
      dialog->SetFolder(folder.Get());
    }
  }
  ComPtr<IShellItem> item;
  if (FAILED(hr = dialog->Show(owner)) || FAILED(hr = dialog->GetResult(item.GetAddressOf())))
    return hr;
  PWSTR name = nullptr;
  hr = item->GetDisplayName(SIGDN_FILESYSPATH, &name);
  if (SUCCEEDED(hr)) {
    path = Utf8FromUtf16(name);
    if (path.empty()) hr = E_FAIL;
  }
  CoTaskMemFree(name);
  return hr;
}
}  // namespace

FlutterWindow::FlutterWindow(const flutter::DartProject& project,
                             const std::vector<std::string>& args)
    : project_(project) {
  OnLaunchHandoff(LaunchHandoffArguments(args, true));
  start_minimized_ =
      pending_args_.empty() && std::find(args.begin(), args.end(), "--minimized") != args.end();
}

FlutterWindow::~FlutterWindow() {
  Destroy();  // Dispatch WM_DESTROY while the Flutter controller is still alive.
  if (channel_) channel_->SetMethodCallHandler(nullptr);
}

bool FlutterWindow::OnCreate() {
  if (!Win32Window::OnCreate()) {
    return false;
  }

  RECT frame = GetClientArea();

  // The size here must match the window dimensions to avoid unnecessary surface
  // creation / destruction in the startup path.
  flutter_controller_ = std::make_unique<flutter::FlutterViewController>(
      frame.right - frame.left, frame.bottom - frame.top, project_);
  // Ensure that basic setup of the controller was successful.
  if (!flutter_controller_->engine() || !flutter_controller_->view()) {
    return false;
  }
  RegisterPlugins(flutter_controller_->engine());
  channel_ = std::make_unique<flutter::MethodChannel<EncodableValue>>(
      flutter_controller_->engine()->messenger(), "netpilot/desktop-window",
      &flutter::StandardMethodCodec::GetInstance());
  channel_->SetMethodCallHandler([this](const auto& call, auto result) {
    if (!GetHandle()) {
      result->NotImplemented();
      return;
    }
    const auto& method = call.method_name();
    if (method == "updateTrayState") {
      TrayState state;
      bool close_to_tray = false;
      if (!ReadTrayState(call.arguments(), state, close_to_tray)) {
        result->Error("invalid_state", "Invalid tray state");
        return;
      }
      UpdateTrayState(std::move(state), close_to_tray);
      result->Success();
      dart_ready_ = true;
      if (std::exchange(pending_resume_, false)) OnPowerResume();
      if (!pending_args_.empty()) {
        pending_bytes_ = 0;
        OnLaunchHandoff(std::exchange(pending_args_, {}));
      }
    } else if (method == "showWindow") {
      Present();
      result->Success();
    } else if (method == "windowsLaunchPolicy") {
      const auto elevated = ProcessIsElevated();
      if (!elevated.has_value()) {
        result->Error("unknown_token", "Cannot verify the Windows process token");
        return;
      }
      const auto path = ProtectedDaemonPath(ExecutablePath());
      result->Success(EncodableValue(EncodableMap{
          {EncodableValue("isElevated"), EncodableValue(*elevated)},
          {EncodableValue("isTrustedInstallPath"), EncodableValue(!path.empty())},
          {EncodableValue("daemonPath"), EncodableValue(Utf8FromUtf16(path.c_str()))}}));
    } else if (method == "relaunchElevated") {
      const auto* resume = std::get_if<bool>(call.arguments());
      if (!resume || IsQuitting()) {
        result->Error("relaunch_unavailable", "Cannot restart this window");
        return;
      }
      const DWORD status = elevation_.Start(GetHandle(), *resume);
      if (status != ERROR_SUCCESS) elevation_.Finish(false);
      if (status == ERROR_CANCELLED || status == ERROR_SUCCESS) {
        result->Success(EncodableValue(status == ERROR_SUCCESS));
      } else if (status == ERROR_BAD_PATHNAME) {
        result->Error("protected_install_required", "Install NetPilot in Program Files");
      } else {
        result->Error("relaunch_failed", "The elevated NetPilot service is unavailable");
      }
    } else if (method == "finishElevation") {
      const auto* commit = std::get_if<bool>(call.arguments());
      if (!commit) {
        result->Error("invalid_handoff", "Expected a handoff decision");
        return;
      }
      if (!elevation_.Finish(*commit) && *commit) {
        result->Error("handoff_failed", "The elevated window is unavailable");
        return;
      }
      if (*commit) BeginQuit();
      result->Success();
    } else if (method == "quitApplication") {
      result->Success();
      RequestQuit();
    } else if (method == "pickFile" || method == "saveFile") {
      if (IsQuitting()) {
        result->Success(EncodableValue(""));
        return;
      }
      const auto* suggested = std::get_if<std::string>(call.arguments());
      if (method == "saveFile" && !suggested) {
        result->Error("invalid_path", "Expected a suggested save path");
        return;
      }
      std::string path;
      const HRESULT hr = ChooseFile(GetHandle(), method == "saveFile" ? suggested : nullptr, path);
      if (FAILED(hr) && hr != HRESULT_FROM_WIN32(ERROR_CANCELLED)) {
        result->Error("dialog_unavailable", "Could not open the file dialog");
      } else {
        result->Success(EncodableValue(path));
      }
    } else {
      result->NotImplemented();
    }
  });
  SetChildContent(flutter_controller_->view()->GetNativeWindow());

  flutter_controller_->engine()->SetNextFrameCallback([this]() { Show(start_minimized_); });

  // Flutter can complete the first frame before the "show window" callback is
  // registered. The following call ensures a frame is pending to ensure the
  // window is shown. It is a no-op if the first frame hasn't completed yet.
  flutter_controller_->ForceRedraw();

  return true;
}

void FlutterWindow::OnDestroy() {
  dart_ready_ = false;
  pending_resume_ = false;
  // A modal file dialog can dispatch WM_ENDSESSION inside a channel callback.
  // Keep the messenger and its handler alive until the outer run loop unwinds.
  Win32Window::OnDestroy();
}

void FlutterWindow::OnPowerResume() {
  if (channel_ && dart_ready_) {
    channel_->InvokeMethod("powerResume", nullptr);
  } else {
    pending_resume_ = true;
  }
}

bool FlutterWindow::OnTrayAction(const char* action) {
  if (!channel_ || !dart_ready_) return false;
  std::unique_ptr<flutter::MethodResult<EncodableValue>> result;
  if (IsQuitting() && std::string_view(action) == "quit") {
    action = "end_session";
    result = std::make_unique<flutter::MethodResultFunctions<EncodableValue>>(
        nullptr, [this](const auto&, const auto&, const auto*) { RequestQuit(); },
        [this]() { RequestQuit(); });
  }
  channel_->InvokeMethod("trayAction", std::make_unique<EncodableValue>(action), std::move(result));
  return true;
}

bool FlutterWindow::OnLaunchHandoff(std::vector<std::string> args) {
  if (args.empty() || IsQuitting()) return false;
  if (!dart_ready_) {
    if (pending_args_.size() + args.size() > kMaxDropFiles) return false;
    size_t bytes = pending_bytes_;
    for (const auto& arg : args) {
      const size_t extra = arg.size() + (bytes == 0 ? 0 : 1);
      if (extra > kMaxDropBytes - bytes) return false;
      bytes += extra;
    }
    pending_bytes_ = bytes;
    for (auto& arg : args) pending_args_.push_back(std::move(arg));
    return true;
  }
  flutter::EncodableList values;
  for (auto& arg : args) values.emplace_back(std::move(arg));
  channel_->InvokeMethod("launchHandoff", std::make_unique<EncodableValue>(std::move(values)));
  return true;
}

LRESULT
FlutterWindow::MessageHandler(HWND hwnd, UINT const message,
                              WPARAM const wparam,
                              LPARAM const lparam) noexcept {
  // Give Flutter, including plugins, an opportunity to handle window messages.
  if (flutter_controller_) {
    std::optional<LRESULT> result =
        flutter_controller_->HandleTopLevelWindowProc(hwnd, message, wparam,
                                                      lparam);
    if (result) {
      return *result;
    }
  }

  switch (message) {
    case WM_FONTCHANGE:
      if (flutter_controller_) flutter_controller_->engine()->ReloadSystemFonts();
      break;
  }

  return Win32Window::MessageHandler(hwnd, message, wparam, lparam);
}
