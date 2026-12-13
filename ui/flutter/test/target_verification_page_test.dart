import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:ui' as ui;
import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:netpilot/activity/target_verification_page.dart';
import 'package:netpilot/activity/verification_path_picker.dart';
import 'package:netpilot/activity/verification_path_result.dart';
import 'package:netpilot/activity/target_evidence_page.dart';
import 'package:netpilot/activity/target_details_page.dart';
import 'package:netpilot/activity/target_operation_coordinator.dart';
import 'package:netpilot/activity/target_operation_pending_card.dart';
import 'package:netpilot/app/netpilot_theme.dart';
import 'package:netpilot/app_strings.dart';
import 'package:netpilot/design/connection_controls.dart';
import 'package:netpilot/design/experience_components.dart';
import 'package:netpilot/bridge/control_v1_target_verification.dart';
import 'package:netpilot/bridge/control_v1_errors.dart';
import 'package:netpilot/bridge/mock_control_v1_client.dart';
import 'package:netpilot/bridge/models.dart';
import 'package:netpilot/bridge/target_evidence_models.dart';
import 'package:netpilot/bridge/target_verification_models.dart';
import 'package:netpilot/bridge/temporary_target_route_models.dart';
import 'package:netpilot/bridge/target_operation_intent_models.dart';
import 'package:netpilot/bridge/gen/netpilot/v1/common.pb.dart' as common;
import 'package:netpilot/bridge/gen/netpilot/v1/control.pb.dart' as pb;
import 'support/control_v1_test_support.dart';
import 'support/target_evidence_fixtures.dart';
import 'support/product_test_fonts.dart';
import 'support/tunnel_status_fixtures.dart';

class PageStore extends TargetIntentFixtureStore {
  void Function()? afterCreate;
  int creates = 0, deletes = 0;
  bool failBeforeCreate = false, failDelete = false;
  @override
  Future<TargetOperationIntentSnapshotView> create(
      String revision, PendingTargetOperationView intent) async {
    creates++;
    if (failBeforeCreate) throw StateError('storage write unavailable');
    final out = await super.create(revision, intent);
    afterCreate?.call();
    return out;
  }

  @override
  Future<TargetOperationIntentSnapshotView> delete(
      TargetOperationIntentSnapshotView snapshot) async {
    deletes++;
    if (failDelete) throw StateError('storage delete unavailable');
    return super.delete(snapshot);
  }
}

class _UnusedComparisonRoutes extends Fake
    implements TemporaryTargetRouteClientPort {
  int reads = 0;
  @override
  Future<TemporaryTargetRoutesView> readTarget(
      String profileId, TargetIdentityView target) async {
    reads++;
    throw StateError('comparison observation unavailable');
  }
}

class PageHost {
  final store = PageStore();
  final calls = <pb.VerifyRuntimeTargetRequest>[];
  int now = 1735689600000, begins = 0, cancels = 0;
  bool current = true;
  String? contextFailure;
  bool nativeSourceOnly = false;
  int contextLifetimeMs = 60000;
  bool operationsDisposed = false, expireBeforeBegin = false;
  int clockReads = 0;
  String queryStatus = 'completed';
  String? tlsFailure;
  bool comparison = false;
  Completer<pb.VerifyRuntimeTargetResponse>? beginReply;
  pb.RuntimeTargetVerificationBegin? original;
  late final client = createClient();
  TargetVerificationClientPort createClient() =>
      ControlV1TargetVerificationClient(execute, nowMs: () {
        clockReads++;
        return expireBeforeBegin && clockReads >= 3 ? now + 16000 : now;
      });
  late final operations = TargetOperationCoordinator(
      store: store, clearClient: null, verificationClient: client);
  final authority = ChangeNotifier();
  ProfileView get profile => comparison
      ? ProfileView.fromJson({
          'id': 'profile-home',
          'source_name': 'Comparison fixture.yaml',
          'content_sha256': targetFixtureHash,
          'proxy_groups': [
            {
              'name': 'AUTO',
              'type': 'url-test',
              'proxies': ['DIRECT']
            }
          ],
        })
      : targetFixtureProfile('profile-home');
  pb.VerifyRuntimeTargetResponse result(String status,
      [pb.RuntimeTargetVerificationTicket? query]) {
    final command = original;
    return pb.VerifyRuntimeTargetResponse(
        ticket: query ?? command!.ticket,
        profileId: status == 'not_found' ? '' : command!.profileId,
        target: status == 'not_found' ? null : command!.target,
        fixedDestinationIp:
            status == 'not_found' ? '' : command!.fixedDestinationIp,
        disposition: status,
        originalAdapter: comparison ? 'AUTO' : 'DIRECT',
        planIdentitySha256: targetFixtureHash,
        comparisonIdentitySha256:
            comparison && status == 'completed' ? 'sha256:${'e' * 64}' : '',
        reasonCode: status == 'completed'
            ? 'checks_finished'
            : status == 'cancelled'
                ? 'canceled'
                : status == 'not_found'
                    ? 'receipt_unavailable'
                    : 'admitted',
        manualScope: 'manual_target_no_app_identity',
        startedUnixNs: Int64(1735689600000000000),
        endedUnixNs: status == 'completed' || status == 'cancelled'
            ? Int64(1735689600100000000)
            : Int64.ZERO,
        results: status == 'completed'
            ? [
                if (comparison)
                  pb.RuntimeTargetVerificationResult(
                      path: 'AUTO',
                      actualAdapter: 'AUTO',
                      target: command!.target,
                      contextValid: true,
                      layers: [
                        pb.RuntimeTargetVerificationLayer(
                            name: 'adapter',
                            outcome: 'failed',
                            failure: 'transport_failed')
                      ]),
                pb.RuntimeTargetVerificationResult(
                    path: 'DIRECT',
                    target: command!.target,
                    actualAdapter: 'DIRECT',
                    actualChain: ['DIRECT'],
                    contextValid: true,
                    elapsedMs: Int64(100),
                    layers: [
                      pb.RuntimeTargetVerificationLayer(
                          name: 'adapter', outcome: 'returned_connection'),
                      pb.RuntimeTargetVerificationLayer(
                          name: 'tls',
                          outcome: switch (tlsFailure) {
                            null => 'verified',
                            'timeout' => 'unknown',
                            _ => 'failed',
                          },
                          failure: tlsFailure)
                    ],
                    certificateSha256: tlsFailure == null ? 'f' * 64 : null)
              ]
            : []);
  }

  Future<pb.ExecuteResponse> execute(common.Operation op,
          pb.ExecuteRequest execute, pb.ExecuteResponse_Result resultType,
          {bool mutation = false,
          Duration? timeout,
          NetPilotMutationHandle? resumeHandle,
          ProfileContentLeaseView? profileContentLease,
          void Function(pb.ExecuteResponse)? validateMutationResult}) async =>
      pb.ExecuteResponse(
          verifyRuntimeTarget: await exchange(execute.verifyRuntimeTarget));

  Future<pb.VerifyRuntimeTargetResponse> exchange(
      pb.VerifyRuntimeTargetRequest request) async {
    calls.add(request.deepCopy());
    if (request.hasContext()) {
      final fixture = pb.ResponseEnvelope()
        ..mergeFromProto3Json(jsonDecode(File(
                '../../contracts/netpilot/v1/testdata/verify_runtime_target/context.response.json')
            .readAsStringSync()));
      final reply = fixture.execute.verifyRuntimeTarget;
      reply.context.validUntilUnixMs = Int64(now + contextLifetimeMs);
      if (nativeSourceOnly) {
        reply.reasonCode = 'native_source_observed';
        reply.context
          ..clearRouteSnapshotSha256()
          ..clearRouteSnapshotGeneration();
      }
      if (contextFailure case final reason?) {
        if (reason == 'exception') {
          throw StateError('test transport unavailable');
        }
        reply
          ..clearContext()
          ..disposition = 'unavailable'
          ..reasonCode = reason;
      }
      return reply;
    }
    if (request.hasBegin()) {
      expect(store.value.intent?.verificationCommand.facts, request.begin);
      original = request.begin.deepCopy();
      begins++;
      return beginReply == null ? result('running') : await beginReply!.future;
    }
    if (request.hasCancel()) {
      cancels++;
      return result('cancelled', request.cancel);
    }
    return result(queryStatus, request.query);
  }

  Future<void> pending() async {
    final request = pb.RequestEnvelope()
      ..mergeFromProto3Json(jsonDecode(File(
              '../../contracts/netpilot/v1/testdata/verify_runtime_target/begin.request.json')
          .readAsStringSync()));
    original = request.execute.verifyRuntimeTarget.begin;
    await operations.refresh();
    await operations.persistVerificationBeforeBegin(
        TargetVerificationCommandView(original!),
        profileDisplayName: 'Previous profile');
  }

  void dispose() {
    if (!operationsDisposed) operations.dispose();
    authority.dispose();
  }
}

class QUICPageHost extends PageHost {
  QUICPageHost() {
    now = DateTime.now().millisecondsSinceEpoch;
  }

  bool udpSupported = true;
  static const latency = 23;
  static final contentHash =
      sha256.convert(utf8.encode('HTTP/3 fixture')).toString();

  @override
  TargetVerificationClientPort createClient() => MockNetPilotControlV1Client(
        hostBinding: testControlV1HostBinding(),
        targetVerification: exchange,
      ).targetVerificationClient!;

  @override
  pb.VerifyRuntimeTargetResponse result(String status,
      [pb.RuntimeTargetVerificationTicket? query]) {
    final reply = super.result(status, query);
    final begin = original!;
    if (!begin.hasVerificationMode() || status == 'not_found') return reply;
    reply.verificationMode = begin.verificationMode;
    if (status != 'completed') return reply;
    final contract = begin.httpContract;
    final content = udpSupported && begin.hasHttpContract();
    final id = content
        ? sha256
            .convert(utf8.encode(jsonEncode({
              'Target': begin.target.toProto3Json(),
              'Method': 'GET',
              'Contract': {
                'id': '',
                'path': contract.path,
                'status_code': contract.statusCode,
                'body_sha256': contract.bodySha256,
                'body_limit': contract.bodyLimit,
              },
            })))
            .toString()
        : '';
    reply.results
      ..clear()
      ..add(pb.RuntimeTargetVerificationResult(
        path: 'DIRECT',
        actualAdapter: 'DIRECT',
        actualChain: udpSupported ? ['DIRECT'] : const [],
        target: begin.target,
        contextValid: true,
        elapsedMs: Int64(47),
        readBytes: udpSupported ? 3864 : 0,
        writtenBytes: udpSupported ? 2612 : 0,
        certificateSha256: udpSupported
            ? sha256.convert(utf8.encode('QUIC fixture certificate')).toString()
            : '',
        negotiatedAlpn: udpSupported ? 'h3' : null,
        quicHandshakeMs: udpSupported ? latency : null,
        httpContractId: id,
        httpStatus: content ? contract.statusCode : 0,
        bodyBytes: content ? 'HTTP/3 fixture'.length : 0,
        bodyComplete: content,
        bodySha256: content ? contract.bodySha256 : '',
        layers: [
          pb.RuntimeTargetVerificationLayer(
            name: 'adapter',
            outcome: udpSupported ? 'returned_packet_connection' : 'failed',
            failure: udpSupported ? '' : 'udp_unsupported',
          ),
          if (udpSupported)
            pb.RuntimeTargetVerificationLayer(
                name: 'quic_handshake', outcome: 'verified'),
          if (content)
            pb.RuntimeTargetVerificationLayer(
                name: 'http3', outcome: 'verified'),
        ],
      ));
    return reply;
  }
}

Future<void> enterHTTP3Contract(WidgetTester tester) async {
  final options = find.byKey(const Key('verification-settings'));
  await tester.ensureVisible(options);
  await tester.tap(find.text('检查选项'));
  await tester.pumpAndSettle();
  final verifyContent = find.text('同时验证已知 HTTP/3 内容');
  await tester.ensureVisible(verifyContent);
  await tester.tap(verifyContent);
  await tester.pumpAndSettle();
  await tester.enterText(
    find.byKey(const Key('verification-http-path')),
    '/verify',
  );
  await tester.enterText(
    find.byKey(const Key('verification-http-sha')),
    QUICPageHost.contentHash,
  );
  await tester.pumpAndSettle();
}

Widget controls(BuildContext context,
        {required bool localOperationInProgress, required bool compact}) =>
    SizedBox(
        height: 52,
        child: TextButton(
            key: const Key('verification-live-stop'),
            onPressed: () {},
            child: const Text('Stop VPN')));
Widget app(Widget child,
        {double scale = 1, AppLanguage language = AppLanguage.en}) =>
    AppStringsScope(
        language: language,
        onLanguageChanged: (_) {},
        child: MaterialApp(
            theme: NetPilotTheme.data(),
            builder: (context, child) => MediaQuery(
                data: MediaQuery.of(context)
                    .copyWith(textScaler: TextScaler.linear(scale)),
                child: RepaintBoundary(
                    key: const Key('verification-preview'), child: child!)),
            home: child));
Widget page(PageHost host,
        {TargetIdentityView? target, TargetVerificationCommandView? command}) =>
    TargetVerificationPage(
        client: host.client,
        profile: host.profile,
        targetOperations: host.operations,
        connectionControlsBuilder: controls,
        isCurrentOwner: () => host.current,
        authority: host.authority,
        initialTarget: target,
        initialCommand: command);
Future<void> fill(WidgetTester tester) async {
  await tester.enterText(
      find.byKey(const Key('verification-host')), 'example.com');
  await tester.testTextInput.receiveAction(TextInputAction.done);
  await tester.pumpAndSettle();
  await tester.ensureVisible(find.byKey(const Key('verification-start')));
  await tester.pumpAndSettle();
}

void main() {
  for (final sourceOnly in [true, false]) {
    testWidgets(
        'ordinary TLS check explains an unusable route snapshot '
        '(native source only: $sourceOnly)', (tester) async {
      final host = PageHost()
        ..nativeSourceOnly = sourceOnly
        ..contextLifetimeMs = sourceOnly ? 30000 : 14999;
      addTearDown(host.dispose);
      await host.operations.refresh();
      await tester.pumpWidget(app(
          TargetVerificationPage(
            client: host.client,
            profile: host.profile,
            targetOperations: host.operations,
            connectionControlsBuilder: controls,
            isCurrentOwner: () => host.current,
            nowMs: () => host.now,
            initialTarget: const TargetIdentityView(
              kind: 'domain',
              value: 'home.netpilot.test',
              port: 38381,
              protocol: 'tcp',
              family: 'any',
            ),
            initialOriginalPath: 'DIRECT',
          ),
          language: AppLanguage.zh));
      await tester.pumpAndSettle();
      expect(find.textContaining('目标端口需支持 TLS'), findsOneWidget);
      final options = find.text('检查选项');
      await tester.ensureVisible(options);
      await tester.tap(options);
      await tester.pumpAndSettle();
      final toggle = find.text('同时验证已知 HTTP 内容');
      for (final active in [true, false]) {
        await tester.ensureVisible(toggle);
        await tester.tap(toggle);
        await tester.pumpAndSettle();
        expect(tester.widget<SwitchListTile>(find.byType(SwitchListTile)).value,
            active);
      }
      final start = find.byKey(const Key('verification-start'));
      await tester.tap(start);
      await tester.pumpAndSettle();
      expect(host.calls.single.hasContext(), isTrue);
      expect(host.begins, 0);
      expect(host.store.creates, 0);
      expect(
          find
              .textContaining(sourceOnly ? '暂无可用于检查的选路信息' : '有效期不足 15 秒')
              .hitTestable(),
          findsOneWidget);
      expect(find.textContaining('请核对输入'), findsNothing);
      host
        ..nativeSourceOnly = false
        ..contextLifetimeMs = 60000;
      await tester.tap(start);
      await tester.pumpAndSettle();
      expect(host.begins, 1);
      expect(host.store.creates, 1);
      final sent = host.original!;
      expect(sent.target.value, 'home.netpilot.test');
      expect(sent.target.port, 38381);
      expect(sent.target.protocol, 'tcp');
      expect(sent.hasHttpContract(), isFalse);
      expect(sent.useRulePaths, isTrue);
      expect(sent.candidateTags, isEmpty);
      expect(sent.timeoutMs, 15000);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }

  for (final reason in ['rate_limited', 'exception']) {
    testWidgets(
        'check preparation failure scrolls into view without sending or losing the address $reason',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = const Size(360, 620);
      addTearDown(tester.view.reset);
      final host = PageHost()..contextFailure = reason;
      addTearDown(host.dispose);
      await host.operations.refresh();
      await tester
          .pumpWidget(app(page(host), scale: 1.3, language: AppLanguage.zh));
      await fill(tester);
      final start = find.byKey(const Key('verification-start'));
      await tester.tap(start);
      await tester.pumpAndSettle();
      final problem = find.byKey(Key(reason == 'exception'
          ? 'verification-error'
          : 'verification-context-reason'));
      expect(problem.hitTestable(), findsOneWidget);
      expect(start.hitTestable(), findsOneWidget);
      expect(host.begins, 0);
      expect(host.store.creates, 0);
      expect(
          tester
              .widget<TextFormField>(find.byKey(const Key('verification-host')))
              .controller!
              .text,
          'example.com');
      host.contextFailure = null;
      await tester.tap(start);
      await tester.pumpAndSettle();
      expect(host.begins, 1);
      expect(problem, findsNothing);
      expect(tester.takeException(), isNull);
    });
  }
  testWidgets('clearing a prefilled target returns focus to the empty input',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host, target: targetFixtureIdentity)));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('verification-clear-address')));
    await tester.pumpAndSettle();
    final input = find.descendant(
        of: find.byKey(const Key('verification-host')),
        matching: find.byType(EditableText));
    expect(tester.widget<EditableText>(input).focusNode.hasFocus, isTrue);
    expect(tester.widget<EditableText>(input).controller.text, isEmpty);
    expect(host.begins, 0);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'folding the verification screen preserves target and stage evidence',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(814, 898);
    addTearDown(tester.view.reset);
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host), language: AppLanguage.zh));
    await fill(tester);
    final overview = find.byKey(const Key('verification-overview'));
    final details = find.byKey(const Key('verification-details'));
    final start = find.byKey(const Key('verification-start'));
    final stop = find.byKey(const Key('verification-live-stop'));
    expect(
        tester.getRect(overview).right, lessThan(tester.getRect(details).left));
    expect(host.calls, isEmpty);
    tester.view.physicalSize = const Size(393, 873);
    await tester.pumpAndSettle();
    expect(
        tester.getRect(overview).bottom, lessThan(tester.getRect(details).top));
    expect(find.text('检查目标: example.com:443'), findsOneWidget);
    expect(start.hitTestable(), findsOneWidget);
    expect(stop.hitTestable(), findsOneWidget);
    expect(host.calls, isEmpty);
    await tester.tap(start);
    await tester.pumpAndSettle();
    await tester.pump(const Duration(seconds: 1));
    await tester.pumpAndSettle();
    expect(find.text('检查过程'), findsOneWidget);
    expect(find.text('已获取连接通道'), findsOneWidget);
    expect(find.text('本项通过'), findsOneWidget);
    tester.view.physicalSize = const Size(1140, 760);
    await tester.pumpAndSettle();
    expect(
        tester.getRect(overview).right, lessThan(tester.getRect(details).left));
    expect(find.text('检查过程').hitTestable(), findsOneWidget);
    expect(stop.hitTestable(), findsOneWidget);
    expect(host.begins, 1);
    expect(tester.takeException(), isNull);
  });

  testWidgets(
      'Start explains a disconnected profile and follows live changes without issuing a check',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    var status = TunnelStatusView.stopped();
    final changes = ValueNotifier(0);
    addTearDown(changes.dispose);
    await tester.pumpWidget(app(TargetVerificationPage(
      client: host.client,
      profile: host.profile,
      initialAddress: 'example.com',
      targetOperations: host.operations,
      connectionControlsBuilder: controls,
      isCurrentOwner: () => true,
      readTunnelStatus: () => status,
      authority: changes,
    )));
    final start = find.byKey(const Key('verification-start'));
    final hint = find.text('Connect this configuration before verifying it.');
    expect(hint, findsOneWidget);
    expect(tester.widget<FilledButton>(start).onPressed, isNull);
    status = tunnelStatusFixture(
        state: TunnelLifecycleStateView.running, profileId: 'other');
    changes.value++;
    await tester.pump();
    expect(tester.widget<FilledButton>(start).onPressed, isNull);
    status = tunnelStatusFixture(
        state: TunnelLifecycleStateView.running, profileId: host.profile.id);
    changes.value++;
    await tester.pump();
    expect(hint, findsNothing);
    expect(tester.widget<FilledButton>(start).onPressed, isNotNull);
    expect(host.calls, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  test('binary mock transports explicit QUIC and rejects ordinary UDP',
      () async {
    final host = QUICPageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    final context = await host.client.context(host.profile.id);
    expect(context.ready, isTrue);
    const target = TargetIdentityView(
      kind: 'domain',
      value: 'h3.example',
      port: 443,
      protocol: 'udp',
      family: 'any',
    );
    TargetVerificationCommandView prepare(TargetVerificationMode? mode) =>
        host.client.prepare(
          context: context,
          verificationId: 'verify:quic',
          target: target,
          candidateTags: const ['DIRECT'],
          verificationMode: mode,
        );
    expect(() => prepare(null), throwsFormatException);
    final command = prepare(TargetVerificationMode.quicHandshake);
    final receipt = await host.client.begin(command,
        persistBeforeBegin: (saved) => host.operations
            .persistVerificationBeforeBegin(saved,
                profileDisplayName: host.profile.sourceName));
    expect(receipt.disposition, 'running');
    expect(receipt.verificationMode, TargetVerificationMode.quicHandshake);
    final restored = TargetVerificationCommandView.restore(
        host.store.value.intent!.verificationCommand.encoded);
    expect(restored.facts, command.facts);
    final queried = await host.client.query(restored);
    expect(queried.results.single.quicHandshakeSucceeded, isTrue);
    expect(queried.results.single.http3Verified, isFalse);
    expect(host.calls.last.query, command.facts.ticket);
  });

  for (final language in AppLanguage.values) {
    testWidgets(
        'expanded verification labels the runtime owner epoch in ${language.name}',
        (tester) async {
      final host = PageHost();
      addTearDown(host.dispose);
      await host.pending();
      await tester.pumpWidget(app(
          page(host, command: host.operations.pending!.verificationCommand),
          language: language));
      await tester.pumpAndSettle();
      final details = find.byKey(const Key('verification-check-details'));
      await tester.ensureVisible(details);
      await tester.tap(find.descendant(
          of: details,
          matching: find
              .text(language == AppLanguage.zh ? '检查说明' : 'About this check')));
      await tester.pumpAndSettle();
      final fields = tester
          .widget<SelectableText>(find.descendant(
              of: details, matching: find.byType(SelectableText)))
          .data!;
      expect(
          fields.split('\n'),
          contains(
              "${language == AppLanguage.zh ? '运行归属代次' : 'Runtime owner epoch'}: ${host.original!.ticket.source.ownerEpoch}"));
    });
  }

  testWidgets('unavailable scoped choices show the reason beside reload',
      (tester) async {
    final host = PageHost();
    final comparison = _UnusedComparisonRoutes();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(TargetVerificationPage(
        client: host.client,
        profile: host.profile,
        targetOperations: host.operations,
        connectionControlsBuilder: controls,
        isCurrentOwner: () => host.current,
        initialTarget: targetFixtureIdentity,
        allowComparisonReview: true,
        temporaryClient: comparison,
        loadTemporaryAuthoritySource: () async =>
            throw StateError('no diagnostic source read is authorized'))));
    final compare = find.byKey(const Key('verification-compare-paths'));
    await tester.ensureVisible(compare);
    await tester.tap(compare);
    await tester.pumpAndSettle();
    final card = find.byKey(const Key('verification-scoped-path-picker'));
    final reason = find.byKey(const Key('verification-context-reason'));
    final reload = find.byKey(const Key('verification-reload-scoped'));
    expect(find.descendant(of: card, matching: reason), findsOneWidget);
    expect(find.descendant(of: card, matching: reload), findsOneWidget);
    expect(reason, findsOneWidget);
    await tester.ensureVisible(reason);
    await tester.pumpAndSettle();
    expect(reason.hitTestable(), findsOneWidget);
    expect(find.text('Verification is unavailable'), findsOneWidget);
    expect(comparison.reads, 0);
    expect(host.begins, 0);
    expect(host.calls, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
    await tester.pump();
  });

  testWidgets('comparing a recorded target isolates the ordinary GET draft',
      (tester) async {
    final host = PageHost();
    final comparison = _UnusedComparisonRoutes();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(TargetVerificationPage(
        client: host.client,
        profile: host.profile,
        targetOperations: host.operations,
        connectionControlsBuilder: controls,
        isCurrentOwner: () => host.current,
        initialTarget: targetFixtureIdentity,
        allowComparisonReview: true,
        temporaryClient: comparison,
        loadTemporaryAuthoritySource: () async =>
            throw StateError('no diagnostic source read is authorized'))));
    await tester.pumpAndSettle();
    final address = find.byKey(const Key('verification-host'));
    final ip = find.byKey(const Key('verification-fixed-address'));
    final path = find.byKey(const Key('verification-http-path'));
    final content = find.byType(SwitchListTile);
    Future<void> tap(Finder target) async {
      await tester.ensureVisible(target);
      await tester.tap(target);
      await tester.pumpAndSettle();
    }

    await tester.enterText(address, 'edited.example');
    await tester.pumpAndSettle();
    await tap(find.byKey(const Key('verification-settings')));
    await tester.enterText(ip, '8.8.8.8');
    await tap(content);
    await tester.enterText(path, '/ordinary');
    await tester.pumpAndSettle();
    await tap(find.byKey(const Key('verification-compare-paths')));
    expect(tester.widget<TextFormField>(address).controller!.text,
        targetFixtureIdentity.value);
    expect(tester.widget<SwitchListTile>(content).value, isFalse);
    expect(find.textContaining('8.8.8.8'), findsNothing);
    expect(path, findsNothing);
    await tap(content);
    expect(tester.widget<TextFormField>(path).controller!.text, isEmpty);
    await tester.enterText(path, '/comparison');
    await tap(find.byKey(const Key('verification-use-current-rules')));
    expect(tester.widget<TextFormField>(address).controller!.text,
        'edited.example');
    expect(tester.widget<TextFormField>(ip).controller!.text, '8.8.8.8');
    expect(tester.widget<TextFormField>(path).controller!.text, '/ordinary');
    expect(host.calls, isEmpty);
    expect(host.store.creates, 0);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('comparison-capable entry defaults to an ordinary rule check',
      (tester) async {
    final host = PageHost();
    final comparison = _UnusedComparisonRoutes();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(TargetVerificationPage(
        client: host.client,
        profile: host.profile,
        targetOperations: host.operations,
        connectionControlsBuilder: controls,
        isCurrentOwner: () => host.current,
        initialTarget: targetFixtureIdentity,
        allowComparisonReview: true,
        temporaryClient: comparison,
        loadTemporaryAuthoritySource: () async =>
            throw StateError('comparison authority unavailable'))));
    await tester.pumpAndSettle();
    expect(host.calls, isEmpty);
    expect(comparison.reads, 0);
    expect(find.byKey(const Key('verification-compare-paths')), findsOneWidget);
    expect(find.text('Use current routing rules'), findsOneWidget);
    expect(find.byKey(const Key('verification-choose-paths')), findsNothing);
    await tester.ensureVisible(find.byKey(const Key('verification-start')));
    await tester.tap(find.byKey(const Key('verification-start')));
    await tester.pump();
    expect(host.begins, 1);
    expect(host.original!.useRulePaths, isTrue);
    expect(TargetVerificationCommandView(host.original!).isScoped, isFalse);
    expect(host.original!.candidateTags, isEmpty);
    expect(host.original!.target.value, targetFixtureIdentity.value);
    expect(host.store.value.intent!.verificationCommand.facts, host.original);
    await tester.pump(const Duration(milliseconds: 900));
    await tester.pumpAndSettle();
    expect(find.text('Check complete'), findsOneWidget);
    expect(host.begins, 1);
    expect(comparison.reads, 0);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets('ordinary current-path summary cannot open global path choices',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host, target: targetFixtureIdentity)));
    await tester.pumpAndSettle();
    final summary = find.byKey(const Key('verification-current-path'));
    expect(tester.widget<ListTile>(summary).onTap, isNull);
    expect(find.byKey(const Key('verification-choose-paths')), findsNothing);
    expect(find.byKey(const Key('verification-path-list')), findsNothing);
    expect(find.byType(CheckboxListTile), findsNothing);
    expect(find.text('Use current routing rules'), findsOneWidget);
    expect(host.calls, isEmpty);
    expect(host.store.creates, 0);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets('a pasted URL checks only its endpoint after explicit Start',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host)));
    await tester.pumpAndSettle();
    final field = find.byKey(const Key('verification-host'));
    const address = 'https://EXAMPLE.TEST.:8443/report?view=saved#latest';
    await tester.enterText(field, address);
    await tester.pumpAndSettle();
    expect(find.text('Endpoint: example.test:8443'), findsOneWidget);
    expect(find.text('Port 8443 · Connection and certificate'), findsOneWidget);
    expect(host.calls, isEmpty);
    expect(host.store.creates, 0);

    final start = find.byKey(const Key('verification-start'));
    await tester.ensureVisible(start);
    await tester.tap(start);
    await tester.pumpAndSettle();
    final sent = host.original!;
    expect(host.begins, 1);
    expect(sent.target.value, 'example.test');
    expect(sent.target.port, 8443);
    expect(sent.useRulePaths, isTrue);
    expect(sent.hasHttpContract(), isFalse);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  setUpAll(loadProductTestFonts);
  testWidgets('path picker confirms its draft above a short keyboard',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(844, 390);
    addTearDown(tester.view.reset);
    final authority = ValueNotifier(true);
    addTearDown(authority.dispose);
    Set<String>? selected;
    await tester.pumpWidget(app(
      Scaffold(
        body: Builder(builder: (context) {
          return TextButton(
            onPressed: () async {
              selected = await Navigator.of(context).push<Set<String>>(
                MaterialPageRoute(
                    builder: (context) => VerificationPathPicker(
                          paths: const ['DIRECT', 'Office', 'Reserve'],
                          selected: const {'DIRECT'},
                          authority: authority,
                          canEdit: () => authority.value,
                          connectionControlsBuilder: controls,
                        )),
              );
            },
            child: const Text('Open path picker'),
          );
        }),
      ),
      scale: 2,
    ));
    await tester.tap(find.text('Open path picker'));
    await tester.pumpAndSettle();
    await tester.enterText(
        find.byKey(const Key('verification-path-search')), 'Office');
    await tester.pumpAndSettle();
    final office = find.byKey(const ValueKey('verification-path-Office'));
    final list = find.byKey(const Key('verification-path-list'));
    final scrollable =
        find.descendant(of: list, matching: find.byType(Scrollable)).first;
    await tester.scrollUntilVisible(office, 100, scrollable: scrollable);
    await tester.tap(office);
    await tester.pumpAndSettle();

    tester.view.viewInsets = const FakeViewPadding(bottom: 220);
    await tester.pumpAndSettle();
    final confirm = find.byKey(const Key('verification-paths-confirm'));
    final stop = find.byKey(const Key('verification-live-stop'));
    expect(stop.hitTestable(), findsOneWidget);
    expect(tester.getRect(stop).bottom, lessThanOrEqualTo(170));
    await tester.scrollUntilVisible(confirm, 80, scrollable: scrollable);
    expect(find.descendant(of: list, matching: confirm), findsOneWidget);
    await tester.tap(confirm);
    await tester.pumpAndSettle();
    expect(selected, {'DIRECT', 'Office'});
    expect(tester.takeException(), isNull);
  });
  for (final size in [
    const Size(360, 640),
    const Size(393, 873),
    const Size(844, 390),
    const Size(1070, 760),
    const Size(1280, 800),
  ]) {
    for (final scale in [1.0, 1.3, 2.0]) {
      testWidgets(
          'console keeps its dock and edits probe presets at $size $scale',
          (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = size;
        addTearDown(tester.view.reset);
        final golden = size.width == 1070 && scale == 1;
        if (golden) await precacheReliefBackground(tester);
        final host = PageHost();
        addTearDown(host.dispose);
        await host.operations.refresh();
        await tester.pumpWidget(app(
          TargetVerificationPage(
            client: host.client,
            profile: host.profile,
            targetOperations: host.operations,
            isCurrentOwner: () => host.current,
            authority: host.authority,
            initialAddress: 'mtalk.google.com:5228',
            connectionControlsBuilder: (context,
                    {required compact, required localOperationInProgress}) =>
                ConnectionControlBar(
              compact: compact,
              profile: host.profile,
              tunnelStatus: tunnelStatusFixture(
                state: TunnelLifecycleStateView.running,
                ingressActive: true,
                controlEndpointActive: true,
              ),
              busy: localOperationInProgress,
              stopInProgress: false,
              failureResolutionInProgress: false,
              onStartTunnel: () {},
              onRunSecondaryTunnelAction: () {},
            ),
          ),
          scale: scale,
          language: AppLanguage.zh,
        ));
        await tester.pumpAndSettle();
        final start = find.byKey(const Key('verification-start'));
        final stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
        final endpoint = find.byKey(const Key('verification-entered-endpoint'));
        expect(
            find.descendant(
                of: find.byType(ConnectionActionDock), matching: start),
            findsOneWidget);
        expect(start.hitTestable(), findsOneWidget);
        expect(stop.hitTestable(), findsOneWidget);
        expect(tester.widget<Text>(endpoint).textSpan!.toPlainText(),
            '检查目标: mtalk.google.com:5228');
        await previewCheckFlow(tester, 'prefill-${size.width.toInt()}-$scale');
        expect(find.text('GitHub · 443'), findsNothing);
        final settings = find.byKey(const Key('verification-settings'));
        await tester.ensureVisible(settings);
        await tester.tap(settings);
        await tester.pumpAndSettle();
        final privacy = find.text('使用系统信任证书，不携带 Cookie、登录凭据或原业务请求。');
        await tester.ensureVisible(privacy);
        await tester.pumpAndSettle();
        expect(privacy.hitTestable(), findsOneWidget);
        expect(
            find.ancestor(
                of: privacy, matching: find.byType(ExperienceInfoStrip)),
            findsOneWidget);
        if (golden) {
          await expectLater(find.byKey(const Key('verification-preview')),
              matchesGoldenFile('goldens/aerogrid_verification_console.png'));
        }
        final settingsTitle = find.text('检查选项');
        await tester.ensureVisible(settingsTitle);
        await tester.tap(settingsTitle);
        await tester.pumpAndSettle();
        final presets = find.byKey(const Key('verification-presets'));
        await tester.ensureVisible(presets);
        await tester.tap(presets);
        await tester.pumpAndSettle();
        for (final (label, address) in const [
          ('Cloudflare · 443', 'www.cloudflare.com'),
          ('GitHub · 443', 'github.com'),
          ('Baidu · 443', 'www.baidu.com'),
        ]) {
          final preset = find.text(label);
          await tester.ensureVisible(preset);
          await tester.tap(preset);
          await tester.pumpAndSettle();
          expect(tester.widget<Text>(endpoint).textSpan!.toPlainText(),
              '检查目标: $address:443');
        }
        expect(start.hitTestable(), findsOneWidget);
        expect(stop.hitTestable(), findsOneWidget);
        expect(host.calls, isEmpty);
        expect(host.store.creates, 0);
        expect(tester.takeException(), isNull);
      });
      testWidgets('QUIC and HTTP/3 checks fit at $size $scale', (tester) async {
        tester.view.devicePixelRatio = 1;
        tester.view.physicalSize = size;
        addTearDown(tester.view.reset);
        final host = QUICPageHost();
        addTearDown(host.dispose);
        await host.operations.refresh();
        await tester.pumpWidget(app(
          TargetVerificationPage(
            client: host.client,
            profile: host.profile,
            targetOperations: host.operations,
            isCurrentOwner: () => host.current,
            initialAddress: 'h3.example:443',
            connectionControlsBuilder: (context,
                    {required compact, required localOperationInProgress}) =>
                ConnectionControlBar(
              compact: compact,
              profile: host.profile,
              tunnelStatus: tunnelStatusFixture(
                state: TunnelLifecycleStateView.running,
                ingressActive: true,
                controlEndpointActive: true,
              ),
              busy: localOperationInProgress,
              stopInProgress: false,
              failureResolutionInProgress: false,
              onStartTunnel: () {},
              onRunSecondaryTunnelAction: () {},
            ),
          ),
          scale: scale,
          language: AppLanguage.zh,
        ));
        await tester.pumpAndSettle();
        final tcp = find.byKey(const Key('verification-protocol-tcp'));
        final quic = find.byKey(const Key('verification-protocol-quic'));
        expect(tester.widget<ChoiceChip>(tcp).selected, isTrue);
        await tester.ensureVisible(quic);
        await tester.tap(quic);
        await tester.pumpAndSettle();
        expect(tester.widget<ChoiceChip>(quic).selected, isTrue);
        await enterHTTP3Contract(tester);
        expect(host.calls, isEmpty);
        final start = find.byKey(const Key('verification-start'));
        final stop = find.bySemanticsIdentifier('netpilot.stop_tunnel');
        expect(start.hitTestable(), findsOneWidget);
        expect(stop.hitTestable(), findsOneWidget);
        await tester.tap(start);
        await tester.pumpAndSettle();
        await tester.pump(const Duration(seconds: 1));
        await tester.pumpAndSettle();
        final begin = host.original!;
        expect(host.begins, 1);
        expect(begin.target.protocol, 'udp');
        expect(begin.verificationMode, 'http3');
        expect(begin.useRulePaths, isTrue);
        expect(begin.httpContract.path, '/verify');
        expect(begin.httpContract.bodySha256, QUICPageHost.contentHash);
        final result = find.byType(VerificationPathResultCard);
        for (final label in [
          'QUIC 握手通过',
          'HTTP/3 内容已核验',
          'ALPN h3',
          'QUIC 握手耗时 23 ms',
        ]) {
          final fact = find.descendant(of: result, matching: find.text(label));
          expect(fact, findsOneWidget);
          await tester.ensureVisible(fact);
          expect(fact.hitTestable(), findsOneWidget);
        }
        final evidence = find.byKey(const Key('verification-evidence-DIRECT'));
        await tester.ensureVisible(evidence);
        await tester.tap(find.text('检查详情'));
        await tester.pumpAndSettle();
        expect(find.text('UDP 通道 · 已获取数据报通道'), findsOneWidget);
        expect(find.text('QUIC 握手 · 本项通过'), findsOneWidget);
        expect(find.text('HTTP/3 内容 · 本项通过'), findsOneWidget);
        expect(stop.hitTestable(), findsOneWidget);
        expect(tester.takeException(), isNull);
      });
    }
  }
  for (final (port, observedQuic) in [(53, null), (443, false)]) {
    testWidgets('non-QUIC UDP record cannot be checked on port $port',
        (tester) async {
      final host = QUICPageHost();
      addTearDown(host.dispose);
      await host.operations.refresh();
      await tester.pumpWidget(app(TargetVerificationPage(
        client: host.client,
        profile: host.profile,
        targetOperations: host.operations,
        isCurrentOwner: () => host.current,
        initialTarget: TargetIdentityView(
            kind: 'domain',
            value: 'udp.example',
            port: port,
            protocol: 'udp',
            family: 'any'),
        observedQuic: observedQuic,
        connectionControlsBuilder: controls,
      )));
      await tester.pumpAndSettle();
      final start = find.byKey(const Key('verification-start'));
      expect(tester.widget<FilledButton>(start).onPressed, isNull);
      expect(find.byType(ChoiceChip), findsNothing);
      expect(
          find.text(
              'This UDP record has no QUIC indication for an active check.'),
          findsOneWidget);
      expect(host.calls, isEmpty);
    });
  }
  for (final supported in [true, false]) {
    testWidgets('recorded QUIC stays UDP with adapter support $supported',
        (tester) async {
      final host = QUICPageHost()..udpSupported = supported;
      addTearDown(host.dispose);
      await host.operations.refresh();
      await tester.pumpWidget(app(
          TargetVerificationPage(
            client: host.client,
            profile: host.profile,
            targetOperations: host.operations,
            isCurrentOwner: () => host.current,
            initialTarget: const TargetIdentityView(
                kind: 'domain',
                value: 'h3.example',
                port: 8443,
                protocol: 'udp',
                family: 'ipv4'),
            observedQuic: true,
            connectionControlsBuilder: controls,
          ),
          language: AppLanguage.zh));
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('verification-protocol-tcp')), findsNothing);
      await tester.tap(find.byKey(const Key('verification-start')));
      await tester.pumpAndSettle();
      await tester.pump(const Duration(seconds: 1));
      await tester.pumpAndSettle();
      expect(host.original!.verificationMode, 'quic_handshake');
      expect(host.original!.target.protocol, 'udp');
      expect(host.original!.target.port, 8443);
      expect(host.original!.target.family, 'ipv4');
      expect(host.original!.hasHttpContract(), isFalse);
      final result = find.byType(VerificationPathResultCard);
      expect(
          find.descendant(
              of: result,
              matching: find.text(supported ? 'QUIC 握手通过' : '该出口不支持 UDP')),
          findsOneWidget);
      expect(find.text('ALPN h3'), supported ? findsOneWidget : findsNothing);
      expect(find.text('HTTP/3 内容已核验'), findsNothing);
    });
  }
  for (final changed in ['host', 'port', 'preset']) {
    testWidgets(
        'editing the recorded QUIC $changed unlocks the protocol and presets clear overrides',
        (tester) async {
      final host = QUICPageHost();
      addTearDown(host.dispose);
      await host.operations.refresh();
      await tester.pumpWidget(app(
          TargetVerificationPage(
            client: host.client,
            profile: host.profile,
            targetOperations: host.operations,
            isCurrentOwner: () => host.current,
            initialTarget: const TargetIdentityView(
                kind: 'domain',
                value: 'h3.example',
                port: 8443,
                protocol: 'udp',
                family: 'any'),
            observedQuic: true,
            initialFixedDestinationIP: '8.8.8.8',
            connectionControlsBuilder: controls,
          ),
          language: AppLanguage.zh));
      await tester.pumpAndSettle();
      final tcp = find.byKey(const Key('verification-protocol-tcp'));
      final quic = find.byKey(const Key('verification-protocol-quic'));
      expect(tcp, findsNothing);
      expect(quic, findsNothing);
      await enterHTTP3Contract(tester);
      expect(find.textContaining('ALPN h3）验证 HTTP/3，不回退到 TCP'), findsOneWidget);

      if (changed != 'preset') {
        final field = find.byKey(Key('verification-$changed'));
        await tester.ensureVisible(field);
        await tester.enterText(
            field, changed == 'host' ? 'other.example' : '9443');
        await tester.pumpAndSettle();
        expect(tester.widget<ChoiceChip>(quic).selected, isTrue);
        expect(tester.widget<ChoiceChip>(tcp).onSelected, isNotNull);
        expect(
            tester
                .widget<TextFormField>(
                    find.byKey(const Key('verification-fixed-address')))
                .controller!
                .text,
            isEmpty);
        expect(tester.widget<SwitchListTile>(find.byType(SwitchListTile)).value,
            isFalse);
        expect(find.byKey(const Key('verification-http-path')), findsNothing);
        expect(host.calls, isEmpty);
      }
      final presets = find.byKey(const Key('verification-presets'));
      await tester.ensureVisible(presets);
      await tester.tap(presets);
      await tester.pumpAndSettle();
      final preset = find.text('GitHub · 443');
      await tester.ensureVisible(preset);
      await tester.tap(preset);
      await tester.pumpAndSettle();
      expect(tester.widget<ChoiceChip>(tcp).selected, isTrue);
      expect(tester.widget<ChoiceChip>(quic).selected, isFalse);
      final fixed = find.byKey(const Key('verification-fixed-address'));
      expect(tester.widget<TextFormField>(fixed).controller!.text, isEmpty);
      final content = find.widgetWithText(SwitchListTile, '同时验证已知 HTTP 内容');
      expect(tester.widget<SwitchListTile>(content).value, isFalse);
      await tester.ensureVisible(content);
      await tester.tap(content);
      await tester.pumpAndSettle();
      for (final name in ['path', 'sha']) {
        expect(
            tester
                .widget<TextFormField>(
                    find.byKey(Key('verification-http-$name')))
                .controller!
                .text,
            isEmpty);
      }
      await tester.ensureVisible(content);
      await tester.tap(content);
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('verification-start')));
      await tester.pumpAndSettle();
      await tester.pump(const Duration(seconds: 1));
      await tester.pumpAndSettle();
      final begin = host.original!;
      expect(begin.target.value, 'github.com');
      expect(begin.target.port, 443);
      expect(begin.target.protocol, 'tcp');
      expect(begin.hasVerificationMode(), isFalse);
      expect(begin.fixedDestinationIp, isEmpty);
      expect(begin.hasHttpContract(), isFalse);
      expect(tester.takeException(), isNull);
    });
  }
  for (final (width, scale) in [(340.0, 1.25), (360.0, 1.3)]) {
    testWidgets('verification comparison deck fits at $width and ${scale}x',
        (tester) async {
      tester.view.devicePixelRatio = 1;
      tester.view.physicalSize = Size(width, 640);
      addTearDown(tester.view.reset);
      final host = PageHost()..comparison = true;
      addTearDown(host.dispose);
      await host.operations.refresh();
      await tester.pumpWidget(app(
          TargetVerificationPage(
            client: host.client,
            profile: host.profile,
            targetOperations: host.operations,
            isCurrentOwner: () => host.current,
            initialAddress: 'example.com:443',
            initialFixedDestinationIP: '8.8.8.8',
            connectionControlsBuilder: controls,
          ),
          scale: scale));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('verification-start')));
      await tester.pumpAndSettle();
      await tester.pump(const Duration(seconds: 1));
      await tester.pumpAndSettle();
      final deck = find.byKey(const Key('verification-spatial-deck'));
      final next = find.byKey(const Key('spatial-deck-next'));
      expect(deck, findsOneWidget);
      await tester.ensureVisible(next);
      await tester.pumpAndSettle();
      await tester.tap(next);
      await tester.pumpAndSettle();
      expect(
          find.byKey(const ValueKey(('route-face', 'DIRECT'))), findsOneWidget);
      expect(tester.takeException(), isNull);
    });
  }
  for (final incoming in [null, targetFixtureIdentity]) {
    testWidgets(
        'new check entry preserves requested target with saved pending operation $incoming',
        (tester) async {
      final host = PageHost()..queryStatus = 'not_found';
      addTearDown(host.dispose);
      await host.pending();
      final saved = host.operations.pending!.facts.deepCopy();
      final readsBefore = host.calls.length;
      await tester.pumpWidget(app(page(host, target: incoming)));
      await tester.pumpAndSettle();
      final field = tester
          .widget<TextFormField>(find.byKey(const Key('verification-host')));
      expect(field.controller!.text, incoming?.value ?? '');
      expect(find.text('Check access'), findsOneWidget);
      expect(find.byKey(const Key('verification-query')), findsNothing);
      expect(
          tester
              .widget<FilledButton>(find.byKey(const Key('verification-start')))
              .onPressed,
          isNull);
      expect(host.calls.length, readsBefore,
          reason:
              'A new check entry does not silently query a different saved request');
      expect(host.operations.pending!.facts, saved);
      expect(host.store.deletes, 0);
      expect(host.begins, 0);
      expect(find.text('Review the previous operation first'), findsOneWidget);
      expect(
          find.textContaining('before starting a new check'), findsOneWidget);
      await tester.ensureVisible(find.text('Review operation'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Review operation'));
      await tester.pumpAndSettle();
      final resume = find.byKey(const Key('pending-open-verification'));
      await tester.ensureVisible(resume);
      await tester.pumpAndSettle();
      await tester.tap(resume);
      await tester.pumpAndSettle();
      expect(find.text('Check results'), findsOneWidget);
      expect(host.calls.last.query, host.original!.ticket);
      expect(host.operations.pending!.facts, saved);
      expect(host.store.deletes, 0);
      expect(host.begins, 0);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  testWidgets('compact ordinary form keeps live Stop without global choices',
      (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host, target: targetFixtureIdentity)));
    await tester.pumpAndSettle();
    expect(find.byType(CheckboxListTile), findsNothing);
    expect(find.byKey(const Key('verification-start')).hitTestable(),
        findsOneWidget);
    expect(find.byKey(const Key('verification-live-stop')).hitTestable(),
        findsOneWidget);
    expect(find.byKey(const Key('verification-choose-paths')), findsNothing);
    expect(find.byKey(const Key('verification-path-DIRECT')), findsNothing);
    expect(find.text('Use current routing rules'), findsOneWidget);
    expect(host.calls, isEmpty);
    expect(host.store.creates, 0);
    await tester.pumpWidget(const SizedBox.shrink());
  });

  testWidgets(
      'editing and expanding options keep VPN controls above the keyboard',
      (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(360, 640);
    tester.view.viewInsets = const FakeViewPadding(bottom: 220);
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetViewInsets);
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host), scale: 2));
    await tester.pumpAndSettle();
    final start = find.byKey(const Key('verification-start'));
    final stop = find.byKey(const Key('verification-live-stop'));
    final address = find.byKey(const Key('verification-host'));
    await tester.ensureVisible(address);
    await tester.enterText(address, 'https://example.test:8443/dashboard');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    expect(
        tester.widget<TextFormField>(address).controller!.text, 'example.test');
    expect(start.hitTestable(), findsOneWidget);
    expect(stop.hitTestable(), findsOneWidget);
    expect(tester.getRect(stop).bottom, lessThanOrEqualTo(420));
    final startRect = tester.getRect(start);

    final options = find.byKey(const Key('verification-settings'));
    await tester.ensureVisible(options);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Check options'));
    await tester.pumpAndSettle();
    final port = find.byKey(const Key('verification-port'));
    expect(tester.widget<TextFormField>(port).controller!.text, '8443');
    expect(tester.getRect(start), startRect);

    tester.view.physicalSize = const Size(844, 390);
    await tester.pumpAndSettle();
    expect(stop.hitTestable(), findsOneWidget);
    expect(tester.getRect(stop).bottom, lessThanOrEqualTo(170));
    expect(
        tester
            .getSize(find.byKey(const Key('target-verification-scroll')))
            .height,
        greaterThan(0));
    expect(tester.widget<TextFormField>(port).controller!.text, '8443');
    expect(host.calls, isEmpty);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets('ordinary check refuses Start when its owner changes',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host)));
    await tester.pumpAndSettle();
    host.current = false;
    host.authority.notifyListeners();
    await tester.pumpAndSettle();
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('verification-start')))
            .onPressed,
        isNull);
    expect(find.textContaining('configuration or connection changed'),
        findsOneWidget);
    expect(find.byKey(const Key('verification-live-stop')).hitTestable(),
        findsOneWidget);
    expect(find.byKey(const Key('verification-choose-paths')), findsNothing);
    expect(host.calls, isEmpty);
    expect(host.store.creates, 0);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  for (final language in [AppLanguage.zh, AppLanguage.en]) {
    for (final scale in [1.0, 2.0]) {
      testWidgets(
          'ordinary check shows only the original path $language $scale',
          (tester) async {
        tester.view.physicalSize = const Size(393, 873);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);
        final host = PageHost();
        addTearDown(host.dispose);
        await host.operations.refresh();
        await tester.pumpWidget(app(
            TargetVerificationPage(
              client: host.client,
              profile: host.profile,
              targetOperations: host.operations,
              connectionControlsBuilder: (context,
                      {required localOperationInProgress, required compact}) =>
                  ConnectionControlBar(
                key: const Key('verification-live-stop'),
                profile: host.profile,
                tunnelStatus: tunnelStatusFixture(
                    state: TunnelLifecycleStateView.running),
                busy: localOperationInProgress,
                stopInProgress: false,
                failureResolutionInProgress: false,
                onStartTunnel: () {},
                onRunSecondaryTunnelAction: () {},
                compact: compact,
              ),
              isCurrentOwner: () => host.current,
              authority: host.authority,
              initialTarget: targetFixtureIdentity,
              initialOriginalPath: 'AUTO',
              initialFixedDestinationIP: '8.8.8.8',
              allowComparisonReview: true,
            ),
            language: language,
            scale: scale));
        await tester.pumpAndSettle();
        expect(host.begins, 0);
        await previewCheckFlow(tester, 'input-${language.name}-$scale');
        expect(
            find.byKey(const Key('verification-choose-paths')), findsNothing);
        final start = find.byKey(const Key('verification-start'));
        await tester.ensureVisible(start);
        await tester.pumpAndSettle();
        await previewCheckFlow(tester, 'input-action-${language.name}-$scale');
        await tester.tap(start);
        await tester.pumpAndSettle();
        final resultScroll = tester.state<ScrollableState>(find
            .descendant(
                of: find.byKey(const Key('target-verification-scroll')),
                matching: find.byType(Scrollable))
            .first);
        expect(resultScroll.position.pixels, 0,
            reason:
                'The result starts with its target and status, not the form scroll position');
        await previewCheckFlow(tester, 'result-top-${language.name}-$scale');
        await tester.pump(const Duration(seconds: 1));
        await tester.pumpAndSettle();
        expect(host.begins, 1);
        expect(host.original!.useRulePaths, isTrue);
        expect(host.original!.candidateTags, isEmpty);
        expect(find.byType(VerificationPathResultCard), findsOneWidget);
        final results = find.byType(VerificationPathResultCard);
        await tester.ensureVisible(results.first);
        await tester.pumpAndSettle();
        await previewCheckFlow(tester, 'results-${language.name}-$scale');
        final review = find.byKey(const Key('verification-review-repair'));
        expect(review, findsNothing,
            reason: 'An ordinary check provides no cross-path comparison');
        await tester.ensureVisible(find.byKey(const Key('verification-query')));
        await tester.pumpAndSettle();
        expect(find.byKey(const Key('verification-query')).hitTestable(),
            findsOneWidget);
        expect(find.byKey(const Key('verification-live-stop')).hitTestable(),
            findsOneWidget);
        await previewCheckFlow(tester, 'next-step-${language.name}-$scale');
        final previousOffset = resultScroll.position.pixels;
        await tester.tap(find.byKey(const Key('verification-query')));
        await tester.pumpAndSettle();
        expect(resultScroll.position.pixels, previousOffset,
            reason: 'Reading the same results does not move the page');
        expect(host.begins, 1,
            reason: 'Reload reads the original check without running another');
        expect(host.calls.last.hasQuery(), isTrue);
        expect(tester.takeException(), isNull);
        await tester.pumpWidget(const SizedBox.shrink());
      });
    }
  }

  testWidgets(
      'review repair settles only the exact completed verification intent',
      (tester) async {
    final host = PageHost()..comparison = true;
    addTearDown(host.dispose);
    final begin = pb.RequestEnvelope()
      ..mergeFromProto3Json(jsonDecode(File(
              '../../contracts/netpilot/v1/testdata/verify_runtime_target/begin.request.json')
          .readAsStringSync()));
    host.original = begin.execute.verifyRuntimeTarget.begin
      ..fixedDestinationIp = '8.8.8.8'
      ..candidateTags.add('AUTO');
    final command = TargetVerificationCommandView(host.original!);
    await host.operations.refresh();
    await host.operations.persistVerificationBeforeBegin(command,
        profileDisplayName: 'Comparison fixture');
    TargetVerificationReceiptView? reviewed;
    await tester.pumpWidget(app(Builder(
        builder: (context) => Scaffold(
            body: TextButton(
                onPressed: () async {
                  reviewed = await Navigator.of(context)
                      .push<TargetVerificationReceiptView>(MaterialPageRoute(
                          builder: (_) => TargetVerificationPage(
                              client: host.client,
                              profile: host.profile,
                              targetOperations: host.operations,
                              connectionControlsBuilder: controls,
                              isCurrentOwner: () => host.current,
                              authority: host.authority,
                              initialTarget: command.target,
                              initialCommand: command,
                              initialFixedDestinationIP: '8.8.8.8',
                              allowComparisonReview: true)));
                },
                child: const Text('Open comparison'))))));
    await tester.tap(find.text('Open comparison'));
    await tester.pumpAndSettle();
    final button = find.byKey(const Key('verification-review-repair'));
    await tester.ensureVisible(button);
    await tester.pumpAndSettle();
    await tester.tap(button);
    await tester.pumpAndSettle();
    expect(reviewed?.facts.comparisonIdentitySha256, 'sha256:${'e' * 64}');
    expect(host.store.deletes, 1);
    expect(host.operations.canCreate, isTrue);
    expect(host.begins, 0);
    expect(host.cancels, 0);
    expect(host.calls.every((call) => call.hasQuery()), isTrue);
  });
  for (final invalidOption in ['port', 'address', 'http', 'encoded path']) {
    testWidgets('folded invalid $invalidOption is revealed before any request',
        (tester) async {
      final host = PageHost();
      addTearDown(host.dispose);
      await host.operations.refresh();
      await tester.pumpWidget(app(page(host)));
      await fill(tester);
      final options = find.text('Check options');
      await tester.ensureVisible(options);
      await tester.pumpAndSettle();
      await tester.tap(options);
      await tester.pumpAndSettle();
      if (invalidOption == 'http' || invalidOption == 'encoded path') {
        final toggle = find.text('Also verify known HTTP content');
        await tester.ensureVisible(toggle);
        await tester.pumpAndSettle();
        await tester.tap(toggle);
        if (invalidOption == 'encoded path') {
          await tester.pumpAndSettle();
          await tester.enterText(
              find.byKey(const Key('verification-http-path')), '/verify%2Fok');
          await tester.enterText(
              find.byKey(const Key('verification-http-sha')), 'a' * 64);
          await tester.testTextInput.receiveAction(TextInputAction.done);
        }
      } else {
        final field = find.byKey(Key(invalidOption == 'port'
            ? 'verification-port'
            : 'verification-fixed-address'));
        await tester.ensureVisible(field);
        await tester.pumpAndSettle();
        await tester.enterText(
            field, invalidOption == 'port' ? '65536' : 'bad IP');
        await tester.testTextInput.receiveAction(TextInputAction.done);
      }
      await tester.pumpAndSettle();
      await tester.ensureVisible(options);
      await tester.pumpAndSettle();
      await tester.tap(options);
      await tester.pumpAndSettle();
      expect(find.byKey(const Key('verification-port')), findsNothing);
      final start = find.byKey(const Key('verification-start'));
      await tester.ensureVisible(start);
      await tester.pumpAndSettle();
      await tester.tap(start);
      await tester.pumpAndSettle();
      expect(host.calls, isEmpty);
      expect(host.store.creates, 0);
      expect(host.operations.pending, isNull);
      expect(find.byKey(const Key('verification-port')), findsOneWidget);
      final invalidField = find.byKey(Key(switch (invalidOption) {
        'port' => 'verification-port',
        'address' => 'verification-fixed-address',
        _ => 'verification-http-path',
      }));
      expect(invalidField.hitTestable(), findsOneWidget,
          reason: 'The first invalid field is visible after reopening options');
      if (invalidOption == 'encoded path') {
        expect(find.textContaining('percent encoding'), findsOneWidget);
      }
      expect(find.byKey(const Key('verification-live-stop')).hitTestable(),
          findsOneWidget);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  testWidgets('reserved fixed IP is rejected before saving or sending a check',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host, target: targetFixtureIdentity)));
    final options = find.text('Check options');
    await tester.ensureVisible(options);
    await tester.tap(options);
    await tester.pumpAndSettle();
    final field = find.byKey(const Key('verification-fixed-address'));
    final start = find.byKey(const Key('verification-start'));
    for (final ip in ['192.168.1.2', '198.18.0.5', '2001:db8::2']) {
      await tester.enterText(field, ip);
      await tester.testTextInput.receiveAction(TextInputAction.done);
      await tester.pumpAndSettle();
      await tester.tap(start);
      await tester.pumpAndSettle();
      expect(find.textContaining('Use a public IP or leave blank'),
          findsOneWidget);
      expect(host.calls, isEmpty);
      expect(host.store.creates, 0);
    }
    await tester.enterText(field, '2606:4700:4700::1111');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    await tester.tap(start);
    await tester.pumpAndSettle();
    expect(host.original!.fixedDestinationIp, '2606:4700:4700::1111');
    expect(host.begins, 1);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets('folded HTTP hash error scrolls into view at 2x', (tester) async {
    tester.view.physicalSize = const Size(393, 873);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host), scale: 2));
    await fill(tester);
    final options = find.text('Check options');
    await tester.ensureVisible(options);
    await tester.pumpAndSettle();
    expect(options.hitTestable(), findsOneWidget);
    await tester.tap(options);
    await tester.pumpAndSettle();
    final toggle = find.text('Also verify known HTTP content');
    await tester.ensureVisible(toggle);
    await tester.pumpAndSettle();
    await tester.tap(toggle);
    await tester.pumpAndSettle();
    final path = find.byKey(const Key('verification-http-path'));
    await tester.ensureVisible(path);
    await tester.pumpAndSettle();
    await tester.enterText(path, '/health');
    await tester.testTextInput.receiveAction(TextInputAction.done);
    await tester.pumpAndSettle();
    await tester.ensureVisible(options);
    await tester.pumpAndSettle();
    expect(options.hitTestable(), findsOneWidget);
    await tester.tap(options);
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('verification-http-sha')), findsNothing,
        reason: 'Known content options are folded before validating');
    final start = find.byKey(const Key('verification-start'));
    await tester.ensureVisible(start);
    await tester.pumpAndSettle();
    await tester.tap(start);
    await tester.pumpAndSettle();
    expect(host.calls, isEmpty);
    expect(host.store.creates, 0);
    expect(find.byKey(const Key('verification-http-sha')).hitTestable(),
        findsOneWidget);
    expect(find.byKey(const Key('verification-live-stop')).hitTestable(),
        findsOneWidget);
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets('manual edits only preserve fixed IP for the same endpoint',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(TargetVerificationPage(
        client: host.client,
        profile: host.profile,
        targetOperations: host.operations,
        connectionControlsBuilder: controls,
        isCurrentOwner: () => host.current,
        initialAddress: 'source.example:443',
        initialFixedDestinationIP: '8.8.8.8')));
    await tester.pumpAndSettle();
    final address = find.byKey(const Key('verification-host'));
    await tester.enterText(address, 'https://SOURCE.example/path');
    await tester.pumpAndSettle();
    expect(find.textContaining('Fixed address: 8.8.8.8'), findsOneWidget);
    await tester.enterText(address, 'other.example');
    await tester.pumpAndSettle();
    expect(find.textContaining('Fixed address: 8.8.8.8'), findsNothing);
    expect(host.calls, isEmpty);
    expect(host.store.creates, 0);
    await tester.tap(find.byKey(const Key('verification-start')));
    await tester.pumpAndSettle();
    expect(host.begins, 1);
    expect(host.original!.target.value, 'other.example');
    expect(host.original!.fixedDestinationIp, isEmpty);
    expect(host.original!.hasHttpContract(), isFalse);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets('folded options show and preserve a recorded nondefault port',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(TargetVerificationPage(
        client: host.client,
        profile: host.profile,
        targetOperations: host.operations,
        connectionControlsBuilder: controls,
        isCurrentOwner: () => host.current,
        initialTarget: const TargetIdentityView(
            kind: 'domain',
            value: 'example.com',
            port: 8443,
            protocol: 'tcp',
            family: 'any'),
        initialOriginalPath: 'DIRECT',
        initialFixedDestinationIP: '8.8.8.8')));
    await tester.pumpAndSettle();
    expect(
        find.text(
            'Port 8443 · Connection and certificate\nFixed address: 8.8.8.8'),
        findsOneWidget);
    expect(find.byKey(const Key('verification-port')), findsNothing);
    final start = find.byKey(const Key('verification-start'));
    await tester.ensureVisible(start);
    await tester.tap(start);
    await tester.pumpAndSettle();
    expect(host.begins, 1);
    expect(host.original!.target.port, 8443);
    expect(host.original!.fixedDestinationIp, '8.8.8.8');
    expect(host.original!.candidateTags, isEmpty);
    expect(host.original!.useRulePaths, isTrue);
    expect(host.original!.hasHttpContract(), isFalse);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'fixed address is reviewed, persisted and shown with original domain',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host), language: AppLanguage.zh));
    await tester.enterText(
        find.byKey(const Key('verification-host')), 'example.com');
    await tester.ensureVisible(find.text('检查选项'));
    await tester.tap(find.text('检查选项'));
    await tester.pumpAndSettle();
    await tester
        .ensureVisible(find.byKey(const Key('verification-fixed-address')));
    await tester.enterText(
        find.byKey(const Key('verification-fixed-address')), '8.8.8.8');
    await fill(tester);
    await tester.tap(find.byKey(const Key('verification-start')));
    await tester.pumpAndSettle();
    expect(host.begins, 1);
    expect(host.original!.fixedDestinationIp, '8.8.8.8');
    expect(
        host.operations.pending!.verificationCommand.facts.fixedDestinationIp,
        '8.8.8.8');
    expect(find.text('固定地址：8.8.8.8'), findsOneWidget);
    expect(find.text('固定目标：8.8.8.8；证书身份：example.com'), findsNothing);
    final details = find.byKey(const Key('verification-check-details'));
    await tester.ensureVisible(details);
    await tester.tap(find.descendant(of: details, matching: find.text('检查说明')));
    await tester.pumpAndSettle();
    expect(find.text('固定目标：8.8.8.8；证书身份：example.com'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
  testWidgets(
      'manual check persists before Begin and displays separate adapter and TLS evidence',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host)));
    await fill(tester);
    await tester.tap(find.byKey(const Key('verification-start')));
    await tester.pumpAndSettle();
    expect(host.begins, 1);
    expect(host.store.creates, 1);
    expect(host.original!.hasHttpContract(), isFalse);
    expect(find.byKey(const Key('verification-live-stop')).hitTestable(),
        findsOneWidget);
    await tester.pump(const Duration(milliseconds: 900));
    await tester.pumpAndSettle();
    expect(find.text('Check complete'), findsOneWidget);
    expect(find.text('Certificate identity verified'), findsOneWidget);
    expect(find.textContaining('Connection object returned'), findsNothing);
    final details = find.byKey(const ValueKey('verification-evidence-DIRECT'));
    await tester.ensureVisible(details);
    await tester.tap(
        find.descendant(of: details, matching: find.text('Check details')));
    await tester.pumpAndSettle();
    expect(find.textContaining('Connection object returned'), findsOneWidget);
    expect(
        find.textContaining(
            'TLS handshake and certificate · This check passed'),
        findsOneWidget);
    expect(host.begins, 1);
    expect(host.operations.verificationReceipt!.terminal, isTrue);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  for (final (reason, title, tip) in const [
    ('certificate_invalid', '证书检查失败', '请核对目标地址和证书有效性。'),
    ('transport_failed', 'TLS 握手未完成', '请确认端口 80 支持 TLS，或回到原应用重试。'),
    ('timeout', 'TLS 握手超时', '尚未确认能否访问。请稍后重试。'),
  ]) {
    testWidgets('TCP 80 accurately explains TLS $reason without a retry',
        (tester) async {
      final host = PageHost()..tlsFailure = reason;
      addTearDown(host.dispose);
      await host.operations.refresh();
      await tester.pumpWidget(app(page(host), language: AppLanguage.zh));
      await tester.enterText(
          find.byKey(const Key('verification-host')), 'http://example.com/');
      await tester.testTextInput.receiveAction(TextInputAction.done);
      await tester.pumpAndSettle();
      final start = find.byKey(const Key('verification-start'));
      await tester.ensureVisible(start);
      await tester.tap(start);
      await tester.pumpAndSettle();
      await tester.pump(const Duration(milliseconds: 900));
      await tester.pumpAndSettle();
      final summary = find.byKey(const Key('verification-next-step'));
      expect(find.descendant(of: summary, matching: find.text(title)),
          findsOneWidget);
      expect(find.text(tip), findsOneWidget);
      if (reason != 'certificate_invalid') {
        expect(find.text('证书检查失败'), findsNothing);
      }
      if (reason == 'timeout') expect(find.text('超时，待确认'), findsOneWidget);
      expect(host.begins, 1);
      expect(host.original!.target.port, 80);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  testWidgets(
      'expired local preparation with an empty slot can be edited without a nonexistent dismissal',
      (tester) async {
    final host = PageHost()..expireBeforeBegin = true;
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host)));
    await fill(tester);
    await tester.tap(find.byKey(const Key('verification-start')));
    await tester.pumpAndSettle();
    expect(host.begins, 0);
    expect(host.store.creates, 0);
    expect(host.operations.pending, isNull);
    expect(find.text('Check was not sent'), findsOneWidget);
    await tester
        .ensureVisible(find.byKey(const Key('verification-review-again')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('verification-review-again')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('verification-host')), findsOneWidget);
    expect(find.byKey(const Key('pending-target-dismiss')), findsNothing);
    expect(host.begins, 0);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'uncertain storage never claims the request is saved and reload restores local editing',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    host.store.failBeforeCreate = true;
    await tester.pumpWidget(app(page(host)));
    await fill(tester);
    await tester.tap(find.byKey(const Key('verification-start')));
    await tester.pumpAndSettle();
    expect(host.begins, 0);
    expect(host.operations.pending, isNull);
    expect(host.operations.storageError, isNotNull);
    expect(
        find.textContaining('recovery storage is unconfirmed'), findsOneWidget);
    expect(
        find.textContaining('The saved request can be queried'), findsNothing);
    expect(find.byKey(const Key('verification-review-again')), findsNothing);
    host.store.failBeforeCreate = false;
    await host.operations.refresh();
    await tester.pumpAndSettle();
    await tester
        .ensureVisible(find.byKey(const Key('verification-review-again')));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('verification-review-again')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('verification-host')), findsOneWidget);
    expect(host.begins, 0);
    expect(host.cancels, 0);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'activity manual entry and recent target details open verification without starting a request',
      (tester) async {
    final host = PageHost();
    final evidence = TargetEvidenceFixtureClient()
      ..profile = targetFixtureProfile('profile-home');
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(Scaffold(
        body: TargetEvidencePage(
      client: evidence,
      profile: host.profile,
      onOpenDiagnostics: () {},
      onOpenConfiguration: () {},
      connectionControlsBuilder: controls,
      targetOperations: host.operations,
      verificationClient: host.client,
    ))));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('target-open-verification')));
    await tester.pumpAndSettle();
    expect(find.byType(TargetVerificationPage), findsOneWidget);
    expect(host.calls, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
    await tester.pumpWidget(app(TargetDetailsPage(
      client: evidence,
      profile: host.profile,
      target: targetFixtureIdentity,
      connectionControlsBuilder: controls,
      onOpenDiagnostics: () {},
      onChanged: (_) {},
      isCurrentOwner: () => true,
      targetOperations: host.operations,
      verificationClient: host.client,
    )));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('target-details-verify')));
    await tester.pumpAndSettle();
    expect(find.byType(TargetVerificationPage), findsOneWidget);
    expect(
        tester
            .widget<TextFormField>(find.byKey(const Key('verification-host')))
            .controller!
            .text,
        targetFixtureIdentity.value);
    expect(host.calls, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'owner change after durable write prevents invocation and enables exact not-sent dismissal',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    host.store.afterCreate = () {
      host.current = false;
      host.authority.notifyListeners();
    };
    await tester.pumpWidget(app(page(host)));
    await fill(tester);
    await tester.tap(find.byKey(const Key('verification-start')));
    await tester.pumpAndSettle();
    expect(host.begins, 0);
    expect(host.store.creates, 1);
    expect(host.operations.locallyUnsent, isTrue);
    expect(host.operations.canDismiss, isTrue);
    expect(find.text('Check was not sent'), findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'cancel while Begin reply is delayed cannot regress to running when late reply arrives',
      (tester) async {
    tester.view.physicalSize = const Size(393, 650);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final host = PageHost()
      ..beginReply = Completer<pb.VerifyRuntimeTargetResponse>();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host), scale: 2));
    await fill(tester);
    await tester.tap(find.byKey(const Key('verification-start')));
    await tester.pumpAndSettle();
    expect(host.begins, 1);
    await tester
        .ensureVisible(find.byKey(const Key('verification-check-details')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('verification-cancel')).hitTestable(),
        findsOneWidget);
    expect(find.byKey(const Key('verification-live-stop')).hitTestable(),
        findsOneWidget);
    expect(find.byKey(const Key('verification-query')).hitTestable(),
        findsOneWidget);
    await tester.ensureVisible(find.byKey(const Key('verification-cancel')));
    await tester.tap(find.byKey(const Key('verification-cancel')));
    await tester.pumpAndSettle();
    expect(host.cancels, 1);
    expect(host.operations.verificationReceipt!.facts.disposition, 'cancelled');
    host.beginReply!.complete(host.result('running'));
    await tester.pumpAndSettle();
    expect(find.text('Check cancelled'), findsOneWidget);
    expect(host.operations.verificationReceipt!.facts.disposition, 'cancelled');
    expect(find.byKey(const Key('verification-live-stop')).hitTestable(),
        findsOneWidget);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'restored verification queries exact old command and explicit unknown dismissal never retries',
      (tester) async {
    final host = PageHost()..queryStatus = 'not_found';
    addTearDown(host.dispose);
    await host.pending();
    final saved = host.operations.pending!;
    host.operations.dispose();
    host.operationsDisposed = true;
    final restored = TargetOperationCoordinator(
        store: host.store, clearClient: null, verificationClient: host.client);
    addTearDown(restored.dispose);
    await restored.refresh();
    await tester.pumpWidget(app(Scaffold(
        body: TargetOperationPendingCard(
            coordinator: restored, connectionControlsBuilder: controls))));
    expect(restored.pending!.facts, saved.facts);
    expect(host.begins, 0);
    expect(restored.canEndUnconfirmed, isTrue);
    await tester.tap(find.text('Review'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('pending-end-unconfirmed')));
    await tester.pumpAndSettle();
    expect(host.store.deletes, 0);
    expect(find.textContaining('earlier operation may already have run'),
        findsOneWidget);
    await tester.tap(find.byKey(const Key('pending-confirm-end-unconfirmed')));
    await tester.pumpAndSettle();
    expect(host.store.deletes, 1);
    expect(restored.canCreate, isTrue);
    expect(host.begins, 0);
    expect(host.cancels, 0);
  });
  for (final language in AppLanguage.values) {
    testWidgets(
        'unknown confirmation remains scrollable with independent Stop at 2x and keyboard ${language.name}',
        (tester) async {
      final host = PageHost()..queryStatus = 'not_found';
      addTearDown(host.dispose);
      await host.pending();
      await host.operations.refresh();
      tester.view.physicalSize = const Size(360, 640);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.view.resetViewInsets);
      await tester.pumpWidget(app(
          Scaffold(
              body: TargetOperationPendingCard(
                  coordinator: host.operations,
                  connectionControlsBuilder: controls)),
          scale: 2,
          language: language));
      await tester.pumpAndSettle();
      await tester.tap(find.text(language == AppLanguage.en ? 'Review' : '查看'));
      await tester.pumpAndSettle();
      await tester
          .ensureVisible(find.byKey(const Key('pending-end-unconfirmed')));
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const Key('pending-end-unconfirmed')));
      await tester.pumpAndSettle();
      tester.view.viewInsets = const FakeViewPadding(bottom: 220);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull);
      final stop =
          find.byKey(const Key('verification-live-stop')).hitTestable();
      expect(stop, findsOneWidget);
      expect(tester.getRect(stop).bottom, lessThanOrEqualTo(420));
      await tester.tap(stop);
      await tester.ensureVisible(
          find.byKey(const Key('pending-confirm-end-unconfirmed')));
      await tester.pumpAndSettle();
      expect(
          find
              .byKey(const Key('pending-confirm-end-unconfirmed'))
              .hitTestable(),
          findsOneWidget);
      expect(host.store.deletes, 0);
      expect(host.begins, 0);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox.shrink());
    });
  }
  testWidgets(
      'global saved verification entry opens detailed original results with live Stop',
      (tester) async {
    final host = PageHost()..queryStatus = 'not_found';
    addTearDown(host.dispose);
    await host.pending();
    await host.operations.refresh();
    await tester.pumpWidget(app(Scaffold(
        body: TargetOperationPendingCard(
            coordinator: host.operations,
            connectionControlsBuilder: controls))));
    await tester.tap(find.text('Review'));
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const Key('pending-open-verification')));
    await tester.pumpAndSettle();
    expect(find.byType(TargetVerificationPage), findsOneWidget);
    expect(find.byKey(const Key('verification-live-stop')).hitTestable(),
        findsOneWidget);
    expect(host.calls.last.query, host.original!.ticket);
    expect(host.begins, 0);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets(
      'invalid URL and non-QUIC UDP records do not invoke context or Begin',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    await tester.pumpWidget(app(page(host)));
    await fill(tester);
    await tester.enterText(find.byKey(const Key('verification-host')),
        'https://example.com:65536/path');
    await tester.ensureVisible(find.byKey(const Key('verification-start')));
    await tester.tap(find.byKey(const Key('verification-start')));
    await tester.pumpAndSettle();
    expect(host.calls, isEmpty);
    await tester.pumpWidget(const SizedBox.shrink());
    await tester.pumpWidget(app(page(host,
        target: const TargetIdentityView(
            kind: 'domain',
            value: 'example.com',
            port: 53,
            protocol: 'udp',
            family: 'any'))));
    await tester.pumpAndSettle();
    expect(
        tester
            .widget<FilledButton>(find.byKey(const Key('verification-start')))
            .onPressed,
        isNull);
    expect(host.begins, 0);
    await tester.pumpWidget(const SizedBox.shrink());
  });
  testWidgets('large text on a narrow phone keeps controls and form readable',
      (tester) async {
    final host = PageHost();
    addTearDown(host.dispose);
    await host.operations.refresh();
    tester.view.physicalSize = const Size(360, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(app(page(host), scale: 2));
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    expect(find.byKey(const Key('verification-live-stop')).hitTestable(),
        findsOneWidget);
    await tester.scrollUntilVisible(
        find.byKey(const Key('verification-start')), 200,
        scrollable: find
            .descendant(
                of: find.byKey(const Key('target-verification-scroll')),
                matching: find.byType(Scrollable))
            .first);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
    await tester.pumpWidget(const SizedBox.shrink());
  });
}

Future<void> previewCheckFlow(WidgetTester tester, String name) async {
  final dir = Platform.environment['NETPILOT_VISUAL_REVIEW_DIR'];
  if (dir == null) return;
  final boundary = tester.renderObject<RenderRepaintBoundary>(
      find.byKey(const Key('verification-preview')));
  await tester.runAsync(() async {
    final image = await boundary.toImage();
    final bytes = await image.toByteData(format: ui.ImageByteFormat.png);
    await Directory(dir).create(recursive: true);
    await File('$dir/$name.png').writeAsBytes(bytes!.buffer.asUint8List());
    image.dispose();
  });
}
