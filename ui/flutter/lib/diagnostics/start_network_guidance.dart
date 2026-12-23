import '../app_strings.dart';
import 'connection_readiness.dart';

extension StartNetworkGuidance on StartNetworkIssue {
  String title(AppStrings t) => this == StartNetworkIssue.providers
      ? (t.isZh ? '配置资源未就绪' : 'Profile resources unavailable')
      : (t.isZh ? '等待网络超时' : 'Network timed out');

  String reason(AppStrings t) {
    if (t.isZh) {
      return switch (this) {
        StartNetworkIssue.providers => '上次未能加载规则集或节点列表。',
        StartNetworkIssue.unvalidated => 'Android 当时未能确认网络可用。',
        StartNetworkIssue.dns => '当时的网络没有提供可用的 DNS。',
        StartNetworkIssue.blocked => '当时的网络受到系统限制。',
        StartNetworkIssue.monitoring => '上次未能读取系统网络状态。',
        StartNetworkIssue.unavailable => '上次连接时没有可用网络。',
      };
    }
    return switch (this) {
      StartNetworkIssue.providers =>
        'NetPilot couldn’t load a rule set or proxy list.',
      StartNetworkIssue.unvalidated =>
        'Android could not confirm internet access.',
      StartNetworkIssue.dns => 'The network had no usable DNS server.',
      StartNetworkIssue.blocked => 'Android restricted access to that network.',
      StartNetworkIssue.monitoring =>
        'NetPilot could not read the network status.',
      StartNetworkIssue.unavailable =>
        'No network was ready when you tried to connect.',
    };
  }

  String nextStep(AppStrings t) => switch (this) {
        StartNetworkIssue.providers => t.isZh
            ? '检查资源地址和下载所用的节点，或换一份配置。'
            : 'Check the source and its download route, or try another profile.',
        StartNetworkIssue.monitoring => t.isZh
            ? '请重试。若仍无法连接，请查看系统诊断。'
            : 'Retry. If it still fails, open System diagnostics.',
        StartNetworkIssue.blocked => t.isZh
            ? '检查联网权限或切换网络后重试。'
            : 'Check network access or switch networks and retry.',
        _ => t.isZh
            ? '检查 Wi-Fi 或移动网络后重试。'
            : 'Check Wi-Fi or mobile data and retry.',
      };

  // The diagnostics page is already open. Do not point back to itself.
  String diagnosticStep(AppStrings t) => this == StartNetworkIssue.monitoring
      ? (t.isZh
          ? '请重试。仍无法连接时，可导出诊断日志。'
          : 'Retry. If it still fails, export diagnostics.')
      : nextStep(t);

  String help(AppStrings t, {bool stacked = false}) {
    final separator = stacked ? '\n' : (t.isZh ? '' : ' ');
    return '${reason(t)}$separator${nextStep(t)}';
  }
}
