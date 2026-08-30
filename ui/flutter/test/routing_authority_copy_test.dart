import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/app_strings.dart';

void main() {
  for (final language in AppLanguage.values) {
    test('routing guidance keeps original authority ${language.name}', () {
      final t = AppStrings(language);
      final explanation = t.helpRoutingPlan;
      expect(explanation,
          contains(language == AppLanguage.zh ? '原配置默认' : 'by default'));
      expect(
          explanation,
          contains(
              language == AppLanguage.zh ? '明确授权' : 'explicitly authorized'));
      expect(
          explanation,
          contains(
              language == AppLanguage.zh ? '独立授权' : 'separate permission'));
      expect(
          explanation,
          isNot(contains(language == AppLanguage.zh
              ? '所有普通规则'
              : 'New connections matching ordinary rules may adapt')));
      for (final text in [
        t.adaptiveRoutingInactiveBody,
        t.adaptiveRoutingLearningBody,
        t.routingInterventionSummary(true),
        t.routingInterventionPlanBody(true, true),
        t.routingInterventionPlanBody(true, false),
      ]) {
        expect(
            text.toLowerCase(),
            contains(
                language == AppLanguage.zh ? '明确授权' : 'explicitly authorized'),
            reason:
                'An enabled policy or candidate list must not imply a grant');
      }
      expect(t.routingInterventionSummary(false),
          contains(language == AppLanguage.zh ? '仅执行' : 'Only imported'));
    });

    test('presets and onboarding do not imply authorization ${language.name}',
        () {
      final t = AppStrings(language);
      for (final text in [
        t.helpStepChooseStrategy,
        t.helpStrategies,
        t.chooseStrategyHint,
        t.strategyChangeConfirm,
      ]) {
        expect(
            text,
            language == AppLanguage.zh
                ? anyOf(contains('权限'), contains('授权'))
                : contains('permission'),
            reason:
                'Strategy parameters must be distinct from rerouting consent');
        expect(text, isNot(contains('Advanced > Policy')));
        expect(text, isNot(contains('高级 > 策略')));
      }
      expect(
          t.helpStepStart,
          contains(language == AppLanguage.zh
              ? '在常用应用里试一次'
              : 'try using one of your apps'));
      expect(
          t.helpStepImport,
          contains(
              language == AppLanguage.zh ? 'HTTPS 订阅' : 'HTTPS subscription'));
      expect(t.noProfileBody, isNot(contains('Advanced')));
    });
  }
}
