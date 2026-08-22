import '../app_strings.dart';

/// Product-navigation copy. Runtime conclusions stay in their presenters.
extension ExperienceStrings on AppStrings {
  String get connectionWorkspace => isZh ? '连接' : 'Connect';
  String get accessWorkspace => isZh ? '访问' : 'Access';
  String get profilesWorkspace => isZh ? '配置' : 'Setup';
  String get currentProfile => isZh ? '当前配置' : 'Current profile';
  String get profileSources => isZh ? '配置源' : 'Sources';
  String get routingPreferences => isZh ? '选路' : 'Routing';
  String get connectionOverview => isZh ? '当前连接' : 'Your connection';
  String get connectionSetup => isZh ? '连接设置' : 'Connection setup';
  String get accessRecords => isZh ? '访问记录' : 'Access records';
  String get accessRecordsHint => isZh
      ? '查看目标、尝试过的路径与连接结果'
      : 'Targets, attempted paths and connection results';
  String get connectionDetails => isZh ? '连接详情' : 'Connection details';
  String get fallbackScope => isZh ? '选路范围' : 'Routing scope';
  String get operationInProgress => isZh ? '正在处理' : 'Working';
}
