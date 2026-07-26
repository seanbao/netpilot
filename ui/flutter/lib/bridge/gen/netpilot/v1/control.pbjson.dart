//
//  Generated code. Do not modify.
//  source: netpilot/v1/control.proto
//
// @dart = 3.3

// ignore_for_file: annotate_overrides, camel_case_types, comment_references
// ignore_for_file: constant_identifier_names, library_prefixes
// ignore_for_file: non_constant_identifier_names, prefer_final_fields
// ignore_for_file: unnecessary_import, unnecessary_this, unused_import

import 'dart:convert' as $convert;
import 'dart:core' as $core;
import 'dart:typed_data' as $typed_data;

@$core.Deprecated('Use coreLifecycleStateDescriptor instead')
const CoreLifecycleState$json = {
  '1': 'CoreLifecycleState',
  '2': [
    {'1': 'CORE_LIFECYCLE_STATE_UNSPECIFIED', '2': 0},
    {'1': 'CORE_LIFECYCLE_STATE_INITIALIZED', '2': 1},
    {'1': 'CORE_LIFECYCLE_STATE_FLUSHED', '2': 2},
    {'1': 'CORE_LIFECYCLE_STATE_CLOSED', '2': 3},
  ],
};

/// Descriptor for `CoreLifecycleState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List coreLifecycleStateDescriptor = $convert.base64Decode(
    'ChJDb3JlTGlmZWN5Y2xlU3RhdGUSJAogQ09SRV9MSUZFQ1lDTEVfU1RBVEVfVU5TUEVDSUZJRU'
    'QQABIkCiBDT1JFX0xJRkVDWUNMRV9TVEFURV9JTklUSUFMSVpFRBABEiAKHENPUkVfTElGRUNZ'
    'Q0xFX1NUQVRFX0ZMVVNIRUQQAhIfChtDT1JFX0xJRkVDWUNMRV9TVEFURV9DTE9TRUQQAw==');

@$core.Deprecated('Use runtimeNetworkTransportDescriptor instead')
const RuntimeNetworkTransport$json = {
  '1': 'RuntimeNetworkTransport',
  '2': [
    {'1': 'RUNTIME_NETWORK_TRANSPORT_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_NETWORK_TRANSPORT_WIFI', '2': 1},
    {'1': 'RUNTIME_NETWORK_TRANSPORT_ETHERNET', '2': 2},
    {'1': 'RUNTIME_NETWORK_TRANSPORT_CELLULAR', '2': 3},
    {'1': 'RUNTIME_NETWORK_TRANSPORT_OTHER', '2': 4},
  ],
};

/// Descriptor for `RuntimeNetworkTransport`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimeNetworkTransportDescriptor = $convert.base64Decode(
    'ChdSdW50aW1lTmV0d29ya1RyYW5zcG9ydBIpCiVSVU5USU1FX05FVFdPUktfVFJBTlNQT1JUX1'
    'VOU1BFQ0lGSUVEEAASIgoeUlVOVElNRV9ORVRXT1JLX1RSQU5TUE9SVF9XSUZJEAESJgoiUlVO'
    'VElNRV9ORVRXT1JLX1RSQU5TUE9SVF9FVEhFUk5FVBACEiYKIlJVTlRJTUVfTkVUV09SS19UUk'
    'FOU1BPUlRfQ0VMTFVMQVIQAxIjCh9SVU5USU1FX05FVFdPUktfVFJBTlNQT1JUX09USEVSEAQ=');

@$core.Deprecated('Use runtimePathPlanSourceDescriptor instead')
const RuntimePathPlanSource$json = {
  '1': 'RuntimePathPlanSource',
  '2': [
    {'1': 'RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_PATH_PLAN_SOURCE_AVAILABLE_PATHS', '2': 1},
    {'1': 'RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY_FIXED', '2': 2},
    {'1': 'RUNTIME_PATH_PLAN_SOURCE_RULE_OVERLAY', '2': 3},
    {'1': 'RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY', '2': 4},
  ],
};

/// Descriptor for `RuntimePathPlanSource`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimePathPlanSourceDescriptor = $convert.base64Decode(
    'ChVSdW50aW1lUGF0aFBsYW5Tb3VyY2USKAokUlVOVElNRV9QQVRIX1BMQU5fU09VUkNFX1VOU1'
    'BFQ0lGSUVEEAASLAooUlVOVElNRV9QQVRIX1BMQU5fU09VUkNFX0FWQUlMQUJMRV9QQVRIUxAB'
    'Ei8KK1JVTlRJTUVfUEFUSF9QTEFOX1NPVVJDRV9SVUxFX09WRVJMQVlfRklYRUQQAhIpCiVSVU'
    '5USU1FX1BBVEhfUExBTl9TT1VSQ0VfUlVMRV9PVkVSTEFZEAMSKwonUlVOVElNRV9QQVRIX1BM'
    'QU5fU09VUkNFX1JVTlRJTUVfUE9MSUNZEAQ=');

@$core.Deprecated('Use routePlanReasonCodeDescriptor instead')
const RoutePlanReasonCode$json = {
  '1': 'RoutePlanReasonCode',
  '2': [
    {'1': 'ROUTE_PLAN_REASON_CODE_UNSPECIFIED', '2': 0},
    {'1': 'ROUTE_PLAN_REASON_CODE_FIXED_PATH', '2': 1},
    {'1': 'ROUTE_PLAN_REASON_CODE_ONLY_ELIGIBLE_PATH', '2': 2},
    {'1': 'ROUTE_PLAN_REASON_CODE_HIGHEST_WEIGHTED_SCORE', '2': 3},
    {'1': 'ROUTE_PLAN_REASON_CODE_PREFERENCE_TIE_BREAK', '2': 4},
    {'1': 'ROUTE_PLAN_REASON_CODE_PREVIOUS_PLAN_HYSTERESIS', '2': 5},
  ],
};

/// Descriptor for `RoutePlanReasonCode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List routePlanReasonCodeDescriptor = $convert.base64Decode(
    'ChNSb3V0ZVBsYW5SZWFzb25Db2RlEiYKIlJPVVRFX1BMQU5fUkVBU09OX0NPREVfVU5TUEVDSU'
    'ZJRUQQABIlCiFST1VURV9QTEFOX1JFQVNPTl9DT0RFX0ZJWEVEX1BBVEgQARItCilST1VURV9Q'
    'TEFOX1JFQVNPTl9DT0RFX09OTFlfRUxJR0lCTEVfUEFUSBACEjEKLVJPVVRFX1BMQU5fUkVBU0'
    '9OX0NPREVfSElHSEVTVF9XRUlHSFRFRF9TQ09SRRADEi8KK1JPVVRFX1BMQU5fUkVBU09OX0NP'
    'REVfUFJFRkVSRU5DRV9USUVfQlJFQUsQBBIzCi9ST1VURV9QTEFOX1JFQVNPTl9DT0RFX1BSRV'
    'ZJT1VTX1BMQU5fSFlTVEVSRVNJUxAF');

@$core.Deprecated('Use deferredOperationRequestDescriptor instead')
const DeferredOperationRequest$json = {
  '1': 'DeferredOperationRequest',
};

/// Descriptor for `DeferredOperationRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deferredOperationRequestDescriptor =
    $convert.base64Decode('ChhEZWZlcnJlZE9wZXJhdGlvblJlcXVlc3Q=');

@$core.Deprecated('Use deferredOperationResponseDescriptor instead')
const DeferredOperationResponse$json = {
  '1': 'DeferredOperationResponse',
};

/// Descriptor for `DeferredOperationResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deferredOperationResponseDescriptor =
    $convert.base64Decode('ChlEZWZlcnJlZE9wZXJhdGlvblJlc3BvbnNl');

@$core.Deprecated('Use initializeCoreRequestDescriptor instead')
const InitializeCoreRequest$json = {
  '1': 'InitializeCoreRequest',
  '2': [
    {'1': 'data_dir', '3': 1, '4': 1, '5': 9, '10': 'dataDir'},
  ],
};

/// Descriptor for `InitializeCoreRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List initializeCoreRequestDescriptor =
    $convert.base64Decode(
        'ChVJbml0aWFsaXplQ29yZVJlcXVlc3QSGQoIZGF0YV9kaXIYASABKAlSB2RhdGFEaXI=');

@$core.Deprecated('Use flushCoreRequestDescriptor instead')
const FlushCoreRequest$json = {
  '1': 'FlushCoreRequest',
};

/// Descriptor for `FlushCoreRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List flushCoreRequestDescriptor =
    $convert.base64Decode('ChBGbHVzaENvcmVSZXF1ZXN0');

@$core.Deprecated('Use closeCoreRequestDescriptor instead')
const CloseCoreRequest$json = {
  '1': 'CloseCoreRequest',
};

/// Descriptor for `CloseCoreRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List closeCoreRequestDescriptor =
    $convert.base64Decode('ChBDbG9zZUNvcmVSZXF1ZXN0');

@$core.Deprecated('Use coreLifecycleResponseDescriptor instead')
const CoreLifecycleResponse$json = {
  '1': 'CoreLifecycleResponse',
  '2': [
    {
      '1': 'state',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.CoreLifecycleState',
      '10': 'state'
    },
  ],
};

/// Descriptor for `CoreLifecycleResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List coreLifecycleResponseDescriptor = $convert.base64Decode(
    'ChVDb3JlTGlmZWN5Y2xlUmVzcG9uc2USNQoFc3RhdGUYASABKA4yHy5uZXRwaWxvdC52MS5Db3'
    'JlTGlmZWN5Y2xlU3RhdGVSBXN0YXRl');

@$core.Deprecated('Use redactTextRequestDescriptor instead')
const RedactTextRequest$json = {
  '1': 'RedactTextRequest',
  '2': [
    {'1': 'text', '3': 1, '4': 1, '5': 9, '10': 'text'},
  ],
};

/// Descriptor for `RedactTextRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List redactTextRequestDescriptor = $convert
    .base64Decode('ChFSZWRhY3RUZXh0UmVxdWVzdBISCgR0ZXh0GAEgASgJUgR0ZXh0');

@$core.Deprecated('Use redactTextResponseDescriptor instead')
const RedactTextResponse$json = {
  '1': 'RedactTextResponse',
  '2': [
    {'1': 'text', '3': 1, '4': 1, '5': 9, '10': 'text'},
  ],
};

/// Descriptor for `RedactTextResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List redactTextResponseDescriptor = $convert
    .base64Decode('ChJSZWRhY3RUZXh0UmVzcG9uc2USEgoEdGV4dBgBIAEoCVIEdGV4dA==');

@$core.Deprecated('Use queryMutationRequestDescriptor instead')
const QueryMutationRequest$json = {
  '1': 'QueryMutationRequest',
  '2': [
    {
      '1': 'ref',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'ref'
    },
  ],
};

/// Descriptor for `QueryMutationRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List queryMutationRequestDescriptor = $convert.base64Decode(
    'ChRRdWVyeU11dGF0aW9uUmVxdWVzdBIqCgNyZWYYASABKAsyGC5uZXRwaWxvdC52MS5NdXRhdG'
    'lvblJlZlIDcmVm');

@$core.Deprecated('Use queryMutationResponseDescriptor instead')
const QueryMutationResponse$json = {
  '1': 'QueryMutationResponse',
  '2': [
    {
      '1': 'receipt',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'receipt'
    },
    {
      '1': 'committed_profile_id',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'committedProfileId',
      '17': true
    },
    {
      '1': 'terminal_error',
      '3': 13,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StructuredError',
      '10': 'terminalError'
    },
  ],
  '8': [
    {'1': '_committed_profile_id'},
  ],
};

/// Descriptor for `QueryMutationResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List queryMutationResponseDescriptor = $convert.base64Decode(
    'ChVRdWVyeU11dGF0aW9uUmVzcG9uc2USNgoHcmVjZWlwdBgBIAEoCzIcLm5ldHBpbG90LnYxLk'
    '11dGF0aW9uUmVjZWlwdFIHcmVjZWlwdBI1ChRjb21taXR0ZWRfcHJvZmlsZV9pZBgCIAEoCUgA'
    'UhJjb21taXR0ZWRQcm9maWxlSWSIAQESQwoOdGVybWluYWxfZXJyb3IYDSABKAsyHC5uZXRwaW'
    'xvdC52MS5TdHJ1Y3R1cmVkRXJyb3JSDXRlcm1pbmFsRXJyb3JCFwoVX2NvbW1pdHRlZF9wcm9m'
    'aWxlX2lk');

@$core.Deprecated('Use listMutationsRequestDescriptor instead')
const ListMutationsRequest$json = {
  '1': 'ListMutationsRequest',
  '2': [
    {
      '1': 'states',
      '3': 1,
      '4': 3,
      '5': 14,
      '6': '.netpilot.v1.MutationState',
      '10': 'states'
    },
    {'1': 'page_size', '3': 2, '4': 1, '5': 13, '10': 'pageSize'},
    {'1': 'page_token', '3': 3, '4': 1, '5': 9, '10': 'pageToken'},
  ],
};

/// Descriptor for `ListMutationsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listMutationsRequestDescriptor = $convert.base64Decode(
    'ChRMaXN0TXV0YXRpb25zUmVxdWVzdBIyCgZzdGF0ZXMYASADKA4yGi5uZXRwaWxvdC52MS5NdX'
    'RhdGlvblN0YXRlUgZzdGF0ZXMSGwoJcGFnZV9zaXplGAIgASgNUghwYWdlU2l6ZRIdCgpwYWdl'
    'X3Rva2VuGAMgASgJUglwYWdlVG9rZW4=');

@$core.Deprecated('Use listMutationsResponseDescriptor instead')
const ListMutationsResponse$json = {
  '1': 'ListMutationsResponse',
  '2': [
    {
      '1': 'mutations',
      '3': 1,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutations'
    },
    {'1': 'next_page_token', '3': 2, '4': 1, '5': 9, '10': 'nextPageToken'},
    {
      '1': 'dedupe_floor_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '10': 'dedupeFloorUnixMs'
    },
    {
      '1': 'snapshot_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'snapshotVersion'
    },
    {'1': 'snapshot_unix_ms', '3': 5, '4': 1, '5': 3, '10': 'snapshotUnixMs'},
  ],
};

/// Descriptor for `ListMutationsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listMutationsResponseDescriptor = $convert.base64Decode(
    'ChVMaXN0TXV0YXRpb25zUmVzcG9uc2USOgoJbXV0YXRpb25zGAEgAygLMhwubmV0cGlsb3Qudj'
    'EuTXV0YXRpb25SZWNlaXB0UgltdXRhdGlvbnMSJgoPbmV4dF9wYWdlX3Rva2VuGAIgASgJUg1u'
    'ZXh0UGFnZVRva2VuEi8KFGRlZHVwZV9mbG9vcl91bml4X21zGAMgASgDUhFkZWR1cGVGbG9vcl'
    'VuaXhNcxJEChBzbmFwc2hvdF92ZXJzaW9uGAQgASgLMhkubmV0cGlsb3QudjEuU3RhdGVWZXJz'
    'aW9uUg9zbmFwc2hvdFZlcnNpb24SKAoQc25hcHNob3RfdW5peF9tcxgFIAEoA1IOc25hcHNob3'
    'RVbml4TXM=');

@$core.Deprecated('Use reportMetricSamplesRequestDescriptor instead')
const ReportMetricSamplesRequest$json = {
  '1': 'ReportMetricSamplesRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'evidence_batch_id', '3': 2, '4': 1, '5': 9, '10': 'evidenceBatchId'},
    {
      '1': 'samples',
      '3': 3,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.MetricSample',
      '10': 'samples'
    },
    {
      '1': 'observation_limit',
      '3': 4,
      '4': 1,
      '5': 13,
      '10': 'observationLimit'
    },
    {
      '1': 'metric_sample_limit',
      '3': 5,
      '4': 1,
      '5': 13,
      '10': 'metricSampleLimit'
    },
    {
      '1': 'provenance',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProvenance',
      '10': 'provenance'
    },
  ],
};

/// Descriptor for `ReportMetricSamplesRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportMetricSamplesRequestDescriptor = $convert.base64Decode(
    'ChpSZXBvcnRNZXRyaWNTYW1wbGVzUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maW'
    'xlSWQSKgoRZXZpZGVuY2VfYmF0Y2hfaWQYAiABKAlSD2V2aWRlbmNlQmF0Y2hJZBIzCgdzYW1w'
    'bGVzGAMgAygLMhkubmV0cGlsb3QudjEuTWV0cmljU2FtcGxlUgdzYW1wbGVzEisKEW9ic2Vydm'
    'F0aW9uX2xpbWl0GAQgASgNUhBvYnNlcnZhdGlvbkxpbWl0Ei4KE21ldHJpY19zYW1wbGVfbGlt'
    'aXQYBSABKA1SEW1ldHJpY1NhbXBsZUxpbWl0EkYKCnByb3ZlbmFuY2UYBiABKAsyJi5uZXRwaW'
    'xvdC52MS5SdW50aW1lRXZpZGVuY2VQcm92ZW5hbmNlUgpwcm92ZW5hbmNl');

@$core.Deprecated('Use reportMetricSamplesResponseDescriptor instead')
const ReportMetricSamplesResponse$json = {
  '1': 'ReportMetricSamplesResponse',
  '2': [
    {'1': 'evidence_batch_id', '3': 1, '4': 1, '5': 9, '10': 'evidenceBatchId'},
    {
      '1': 'runtime_config',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeConfigResponse',
      '10': 'runtimeConfig'
    },
    {
      '1': 'executable_route_changed',
      '3': 3,
      '4': 1,
      '5': 8,
      '10': 'executableRouteChanged'
    },
    {
      '1': 'committed_state_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'committedStateVersion'
    },
    {
      '1': 'committed_unix_seconds',
      '3': 5,
      '4': 1,
      '5': 3,
      '9': 0,
      '10': 'committedUnixSeconds',
      '17': true
    },
    {
      '1': 'next_decision_expiry_unix_seconds',
      '3': 6,
      '4': 1,
      '5': 3,
      '9': 1,
      '10': 'nextDecisionExpiryUnixSeconds',
      '17': true
    },
    {'1': 'accepted_count', '3': 7, '4': 1, '5': 13, '10': 'acceptedCount'},
    {'1': 'ignored_count', '3': 8, '4': 1, '5': 13, '10': 'ignoredCount'},
    {'1': 'duplicate_count', '3': 9, '4': 1, '5': 13, '10': 'duplicateCount'},
    {
      '1': 'provenance',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProvenance',
      '10': 'provenance'
    },
  ],
  '8': [
    {'1': '_committed_unix_seconds'},
    {'1': '_next_decision_expiry_unix_seconds'},
  ],
};

/// Descriptor for `ReportMetricSamplesResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportMetricSamplesResponseDescriptor = $convert.base64Decode(
    'ChtSZXBvcnRNZXRyaWNTYW1wbGVzUmVzcG9uc2USKgoRZXZpZGVuY2VfYmF0Y2hfaWQYASABKA'
    'lSD2V2aWRlbmNlQmF0Y2hJZBJJCg5ydW50aW1lX2NvbmZpZxgCIAEoCzIiLm5ldHBpbG90LnYx'
    'LlJ1bnRpbWVDb25maWdSZXNwb25zZVINcnVudGltZUNvbmZpZxI4ChhleGVjdXRhYmxlX3JvdX'
    'RlX2NoYW5nZWQYAyABKAhSFmV4ZWN1dGFibGVSb3V0ZUNoYW5nZWQSUQoXY29tbWl0dGVkX3N0'
    'YXRlX3ZlcnNpb24YBCABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcnNpb25SFWNvbW1pdHRlZF'
    'N0YXRlVmVyc2lvbhI5ChZjb21taXR0ZWRfdW5peF9zZWNvbmRzGAUgASgDSABSFGNvbW1pdHRl'
    'ZFVuaXhTZWNvbmRziAEBEk0KIW5leHRfZGVjaXNpb25fZXhwaXJ5X3VuaXhfc2Vjb25kcxgGIA'
    'EoA0gBUh1uZXh0RGVjaXNpb25FeHBpcnlVbml4U2Vjb25kc4gBARIlCg5hY2NlcHRlZF9jb3Vu'
    'dBgHIAEoDVINYWNjZXB0ZWRDb3VudBIjCg1pZ25vcmVkX2NvdW50GAggASgNUgxpZ25vcmVkQ2'
    '91bnQSJwoPZHVwbGljYXRlX2NvdW50GAkgASgNUg5kdXBsaWNhdGVDb3VudBJGCgpwcm92ZW5h'
    'bmNlGAogASgLMiYubmV0cGlsb3QudjEuUnVudGltZUV2aWRlbmNlUHJvdmVuYW5jZVIKcHJvdm'
    'VuYW5jZUIZChdfY29tbWl0dGVkX3VuaXhfc2Vjb25kc0IkCiJfbmV4dF9kZWNpc2lvbl9leHBp'
    'cnlfdW5peF9zZWNvbmRz');

@$core.Deprecated('Use reportRuntimeObservationsRequestDescriptor instead')
const ReportRuntimeObservationsRequest$json = {
  '1': 'ReportRuntimeObservationsRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'evidence_batch_id', '3': 2, '4': 1, '5': 9, '10': 'evidenceBatchId'},
    {
      '1': 'observations',
      '3': 3,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeObservation',
      '10': 'observations'
    },
    {
      '1': 'observation_limit',
      '3': 4,
      '4': 1,
      '5': 13,
      '10': 'observationLimit'
    },
    {
      '1': 'metric_sample_limit',
      '3': 5,
      '4': 1,
      '5': 13,
      '10': 'metricSampleLimit'
    },
    {
      '1': 'provenance',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProvenance',
      '10': 'provenance'
    },
  ],
};

/// Descriptor for `ReportRuntimeObservationsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportRuntimeObservationsRequestDescriptor = $convert.base64Decode(
    'CiBSZXBvcnRSdW50aW1lT2JzZXJ2YXRpb25zUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUg'
    'lwcm9maWxlSWQSKgoRZXZpZGVuY2VfYmF0Y2hfaWQYAiABKAlSD2V2aWRlbmNlQmF0Y2hJZBJD'
    'CgxvYnNlcnZhdGlvbnMYAyADKAsyHy5uZXRwaWxvdC52MS5SdW50aW1lT2JzZXJ2YXRpb25SDG'
    '9ic2VydmF0aW9ucxIrChFvYnNlcnZhdGlvbl9saW1pdBgEIAEoDVIQb2JzZXJ2YXRpb25MaW1p'
    'dBIuChNtZXRyaWNfc2FtcGxlX2xpbWl0GAUgASgNUhFtZXRyaWNTYW1wbGVMaW1pdBJGCgpwcm'
    '92ZW5hbmNlGAYgASgLMiYubmV0cGlsb3QudjEuUnVudGltZUV2aWRlbmNlUHJvdmVuYW5jZVIK'
    'cHJvdmVuYW5jZQ==');

@$core.Deprecated('Use reportRuntimeObservationsResponseDescriptor instead')
const ReportRuntimeObservationsResponse$json = {
  '1': 'ReportRuntimeObservationsResponse',
  '2': [
    {'1': 'evidence_batch_id', '3': 1, '4': 1, '5': 9, '10': 'evidenceBatchId'},
    {
      '1': 'runtime_config',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeConfigResponse',
      '10': 'runtimeConfig'
    },
    {'1': 'accepted_count', '3': 3, '4': 1, '5': 13, '10': 'acceptedCount'},
    {'1': 'ignored_count', '3': 4, '4': 1, '5': 13, '10': 'ignoredCount'},
    {'1': 'duplicate_count', '3': 5, '4': 1, '5': 13, '10': 'duplicateCount'},
    {
      '1': 'provenance',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProvenance',
      '10': 'provenance'
    },
  ],
};

/// Descriptor for `ReportRuntimeObservationsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportRuntimeObservationsResponseDescriptor = $convert.base64Decode(
    'CiFSZXBvcnRSdW50aW1lT2JzZXJ2YXRpb25zUmVzcG9uc2USKgoRZXZpZGVuY2VfYmF0Y2hfaW'
    'QYASABKAlSD2V2aWRlbmNlQmF0Y2hJZBJJCg5ydW50aW1lX2NvbmZpZxgCIAEoCzIiLm5ldHBp'
    'bG90LnYxLlJ1bnRpbWVDb25maWdSZXNwb25zZVINcnVudGltZUNvbmZpZxIlCg5hY2NlcHRlZF'
    '9jb3VudBgDIAEoDVINYWNjZXB0ZWRDb3VudBIjCg1pZ25vcmVkX2NvdW50GAQgASgNUgxpZ25v'
    'cmVkQ291bnQSJwoPZHVwbGljYXRlX2NvdW50GAUgASgNUg5kdXBsaWNhdGVDb3VudBJGCgpwcm'
    '92ZW5hbmNlGAYgASgLMiYubmV0cGlsb3QudjEuUnVudGltZUV2aWRlbmNlUHJvdmVuYW5jZVIK'
    'cHJvdmVuYW5jZQ==');

@$core.Deprecated('Use listRuntimeObservationsStartDescriptor instead')
const ListRuntimeObservationsStart$json = {
  '1': 'ListRuntimeObservationsStart',
  '2': [
    {
      '1': 'owner',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceOwner',
      '10': 'owner'
    },
    {'1': 'page_size', '3': 2, '4': 1, '5': 13, '10': 'pageSize'},
    {
      '1': 'minimum_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '9': 0,
      '10': 'minimumStateVersion',
      '17': true
    },
  ],
  '8': [
    {'1': '_minimum_state_version'},
  ],
};

/// Descriptor for `ListRuntimeObservationsStart`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listRuntimeObservationsStartDescriptor = $convert.base64Decode(
    'ChxMaXN0UnVudGltZU9ic2VydmF0aW9uc1N0YXJ0EjcKBW93bmVyGAEgASgLMiEubmV0cGlsb3'
    'QudjEuUnVudGltZUV2aWRlbmNlT3duZXJSBW93bmVyEhsKCXBhZ2Vfc2l6ZRgCIAEoDVIIcGFn'
    'ZVNpemUSUgoVbWluaW11bV9zdGF0ZV92ZXJzaW9uGAMgASgLMhkubmV0cGlsb3QudjEuU3RhdG'
    'VWZXJzaW9uSABSE21pbmltdW1TdGF0ZVZlcnNpb26IAQFCGAoWX21pbmltdW1fc3RhdGVfdmVy'
    'c2lvbg==');

@$core.Deprecated('Use listRuntimeObservationsRequestDescriptor instead')
const ListRuntimeObservationsRequest$json = {
  '1': 'ListRuntimeObservationsRequest',
  '2': [
    {
      '1': 'start',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListRuntimeObservationsStart',
      '9': 0,
      '10': 'start'
    },
    {'1': 'page_token', '3': 2, '4': 1, '5': 9, '9': 0, '10': 'pageToken'},
  ],
  '8': [
    {'1': 'page'},
  ],
};

/// Descriptor for `ListRuntimeObservationsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listRuntimeObservationsRequestDescriptor =
    $convert.base64Decode(
        'Ch5MaXN0UnVudGltZU9ic2VydmF0aW9uc1JlcXVlc3QSQQoFc3RhcnQYASABKAsyKS5uZXRwaW'
        'xvdC52MS5MaXN0UnVudGltZU9ic2VydmF0aW9uc1N0YXJ0SABSBXN0YXJ0Eh8KCnBhZ2VfdG9r'
        'ZW4YAiABKAlIAFIJcGFnZVRva2VuQgYKBHBhZ2U=');

@$core.Deprecated('Use listRuntimeObservationsResponseDescriptor instead')
const ListRuntimeObservationsResponse$json = {
  '1': 'ListRuntimeObservationsResponse',
  '2': [
    {
      '1': 'owner',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceOwner',
      '10': 'owner'
    },
    {
      '1': 'observations',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeObservation',
      '10': 'observations'
    },
    {'1': 'source_total', '3': 3, '4': 1, '5': 13, '10': 'sourceTotal'},
    {'1': 'matched_total', '3': 4, '4': 1, '5': 13, '10': 'matchedTotal'},
    {'1': 'next_page_token', '3': 5, '4': 1, '5': 9, '10': 'nextPageToken'},
    {
      '1': 'state_version',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'stateVersion'
    },
    {'1': 'snapshot_id', '3': 7, '4': 1, '5': 9, '10': 'snapshotId'},
    {'1': 'snapshot_unix_ms', '3': 8, '4': 1, '5': 3, '10': 'snapshotUnixMs'},
    {
      '1': 'source_retention_saturated',
      '3': 9,
      '4': 1,
      '5': 8,
      '10': 'sourceRetentionSaturated'
    },
  ],
};

/// Descriptor for `ListRuntimeObservationsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listRuntimeObservationsResponseDescriptor = $convert.base64Decode(
    'Ch9MaXN0UnVudGltZU9ic2VydmF0aW9uc1Jlc3BvbnNlEjcKBW93bmVyGAEgASgLMiEubmV0cG'
    'lsb3QudjEuUnVudGltZUV2aWRlbmNlT3duZXJSBW93bmVyEkMKDG9ic2VydmF0aW9ucxgCIAMo'
    'CzIfLm5ldHBpbG90LnYxLlJ1bnRpbWVPYnNlcnZhdGlvblIMb2JzZXJ2YXRpb25zEiEKDHNvdX'
    'JjZV90b3RhbBgDIAEoDVILc291cmNlVG90YWwSIwoNbWF0Y2hlZF90b3RhbBgEIAEoDVIMbWF0'
    'Y2hlZFRvdGFsEiYKD25leHRfcGFnZV90b2tlbhgFIAEoCVINbmV4dFBhZ2VUb2tlbhI+Cg1zdG'
    'F0ZV92ZXJzaW9uGAYgASgLMhkubmV0cGlsb3QudjEuU3RhdGVWZXJzaW9uUgxzdGF0ZVZlcnNp'
    'b24SHwoLc25hcHNob3RfaWQYByABKAlSCnNuYXBzaG90SWQSKAoQc25hcHNob3RfdW5peF9tcx'
    'gIIAEoA1IOc25hcHNob3RVbml4TXMSPAoac291cmNlX3JldGVudGlvbl9zYXR1cmF0ZWQYCSAB'
    'KAhSGHNvdXJjZVJldGVudGlvblNhdHVyYXRlZA==');

@$core.Deprecated('Use listRuntimeMetricSamplesStartDescriptor instead')
const ListRuntimeMetricSamplesStart$json = {
  '1': 'ListRuntimeMetricSamplesStart',
  '2': [
    {
      '1': 'owner',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceOwner',
      '10': 'owner'
    },
    {'1': 'page_size', '3': 2, '4': 1, '5': 13, '10': 'pageSize'},
    {
      '1': 'minimum_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '9': 0,
      '10': 'minimumStateVersion',
      '17': true
    },
  ],
  '8': [
    {'1': '_minimum_state_version'},
  ],
};

/// Descriptor for `ListRuntimeMetricSamplesStart`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listRuntimeMetricSamplesStartDescriptor = $convert.base64Decode(
    'Ch1MaXN0UnVudGltZU1ldHJpY1NhbXBsZXNTdGFydBI3CgVvd25lchgBIAEoCzIhLm5ldHBpbG'
    '90LnYxLlJ1bnRpbWVFdmlkZW5jZU93bmVyUgVvd25lchIbCglwYWdlX3NpemUYAiABKA1SCHBh'
    'Z2VTaXplElIKFW1pbmltdW1fc3RhdGVfdmVyc2lvbhgDIAEoCzIZLm5ldHBpbG90LnYxLlN0YX'
    'RlVmVyc2lvbkgAUhNtaW5pbXVtU3RhdGVWZXJzaW9uiAEBQhgKFl9taW5pbXVtX3N0YXRlX3Zl'
    'cnNpb24=');

@$core.Deprecated('Use listRuntimeMetricSamplesRequestDescriptor instead')
const ListRuntimeMetricSamplesRequest$json = {
  '1': 'ListRuntimeMetricSamplesRequest',
  '2': [
    {
      '1': 'start',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListRuntimeMetricSamplesStart',
      '9': 0,
      '10': 'start'
    },
    {'1': 'page_token', '3': 2, '4': 1, '5': 9, '9': 0, '10': 'pageToken'},
  ],
  '8': [
    {'1': 'page'},
  ],
};

/// Descriptor for `ListRuntimeMetricSamplesRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listRuntimeMetricSamplesRequestDescriptor =
    $convert.base64Decode(
        'Ch9MaXN0UnVudGltZU1ldHJpY1NhbXBsZXNSZXF1ZXN0EkIKBXN0YXJ0GAEgASgLMioubmV0cG'
        'lsb3QudjEuTGlzdFJ1bnRpbWVNZXRyaWNTYW1wbGVzU3RhcnRIAFIFc3RhcnQSHwoKcGFnZV90'
        'b2tlbhgCIAEoCUgAUglwYWdlVG9rZW5CBgoEcGFnZQ==');

@$core.Deprecated('Use listRuntimeMetricSamplesResponseDescriptor instead')
const ListRuntimeMetricSamplesResponse$json = {
  '1': 'ListRuntimeMetricSamplesResponse',
  '2': [
    {
      '1': 'owner',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceOwner',
      '10': 'owner'
    },
    {
      '1': 'samples',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.MetricSample',
      '10': 'samples'
    },
    {'1': 'source_total', '3': 3, '4': 1, '5': 13, '10': 'sourceTotal'},
    {'1': 'matched_total', '3': 4, '4': 1, '5': 13, '10': 'matchedTotal'},
    {'1': 'next_page_token', '3': 5, '4': 1, '5': 9, '10': 'nextPageToken'},
    {
      '1': 'state_version',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'stateVersion'
    },
    {'1': 'snapshot_id', '3': 7, '4': 1, '5': 9, '10': 'snapshotId'},
    {'1': 'snapshot_unix_ms', '3': 8, '4': 1, '5': 3, '10': 'snapshotUnixMs'},
    {
      '1': 'source_retention_saturated',
      '3': 9,
      '4': 1,
      '5': 8,
      '10': 'sourceRetentionSaturated'
    },
  ],
};

/// Descriptor for `ListRuntimeMetricSamplesResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listRuntimeMetricSamplesResponseDescriptor = $convert.base64Decode(
    'CiBMaXN0UnVudGltZU1ldHJpY1NhbXBsZXNSZXNwb25zZRI3CgVvd25lchgBIAEoCzIhLm5ldH'
    'BpbG90LnYxLlJ1bnRpbWVFdmlkZW5jZU93bmVyUgVvd25lchIzCgdzYW1wbGVzGAIgAygLMhku'
    'bmV0cGlsb3QudjEuTWV0cmljU2FtcGxlUgdzYW1wbGVzEiEKDHNvdXJjZV90b3RhbBgDIAEoDV'
    'ILc291cmNlVG90YWwSIwoNbWF0Y2hlZF90b3RhbBgEIAEoDVIMbWF0Y2hlZFRvdGFsEiYKD25l'
    'eHRfcGFnZV90b2tlbhgFIAEoCVINbmV4dFBhZ2VUb2tlbhI+Cg1zdGF0ZV92ZXJzaW9uGAYgAS'
    'gLMhkubmV0cGlsb3QudjEuU3RhdGVWZXJzaW9uUgxzdGF0ZVZlcnNpb24SHwoLc25hcHNob3Rf'
    'aWQYByABKAlSCnNuYXBzaG90SWQSKAoQc25hcHNob3RfdW5peF9tcxgIIAEoA1IOc25hcHNob3'
    'RVbml4TXMSPAoac291cmNlX3JldGVudGlvbl9zYXR1cmF0ZWQYCSABKAhSGHNvdXJjZVJldGVu'
    'dGlvblNhdHVyYXRlZA==');

@$core.Deprecated('Use listRuntimeChangesStartDescriptor instead')
const ListRuntimeChangesStart$json = {
  '1': 'ListRuntimeChangesStart',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'page_size', '3': 2, '4': 1, '5': 13, '10': 'pageSize'},
    {
      '1': 'minimum_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '9': 0,
      '10': 'minimumStateVersion',
      '17': true
    },
  ],
  '8': [
    {'1': '_minimum_state_version'},
  ],
};

/// Descriptor for `ListRuntimeChangesStart`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listRuntimeChangesStartDescriptor = $convert.base64Decode(
    'ChdMaXN0UnVudGltZUNoYW5nZXNTdGFydBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSW'
    'QSGwoJcGFnZV9zaXplGAIgASgNUghwYWdlU2l6ZRJSChVtaW5pbXVtX3N0YXRlX3ZlcnNpb24Y'
    'AyABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcnNpb25IAFITbWluaW11bVN0YXRlVmVyc2lvbo'
    'gBAUIYChZfbWluaW11bV9zdGF0ZV92ZXJzaW9u');

@$core.Deprecated('Use listRuntimeChangesRequestDescriptor instead')
const ListRuntimeChangesRequest$json = {
  '1': 'ListRuntimeChangesRequest',
  '2': [
    {
      '1': 'start',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListRuntimeChangesStart',
      '9': 0,
      '10': 'start'
    },
    {'1': 'page_token', '3': 2, '4': 1, '5': 9, '9': 0, '10': 'pageToken'},
  ],
  '8': [
    {'1': 'page'},
  ],
};

/// Descriptor for `ListRuntimeChangesRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listRuntimeChangesRequestDescriptor = $convert.base64Decode(
    'ChlMaXN0UnVudGltZUNoYW5nZXNSZXF1ZXN0EjwKBXN0YXJ0GAEgASgLMiQubmV0cGlsb3Qudj'
    'EuTGlzdFJ1bnRpbWVDaGFuZ2VzU3RhcnRIAFIFc3RhcnQSHwoKcGFnZV90b2tlbhgCIAEoCUgA'
    'UglwYWdlVG9rZW5CBgoEcGFnZQ==');

@$core.Deprecated('Use listRuntimeChangesResponseDescriptor instead')
const ListRuntimeChangesResponse$json = {
  '1': 'ListRuntimeChangesResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'changes',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeChange',
      '10': 'changes'
    },
    {'1': 'source_total', '3': 3, '4': 1, '5': 13, '10': 'sourceTotal'},
    {'1': 'next_page_token', '3': 4, '4': 1, '5': 9, '10': 'nextPageToken'},
    {
      '1': 'state_version',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'stateVersion'
    },
    {'1': 'snapshot_id', '3': 6, '4': 1, '5': 9, '10': 'snapshotId'},
    {'1': 'snapshot_unix_ms', '3': 7, '4': 1, '5': 3, '10': 'snapshotUnixMs'},
    {
      '1': 'source_retention_saturated',
      '3': 8,
      '4': 1,
      '5': 8,
      '10': 'sourceRetentionSaturated'
    },
  ],
};

/// Descriptor for `ListRuntimeChangesResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List listRuntimeChangesResponseDescriptor = $convert.base64Decode(
    'ChpMaXN0UnVudGltZUNoYW5nZXNSZXNwb25zZRIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maW'
    'xlSWQSNAoHY2hhbmdlcxgCIAMoCzIaLm5ldHBpbG90LnYxLlJ1bnRpbWVDaGFuZ2VSB2NoYW5n'
    'ZXMSIQoMc291cmNlX3RvdGFsGAMgASgNUgtzb3VyY2VUb3RhbBImCg9uZXh0X3BhZ2VfdG9rZW'
    '4YBCABKAlSDW5leHRQYWdlVG9rZW4SPgoNc3RhdGVfdmVyc2lvbhgFIAEoCzIZLm5ldHBpbG90'
    'LnYxLlN0YXRlVmVyc2lvblIMc3RhdGVWZXJzaW9uEh8KC3NuYXBzaG90X2lkGAYgASgJUgpzbm'
    'Fwc2hvdElkEigKEHNuYXBzaG90X3VuaXhfbXMYByABKANSDnNuYXBzaG90VW5peE1zEjwKGnNv'
    'dXJjZV9yZXRlbnRpb25fc2F0dXJhdGVkGAggASgIUhhzb3VyY2VSZXRlbnRpb25TYXR1cmF0ZW'
    'Q=');

@$core.Deprecated('Use runtimePathPlanningSnapshotDescriptor instead')
const RuntimePathPlanningSnapshot$json = {
  '1': 'RuntimePathPlanningSnapshot',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'state_version',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'stateVersion'
    },
    {
      '1': 'runtime_policy',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePolicy',
      '10': 'runtimePolicy'
    },
    {
      '1': 'available_paths',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'availablePaths'
    },
    {
      '1': 'rule_overlays',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuleOverlay',
      '10': 'ruleOverlays'
    },
  ],
};

/// Descriptor for `RuntimePathPlanningSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePathPlanningSnapshotDescriptor = $convert.base64Decode(
    'ChtSdW50aW1lUGF0aFBsYW5uaW5nU25hcHNob3QSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZm'
    'lsZUlkEj4KDXN0YXRlX3ZlcnNpb24YAiABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcnNpb25S'
    'DHN0YXRlVmVyc2lvbhJBCg5ydW50aW1lX3BvbGljeRgDIAEoCzIaLm5ldHBpbG90LnYxLlJ1bn'
    'RpbWVQb2xpY3lSDXJ1bnRpbWVQb2xpY3kSPQoPYXZhaWxhYmxlX3BhdGhzGAQgAygLMhQubmV0'
    'cGlsb3QudjEuUGF0aFJlZlIOYXZhaWxhYmxlUGF0aHMSPQoNcnVsZV9vdmVybGF5cxgFIAMoCz'
    'IYLm5ldHBpbG90LnYxLlJ1bGVPdmVybGF5UgxydWxlT3ZlcmxheXM=');

@$core.Deprecated('Use runtimePathPlanningContextDescriptor instead')
const RuntimePathPlanningContext$json = {
  '1': 'RuntimePathPlanningContext',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_state_version',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'expectedStateVersion'
    },
    {
      '1': 'network_context',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeNetworkContextSnapshot',
      '10': 'networkContext'
    },
  ],
};

/// Descriptor for `RuntimePathPlanningContext`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePathPlanningContextDescriptor = $convert.base64Decode(
    'ChpSdW50aW1lUGF0aFBsYW5uaW5nQ29udGV4dBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maW'
    'xlSWQSTwoWZXhwZWN0ZWRfc3RhdGVfdmVyc2lvbhgCIAEoCzIZLm5ldHBpbG90LnYxLlN0YXRl'
    'VmVyc2lvblIUZXhwZWN0ZWRTdGF0ZVZlcnNpb24SUwoPbmV0d29ya19jb250ZXh0GAMgASgLMi'
    'oubmV0cGlsb3QudjEuUnVudGltZU5ldHdvcmtDb250ZXh0U25hcHNob3RSDm5ldHdvcmtDb250'
    'ZXh0');

@$core.Deprecated('Use runtimeNetworkContextSnapshotDescriptor instead')
const RuntimeNetworkContextSnapshot$json = {
  '1': 'RuntimeNetworkContextSnapshot',
  '2': [
    {
      '1': 'android_network_generation',
      '3': 1,
      '4': 1,
      '5': 4,
      '10': 'androidNetworkGeneration'
    },
    {'1': 'revision', '3': 2, '4': 1, '5': 4, '10': 'revision'},
    {
      '1': 'transport',
      '3': 3,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeNetworkTransport',
      '10': 'transport'
    },
    {'1': 'metered', '3': 4, '4': 1, '5': 8, '10': 'metered'},
    {'1': 'ipv4_available', '3': 5, '4': 1, '5': 8, '10': 'ipv4Available'},
    {'1': 'ipv6_available', '3': 6, '4': 1, '5': 8, '10': 'ipv6Available'},
    {'1': 'dns_epoch', '3': 7, '4': 1, '5': 4, '10': 'dnsEpoch'},
    {'1': 'route_epoch', '3': 8, '4': 1, '5': 4, '10': 'routeEpoch'},
  ],
};

/// Descriptor for `RuntimeNetworkContextSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeNetworkContextSnapshotDescriptor = $convert.base64Decode(
    'Ch1SdW50aW1lTmV0d29ya0NvbnRleHRTbmFwc2hvdBI8ChphbmRyb2lkX25ldHdvcmtfZ2VuZX'
    'JhdGlvbhgBIAEoBFIYYW5kcm9pZE5ldHdvcmtHZW5lcmF0aW9uEhoKCHJldmlzaW9uGAIgASgE'
    'UghyZXZpc2lvbhJCCgl0cmFuc3BvcnQYAyABKA4yJC5uZXRwaWxvdC52MS5SdW50aW1lTmV0d2'
    '9ya1RyYW5zcG9ydFIJdHJhbnNwb3J0EhgKB21ldGVyZWQYBCABKAhSB21ldGVyZWQSJQoOaXB2'
    'NF9hdmFpbGFibGUYBSABKAhSDWlwdjRBdmFpbGFibGUSJQoOaXB2Nl9hdmFpbGFibGUYBiABKA'
    'hSDWlwdjZBdmFpbGFibGUSGwoJZG5zX2Vwb2NoGAcgASgEUghkbnNFcG9jaBIfCgtyb3V0ZV9l'
    'cG9jaBgIIAEoBFIKcm91dGVFcG9jaA==');

@$core.Deprecated('Use planRuntimePathsRequestDescriptor instead')
const PlanRuntimePathsRequest$json = {
  '1': 'PlanRuntimePathsRequest',
  '2': [
    {
      '1': 'snapshot',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePathPlanningSnapshot',
      '8': {'3': true},
      '9': 0,
      '10': 'snapshot',
      '17': true,
    },
    {'1': 'host', '3': 2, '4': 1, '5': 9, '10': 'host'},
    {
      '1': 'context',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePathPlanningContext',
      '9': 1,
      '10': 'context',
      '17': true
    },
  ],
  '8': [
    {'1': '_snapshot'},
    {'1': '_context'},
  ],
};

/// Descriptor for `PlanRuntimePathsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List planRuntimePathsRequestDescriptor = $convert.base64Decode(
    'ChdQbGFuUnVudGltZVBhdGhzUmVxdWVzdBJNCghzbmFwc2hvdBgBIAEoCzIoLm5ldHBpbG90Ln'
    'YxLlJ1bnRpbWVQYXRoUGxhbm5pbmdTbmFwc2hvdEICGAFIAFIIc25hcHNob3SIAQESEgoEaG9z'
    'dBgCIAEoCVIEaG9zdBJGCgdjb250ZXh0GAMgASgLMicubmV0cGlsb3QudjEuUnVudGltZVBhdG'
    'hQbGFubmluZ0NvbnRleHRIAVIHY29udGV4dIgBAUILCglfc25hcHNob3RCCgoIX2NvbnRleHQ=');

@$core.Deprecated('Use runtimePathMatchKeyDescriptor instead')
const RuntimePathMatchKey$json = {
  '1': 'RuntimePathMatchKey',
  '2': [
    {
      '1': 'kind',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeMatchKind',
      '10': 'kind'
    },
    {'1': 'value', '3': 2, '4': 1, '5': 9, '10': 'value'},
  ],
};

/// Descriptor for `RuntimePathMatchKey`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePathMatchKeyDescriptor = $convert.base64Decode(
    'ChNSdW50aW1lUGF0aE1hdGNoS2V5EjEKBGtpbmQYASABKA4yHS5uZXRwaWxvdC52MS5SdW50aW'
    '1lTWF0Y2hLaW5kUgRraW5kEhQKBXZhbHVlGAIgASgJUgV2YWx1ZQ==');

@$core.Deprecated('Use runtimeProbePolicySnapshotDescriptor instead')
const RuntimeProbePolicySnapshot$json = {
  '1': 'RuntimeProbePolicySnapshot',
  '2': [
    {'1': 'enabled', '3': 1, '4': 1, '5': 8, '10': 'enabled'},
    {
      '1': 'log_level',
      '3': 2,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeLogLevel',
      '10': 'logLevel'
    },
    {
      '1': 'suspect_threshold',
      '3': 3,
      '4': 1,
      '5': 13,
      '10': 'suspectThreshold'
    },
    {'1': 'probe_timeout_ms', '3': 4, '4': 1, '5': 13, '10': 'probeTimeoutMs'},
    {'1': 'probe_expected', '3': 5, '4': 1, '5': 9, '10': 'probeExpected'},
  ],
};

/// Descriptor for `RuntimeProbePolicySnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeProbePolicySnapshotDescriptor = $convert.base64Decode(
    'ChpSdW50aW1lUHJvYmVQb2xpY3lTbmFwc2hvdBIYCgdlbmFibGVkGAEgASgIUgdlbmFibGVkEj'
    'kKCWxvZ19sZXZlbBgCIAEoDjIcLm5ldHBpbG90LnYxLlJ1bnRpbWVMb2dMZXZlbFIIbG9nTGV2'
    'ZWwSKwoRc3VzcGVjdF90aHJlc2hvbGQYAyABKA1SEHN1c3BlY3RUaHJlc2hvbGQSKAoQcHJvYm'
    'VfdGltZW91dF9tcxgEIAEoDVIOcHJvYmVUaW1lb3V0TXMSJQoOcHJvYmVfZXhwZWN0ZWQYBSAB'
    'KAlSDXByb2JlRXhwZWN0ZWQ=');

@$core.Deprecated('Use planRuntimePathsResponseDescriptor instead')
const PlanRuntimePathsResponse$json = {
  '1': 'PlanRuntimePathsResponse',
  '2': [
    {
      '1': 'profile_id',
      '3': 1,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'profileId',
      '17': true
    },
    {
      '1': 'source_state_version',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'sourceStateVersion'
    },
    {
      '1': 'paths',
      '3': 3,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'paths'
    },
    {
      '1': 'source',
      '3': 4,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimePathPlanSource',
      '10': 'source'
    },
    {
      '1': 'match_key',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePathMatchKey',
      '10': 'matchKey'
    },
    {
      '1': 'probe_policy',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeProbePolicySnapshot',
      '10': 'probePolicy'
    },
    {
      '1': 'primary',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'primary'
    },
    {
      '1': 'secondary',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '9': 1,
      '10': 'secondary',
      '17': true
    },
    {'1': 'hedge_delay_ms', '3': 9, '4': 1, '5': 13, '10': 'hedgeDelayMs'},
    {'1': 'confidence_bps', '3': 10, '4': 1, '5': 13, '10': 'confidenceBps'},
    {
      '1': 'reason_code',
      '3': 11,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RoutePlanReasonCode',
      '10': 'reasonCode'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 12,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {
      '1': 'route_plan_generation',
      '3': 13,
      '4': 1,
      '5': 4,
      '10': 'routePlanGeneration'
    },
    {'1': 'graph_generation', '3': 14, '4': 1, '5': 4, '10': 'graphGeneration'},
    {'1': 'graph_sha256', '3': 15, '4': 1, '5': 9, '10': 'graphSha256'},
    {'1': 'policy_sha256', '3': 16, '4': 1, '5': 9, '10': 'policySha256'},
    {
      '1': 'eligible_candidate_count',
      '3': 17,
      '4': 1,
      '5': 13,
      '10': 'eligibleCandidateCount'
    },
    {
      '1': 'network_context_id',
      '3': 18,
      '4': 1,
      '5': 9,
      '10': 'networkContextId'
    },
  ],
  '8': [
    {'1': '_profile_id'},
    {'1': '_secondary'},
  ],
};

/// Descriptor for `PlanRuntimePathsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List planRuntimePathsResponseDescriptor = $convert.base64Decode(
    'ChhQbGFuUnVudGltZVBhdGhzUmVzcG9uc2USIgoKcHJvZmlsZV9pZBgBIAEoCUgAUglwcm9maW'
    'xlSWSIAQESSwoUc291cmNlX3N0YXRlX3ZlcnNpb24YAiABKAsyGS5uZXRwaWxvdC52MS5TdGF0'
    'ZVZlcnNpb25SEnNvdXJjZVN0YXRlVmVyc2lvbhIqCgVwYXRocxgDIAMoCzIULm5ldHBpbG90Ln'
    'YxLlBhdGhSZWZSBXBhdGhzEjoKBnNvdXJjZRgEIAEoDjIiLm5ldHBpbG90LnYxLlJ1bnRpbWVQ'
    'YXRoUGxhblNvdXJjZVIGc291cmNlEj0KCW1hdGNoX2tleRgFIAEoCzIgLm5ldHBpbG90LnYxLl'
    'J1bnRpbWVQYXRoTWF0Y2hLZXlSCG1hdGNoS2V5EkoKDHByb2JlX3BvbGljeRgGIAEoCzInLm5l'
    'dHBpbG90LnYxLlJ1bnRpbWVQcm9iZVBvbGljeVNuYXBzaG90Ugtwcm9iZVBvbGljeRIuCgdwcm'
    'ltYXJ5GAcgASgLMhQubmV0cGlsb3QudjEuUGF0aFJlZlIHcHJpbWFyeRI3CglzZWNvbmRhcnkY'
    'CCABKAsyFC5uZXRwaWxvdC52MS5QYXRoUmVmSAFSCXNlY29uZGFyeYgBARIkCg5oZWRnZV9kZW'
    'xheV9tcxgJIAEoDVIMaGVkZ2VEZWxheU1zEiUKDmNvbmZpZGVuY2VfYnBzGAogASgNUg1jb25m'
    'aWRlbmNlQnBzEkEKC3JlYXNvbl9jb2RlGAsgASgOMiAubmV0cGlsb3QudjEuUm91dGVQbGFuUm'
    'Vhc29uQ29kZVIKcmVhc29uQ29kZRItChN2YWxpZF91bnRpbF91bml4X21zGAwgASgDUhB2YWxp'
    'ZFVudGlsVW5peE1zEjIKFXJvdXRlX3BsYW5fZ2VuZXJhdGlvbhgNIAEoBFITcm91dGVQbGFuR2'
    'VuZXJhdGlvbhIpChBncmFwaF9nZW5lcmF0aW9uGA4gASgEUg9ncmFwaEdlbmVyYXRpb24SIQoM'
    'Z3JhcGhfc2hhMjU2GA8gASgJUgtncmFwaFNoYTI1NhIjCg1wb2xpY3lfc2hhMjU2GBAgASgJUg'
    'xwb2xpY3lTaGEyNTYSOAoYZWxpZ2libGVfY2FuZGlkYXRlX2NvdW50GBEgASgNUhZlbGlnaWJs'
    'ZUNhbmRpZGF0ZUNvdW50EiwKEm5ldHdvcmtfY29udGV4dF9pZBgSIAEoCVIQbmV0d29ya0Nvbn'
    'RleHRJZEINCgtfcHJvZmlsZV9pZEIMCgpfc2Vjb25kYXJ5');

@$core.Deprecated('Use buildRoutePlanSnapshotRequestDescriptor instead')
const BuildRoutePlanSnapshotRequest$json = {
  '1': 'BuildRoutePlanSnapshotRequest',
  '2': [
    {
      '1': 'context',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePathPlanningContext',
      '10': 'context'
    },
  ],
};

/// Descriptor for `BuildRoutePlanSnapshotRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List buildRoutePlanSnapshotRequestDescriptor =
    $convert.base64Decode(
        'Ch1CdWlsZFJvdXRlUGxhblNuYXBzaG90UmVxdWVzdBJBCgdjb250ZXh0GAEgASgLMicubmV0cG'
        'lsb3QudjEuUnVudGltZVBhdGhQbGFubmluZ0NvbnRleHRSB2NvbnRleHQ=');

@$core.Deprecated('Use buildRoutePlanSnapshotResponseDescriptor instead')
const BuildRoutePlanSnapshotResponse$json = {
  '1': 'BuildRoutePlanSnapshotResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'source_state_version',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'sourceStateVersion'
    },
    {
      '1': 'canonical_snapshot_json',
      '3': 3,
      '4': 1,
      '5': 12,
      '10': 'canonicalSnapshotJson'
    },
    {'1': 'generation', '3': 4, '4': 1, '5': 4, '10': 'generation'},
    {'1': 'content_sha256', '3': 5, '4': 1, '5': 9, '10': 'contentSha256'},
    {'1': 'graph_sha256', '3': 6, '4': 1, '5': 9, '10': 'graphSha256'},
    {'1': 'policy_sha256', '3': 7, '4': 1, '5': 9, '10': 'policySha256'},
    {
      '1': 'network_context_id',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'networkContextId'
    },
    {'1': 'plan_count', '3': 9, '4': 1, '5': 13, '10': 'planCount'},
    {
      '1': 'source_plan_count',
      '3': 10,
      '4': 1,
      '5': 13,
      '10': 'sourcePlanCount'
    },
    {
      '1': 'dropped_plan_count',
      '3': 11,
      '4': 1,
      '5': 13,
      '10': 'droppedPlanCount'
    },
    {'1': 'schema_version', '3': 12, '4': 1, '5': 13, '10': 'schemaVersion'},
    {'1': 'graph_generation', '3': 13, '4': 1, '5': 4, '10': 'graphGeneration'},
    {
      '1': 'android_network_generation',
      '3': 14,
      '4': 1,
      '5': 4,
      '10': 'androidNetworkGeneration'
    },
    {
      '1': 'network_generation',
      '3': 15,
      '4': 1,
      '5': 4,
      '10': 'networkGeneration'
    },
  ],
};

/// Descriptor for `BuildRoutePlanSnapshotResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List buildRoutePlanSnapshotResponseDescriptor = $convert.base64Decode(
    'Ch5CdWlsZFJvdXRlUGxhblNuYXBzaG90UmVzcG9uc2USHQoKcHJvZmlsZV9pZBgBIAEoCVIJcH'
    'JvZmlsZUlkEksKFHNvdXJjZV9zdGF0ZV92ZXJzaW9uGAIgASgLMhkubmV0cGlsb3QudjEuU3Rh'
    'dGVWZXJzaW9uUhJzb3VyY2VTdGF0ZVZlcnNpb24SNgoXY2Fub25pY2FsX3NuYXBzaG90X2pzb2'
    '4YAyABKAxSFWNhbm9uaWNhbFNuYXBzaG90SnNvbhIeCgpnZW5lcmF0aW9uGAQgASgEUgpnZW5l'
    'cmF0aW9uEiUKDmNvbnRlbnRfc2hhMjU2GAUgASgJUg1jb250ZW50U2hhMjU2EiEKDGdyYXBoX3'
    'NoYTI1NhgGIAEoCVILZ3JhcGhTaGEyNTYSIwoNcG9saWN5X3NoYTI1NhgHIAEoCVIMcG9saWN5'
    'U2hhMjU2EiwKEm5ldHdvcmtfY29udGV4dF9pZBgIIAEoCVIQbmV0d29ya0NvbnRleHRJZBIdCg'
    'pwbGFuX2NvdW50GAkgASgNUglwbGFuQ291bnQSKgoRc291cmNlX3BsYW5fY291bnQYCiABKA1S'
    'D3NvdXJjZVBsYW5Db3VudBIsChJkcm9wcGVkX3BsYW5fY291bnQYCyABKA1SEGRyb3BwZWRQbG'
    'FuQ291bnQSJQoOc2NoZW1hX3ZlcnNpb24YDCABKA1SDXNjaGVtYVZlcnNpb24SKQoQZ3JhcGhf'
    'Z2VuZXJhdGlvbhgNIAEoBFIPZ3JhcGhHZW5lcmF0aW9uEjwKGmFuZHJvaWRfbmV0d29ya19nZW'
    '5lcmF0aW9uGA4gASgEUhhhbmRyb2lkTmV0d29ya0dlbmVyYXRpb24SLQoSbmV0d29ya19nZW5l'
    'cmF0aW9uGA8gASgEUhFuZXR3b3JrR2VuZXJhdGlvbg==');

@$core.Deprecated('Use executeRequestDescriptor instead')
const ExecuteRequest$json = {
  '1': 'ExecuteRequest',
  '2': [
    {
      '1': 'initialize_core',
      '3': 100,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.InitializeCoreRequest',
      '9': 0,
      '10': 'initializeCore'
    },
    {
      '1': 'flush_core',
      '3': 101,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.FlushCoreRequest',
      '9': 0,
      '10': 'flushCore'
    },
    {
      '1': 'close_core',
      '3': 102,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.CloseCoreRequest',
      '9': 0,
      '10': 'closeCore'
    },
    {
      '1': 'import_profile',
      '3': 103,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ImportProfileRequest',
      '9': 0,
      '10': 'importProfile'
    },
    {
      '1': 'save_profile',
      '3': 104,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SaveProfileRequest',
      '9': 0,
      '10': 'saveProfile'
    },
    {
      '1': 'list_profiles',
      '3': 105,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListProfilesRequest',
      '9': 0,
      '10': 'listProfiles'
    },
    {
      '1': 'activate_profile',
      '3': 106,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivateProfileRequest',
      '9': 0,
      '10': 'activateProfile'
    },
    {
      '1': 'rename_profile',
      '3': 107,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RenameProfileRequest',
      '9': 0,
      '10': 'renameProfile'
    },
    {
      '1': 'delete_profile',
      '3': 108,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DeleteProfileRequest',
      '9': 0,
      '10': 'deleteProfile'
    },
    {
      '1': 'prepare_tunnel_artifact',
      '3': 109,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PrepareTunnelArtifactRequest',
      '9': 0,
      '10': 'prepareTunnelArtifact'
    },
    {
      '1': 'get_runtime_config',
      '3': 110,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeConfigRequest',
      '9': 0,
      '10': 'getRuntimeConfig'
    },
    {
      '1': 'upsert_runtime_policy',
      '3': 111,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UpsertRuntimePolicyRequest',
      '9': 0,
      '10': 'upsertRuntimePolicy'
    },
    {
      '1': 'upsert_rule_overlay',
      '3': 112,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UpsertRuleOverlayRequest',
      '9': 0,
      '10': 'upsertRuleOverlay'
    },
    {
      '1': 'delete_rule_overlay',
      '3': 113,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DeleteRuleOverlayRequest',
      '9': 0,
      '10': 'deleteRuleOverlay'
    },
    {
      '1': 'clear_decision_cache',
      '3': 114,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ClearDecisionCacheRequest',
      '9': 0,
      '10': 'clearDecisionCache'
    },
    {
      '1': 'restore_decision_cache',
      '3': 115,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RestoreDecisionCacheRequest',
      '9': 0,
      '10': 'restoreDecisionCache'
    },
    {
      '1': 'clear_runtime_diagnostics',
      '3': 116,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ClearRuntimeDiagnosticsRequest',
      '9': 0,
      '10': 'clearRuntimeDiagnostics'
    },
    {
      '1': 'report_metric_samples',
      '3': 117,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportMetricSamplesRequest',
      '9': 0,
      '10': 'reportMetricSamples'
    },
    {
      '1': 'report_runtime_observations',
      '3': 118,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportRuntimeObservationsRequest',
      '9': 0,
      '10': 'reportRuntimeObservations'
    },
    {
      '1': 'redact_text',
      '3': 119,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RedactTextRequest',
      '9': 0,
      '10': 'redactText'
    },
    {
      '1': 'query_mutation',
      '3': 120,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.QueryMutationRequest',
      '9': 0,
      '10': 'queryMutation'
    },
    {
      '1': 'list_mutations',
      '3': 121,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListMutationsRequest',
      '9': 0,
      '10': 'listMutations'
    },
    {
      '1': 'reconcile_expired_decision_caches',
      '3': 122,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReconcileExpiredDecisionCachesRequest',
      '9': 0,
      '10': 'reconcileExpiredDecisionCaches'
    },
    {
      '1': 'plan_runtime_paths',
      '3': 123,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PlanRuntimePathsRequest',
      '9': 0,
      '10': 'planRuntimePaths'
    },
    {
      '1': 'get_profile_content',
      '3': 124,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.GetProfileContentRequest',
      '9': 0,
      '10': 'getProfileContent'
    },
    {
      '1': 'put_profile_content',
      '3': 125,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PutProfileContentRequest',
      '9': 0,
      '10': 'putProfileContent'
    },
    {
      '1': 'preview_profile_artifact',
      '3': 126,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PreviewProfileArtifactRequest',
      '9': 0,
      '10': 'previewProfileArtifact'
    },
    {
      '1': 'list_runtime_observations',
      '3': 127,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListRuntimeObservationsRequest',
      '9': 0,
      '10': 'listRuntimeObservations'
    },
    {
      '1': 'list_runtime_metric_samples',
      '3': 128,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListRuntimeMetricSamplesRequest',
      '9': 0,
      '10': 'listRuntimeMetricSamples'
    },
    {
      '1': 'list_runtime_changes',
      '3': 129,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListRuntimeChangesRequest',
      '9': 0,
      '10': 'listRuntimeChanges'
    },
    {
      '1': 'get_profile_detail',
      '3': 130,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.GetProfileDetailRequest',
      '9': 0,
      '10': 'getProfileDetail'
    },
    {
      '1': 'list_built_in_policies',
      '3': 131,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListBuiltInPoliciesRequest',
      '9': 0,
      '10': 'listBuiltInPolicies'
    },
    {
      '1': 'adopt_legacy_routing_policy_authority',
      '3': 132,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AdoptLegacyRoutingPolicyAuthorityRequest',
      '9': 0,
      '10': 'adoptLegacyRoutingPolicyAuthority'
    },
    {
      '1': 'build_route_plan_snapshot',
      '3': 133,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BuildRoutePlanSnapshotRequest',
      '9': 0,
      '10': 'buildRoutePlanSnapshot'
    },
    {
      '1': 'report_ui_heartbeat',
      '3': 200,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportUiHeartbeatRequest',
      '9': 0,
      '10': 'reportUiHeartbeat'
    },
    {
      '1': 'report_ui_session_end',
      '3': 201,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportUiSessionEndRequest',
      '9': 0,
      '10': 'reportUiSessionEnd'
    },
    {
      '1': 'probe_paths',
      '3': 202,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProbePathsRequest',
      '9': 0,
      '10': 'probePaths'
    },
    {
      '1': 'load_ui_preferences',
      '3': 203,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.LoadUiPreferencesRequest',
      '9': 0,
      '10': 'loadUiPreferences'
    },
    {
      '1': 'update_ui_preferences',
      '3': 204,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UpdateUiPreferencesRequest',
      '9': 0,
      '10': 'updateUiPreferences'
    },
    {
      '1': 'apply_tunnel_preferences',
      '3': 205,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ApplyTunnelPreferencesRequest',
      '9': 0,
      '10': 'applyTunnelPreferences'
    },
    {
      '1': 'get_notification_permission_status',
      '3': 206,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.NotificationPermissionStatusRequest',
      '9': 0,
      '10': 'getNotificationPermissionStatus'
    },
    {
      '1': 'ensure_notification_permission',
      '3': 207,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnsureNotificationPermissionRequest',
      '9': 0,
      '10': 'ensureNotificationPermission'
    },
    {
      '1': 'open_app_settings',
      '3': 208,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.OpenSettingsRequest',
      '9': 0,
      '10': 'openAppSettings'
    },
    {
      '1': 'open_battery_optimization_settings',
      '3': 209,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DeferredOperationRequest',
      '9': 0,
      '10': 'openBatteryOptimizationSettings'
    },
    {
      '1': 'export_diagnostics',
      '3': 210,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ExportDiagnosticsRequest',
      '9': 0,
      '10': 'exportDiagnostics'
    },
    {
      '1': 'pick_profile_file',
      '3': 211,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PickProfileFileRequest',
      '9': 0,
      '10': 'pickProfileFile'
    },
    {
      '1': 'start_tunnel',
      '3': 212,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StartTunnelRequest',
      '9': 0,
      '10': 'startTunnel'
    },
    {
      '1': 'stop_tunnel',
      '3': 213,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StopTunnelRequest',
      '9': 0,
      '10': 'stopTunnel'
    },
    {
      '1': 'get_tunnel_status',
      '3': 214,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelStatusRequest',
      '9': 0,
      '10': 'getTunnelStatus'
    },
    {
      '1': 'recover_tunnel_session',
      '3': 215,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RecoverTunnelSessionRequest',
      '9': 0,
      '10': 'recoverTunnelSession'
    },
    {
      '1': 'query_host_command',
      '3': 216,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.QueryHostCommandRequest',
      '9': 0,
      '10': 'queryHostCommand'
    },
    {
      '1': 'list_host_commands',
      '3': 217,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListHostCommandsRequest',
      '9': 0,
      '10': 'listHostCommands'
    },
    {
      '1': 'get_host_diagnostics',
      '3': 218,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostDiagnosticsRequest',
      '9': 0,
      '10': 'getHostDiagnostics'
    },
    {
      '1': 'get_host_snapshot',
      '3': 219,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostSnapshotRequest',
      '9': 0,
      '10': 'getHostSnapshot'
    },
  ],
  '8': [
    {'1': 'operation'},
  ],
};

/// Descriptor for `ExecuteRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List executeRequestDescriptor = $convert.base64Decode(
    'Cg5FeGVjdXRlUmVxdWVzdBJNCg9pbml0aWFsaXplX2NvcmUYZCABKAsyIi5uZXRwaWxvdC52MS'
    '5Jbml0aWFsaXplQ29yZVJlcXVlc3RIAFIOaW5pdGlhbGl6ZUNvcmUSPgoKZmx1c2hfY29yZRhl'
    'IAEoCzIdLm5ldHBpbG90LnYxLkZsdXNoQ29yZVJlcXVlc3RIAFIJZmx1c2hDb3JlEj4KCmNsb3'
    'NlX2NvcmUYZiABKAsyHS5uZXRwaWxvdC52MS5DbG9zZUNvcmVSZXF1ZXN0SABSCWNsb3NlQ29y'
    'ZRJKCg5pbXBvcnRfcHJvZmlsZRhnIAEoCzIhLm5ldHBpbG90LnYxLkltcG9ydFByb2ZpbGVSZX'
    'F1ZXN0SABSDWltcG9ydFByb2ZpbGUSRAoMc2F2ZV9wcm9maWxlGGggASgLMh8ubmV0cGlsb3Qu'
    'djEuU2F2ZVByb2ZpbGVSZXF1ZXN0SABSC3NhdmVQcm9maWxlEkcKDWxpc3RfcHJvZmlsZXMYaS'
    'ABKAsyIC5uZXRwaWxvdC52MS5MaXN0UHJvZmlsZXNSZXF1ZXN0SABSDGxpc3RQcm9maWxlcxJQ'
    'ChBhY3RpdmF0ZV9wcm9maWxlGGogASgLMiMubmV0cGlsb3QudjEuQWN0aXZhdGVQcm9maWxlUm'
    'VxdWVzdEgAUg9hY3RpdmF0ZVByb2ZpbGUSSgoOcmVuYW1lX3Byb2ZpbGUYayABKAsyIS5uZXRw'
    'aWxvdC52MS5SZW5hbWVQcm9maWxlUmVxdWVzdEgAUg1yZW5hbWVQcm9maWxlEkoKDmRlbGV0ZV'
    '9wcm9maWxlGGwgASgLMiEubmV0cGlsb3QudjEuRGVsZXRlUHJvZmlsZVJlcXVlc3RIAFINZGVs'
    'ZXRlUHJvZmlsZRJjChdwcmVwYXJlX3R1bm5lbF9hcnRpZmFjdBhtIAEoCzIpLm5ldHBpbG90Ln'
    'YxLlByZXBhcmVUdW5uZWxBcnRpZmFjdFJlcXVlc3RIAFIVcHJlcGFyZVR1bm5lbEFydGlmYWN0'
    'ElEKEmdldF9ydW50aW1lX2NvbmZpZxhuIAEoCzIhLm5ldHBpbG90LnYxLlJ1bnRpbWVDb25maW'
    'dSZXF1ZXN0SABSEGdldFJ1bnRpbWVDb25maWcSXQoVdXBzZXJ0X3J1bnRpbWVfcG9saWN5GG8g'
    'ASgLMicubmV0cGlsb3QudjEuVXBzZXJ0UnVudGltZVBvbGljeVJlcXVlc3RIAFITdXBzZXJ0Un'
    'VudGltZVBvbGljeRJXChN1cHNlcnRfcnVsZV9vdmVybGF5GHAgASgLMiUubmV0cGlsb3QudjEu'
    'VXBzZXJ0UnVsZU92ZXJsYXlSZXF1ZXN0SABSEXVwc2VydFJ1bGVPdmVybGF5ElcKE2RlbGV0ZV'
    '9ydWxlX292ZXJsYXkYcSABKAsyJS5uZXRwaWxvdC52MS5EZWxldGVSdWxlT3ZlcmxheVJlcXVl'
    'c3RIAFIRZGVsZXRlUnVsZU92ZXJsYXkSWgoUY2xlYXJfZGVjaXNpb25fY2FjaGUYciABKAsyJi'
    '5uZXRwaWxvdC52MS5DbGVhckRlY2lzaW9uQ2FjaGVSZXF1ZXN0SABSEmNsZWFyRGVjaXNpb25D'
    'YWNoZRJgChZyZXN0b3JlX2RlY2lzaW9uX2NhY2hlGHMgASgLMigubmV0cGlsb3QudjEuUmVzdG'
    '9yZURlY2lzaW9uQ2FjaGVSZXF1ZXN0SABSFHJlc3RvcmVEZWNpc2lvbkNhY2hlEmkKGWNsZWFy'
    'X3J1bnRpbWVfZGlhZ25vc3RpY3MYdCABKAsyKy5uZXRwaWxvdC52MS5DbGVhclJ1bnRpbWVEaW'
    'Fnbm9zdGljc1JlcXVlc3RIAFIXY2xlYXJSdW50aW1lRGlhZ25vc3RpY3MSXQoVcmVwb3J0X21l'
    'dHJpY19zYW1wbGVzGHUgASgLMicubmV0cGlsb3QudjEuUmVwb3J0TWV0cmljU2FtcGxlc1JlcX'
    'Vlc3RIAFITcmVwb3J0TWV0cmljU2FtcGxlcxJvChtyZXBvcnRfcnVudGltZV9vYnNlcnZhdGlv'
    'bnMYdiABKAsyLS5uZXRwaWxvdC52MS5SZXBvcnRSdW50aW1lT2JzZXJ2YXRpb25zUmVxdWVzdE'
    'gAUhlyZXBvcnRSdW50aW1lT2JzZXJ2YXRpb25zEkEKC3JlZGFjdF90ZXh0GHcgASgLMh4ubmV0'
    'cGlsb3QudjEuUmVkYWN0VGV4dFJlcXVlc3RIAFIKcmVkYWN0VGV4dBJKCg5xdWVyeV9tdXRhdG'
    'lvbhh4IAEoCzIhLm5ldHBpbG90LnYxLlF1ZXJ5TXV0YXRpb25SZXF1ZXN0SABSDXF1ZXJ5TXV0'
    'YXRpb24SSgoObGlzdF9tdXRhdGlvbnMYeSABKAsyIS5uZXRwaWxvdC52MS5MaXN0TXV0YXRpb2'
    '5zUmVxdWVzdEgAUg1saXN0TXV0YXRpb25zEn8KIXJlY29uY2lsZV9leHBpcmVkX2RlY2lzaW9u'
    'X2NhY2hlcxh6IAEoCzIyLm5ldHBpbG90LnYxLlJlY29uY2lsZUV4cGlyZWREZWNpc2lvbkNhY2'
    'hlc1JlcXVlc3RIAFIecmVjb25jaWxlRXhwaXJlZERlY2lzaW9uQ2FjaGVzElQKEnBsYW5fcnVu'
    'dGltZV9wYXRocxh7IAEoCzIkLm5ldHBpbG90LnYxLlBsYW5SdW50aW1lUGF0aHNSZXF1ZXN0SA'
    'BSEHBsYW5SdW50aW1lUGF0aHMSVwoTZ2V0X3Byb2ZpbGVfY29udGVudBh8IAEoCzIlLm5ldHBp'
    'bG90LnYxLkdldFByb2ZpbGVDb250ZW50UmVxdWVzdEgAUhFnZXRQcm9maWxlQ29udGVudBJXCh'
    'NwdXRfcHJvZmlsZV9jb250ZW50GH0gASgLMiUubmV0cGlsb3QudjEuUHV0UHJvZmlsZUNvbnRl'
    'bnRSZXF1ZXN0SABSEXB1dFByb2ZpbGVDb250ZW50EmYKGHByZXZpZXdfcHJvZmlsZV9hcnRpZm'
    'FjdBh+IAEoCzIqLm5ldHBpbG90LnYxLlByZXZpZXdQcm9maWxlQXJ0aWZhY3RSZXF1ZXN0SABS'
    'FnByZXZpZXdQcm9maWxlQXJ0aWZhY3QSaQoZbGlzdF9ydW50aW1lX29ic2VydmF0aW9ucxh/IA'
    'EoCzIrLm5ldHBpbG90LnYxLkxpc3RSdW50aW1lT2JzZXJ2YXRpb25zUmVxdWVzdEgAUhdsaXN0'
    'UnVudGltZU9ic2VydmF0aW9ucxJuChtsaXN0X3J1bnRpbWVfbWV0cmljX3NhbXBsZXMYgAEgAS'
    'gLMiwubmV0cGlsb3QudjEuTGlzdFJ1bnRpbWVNZXRyaWNTYW1wbGVzUmVxdWVzdEgAUhhsaXN0'
    'UnVudGltZU1ldHJpY1NhbXBsZXMSWwoUbGlzdF9ydW50aW1lX2NoYW5nZXMYgQEgASgLMiYubm'
    'V0cGlsb3QudjEuTGlzdFJ1bnRpbWVDaGFuZ2VzUmVxdWVzdEgAUhJsaXN0UnVudGltZUNoYW5n'
    'ZXMSVQoSZ2V0X3Byb2ZpbGVfZGV0YWlsGIIBIAEoCzIkLm5ldHBpbG90LnYxLkdldFByb2ZpbG'
    'VEZXRhaWxSZXF1ZXN0SABSEGdldFByb2ZpbGVEZXRhaWwSXwoWbGlzdF9idWlsdF9pbl9wb2xp'
    'Y2llcxiDASABKAsyJy5uZXRwaWxvdC52MS5MaXN0QnVpbHRJblBvbGljaWVzUmVxdWVzdEgAUh'
    'NsaXN0QnVpbHRJblBvbGljaWVzEooBCiVhZG9wdF9sZWdhY3lfcm91dGluZ19wb2xpY3lfYXV0'
    'aG9yaXR5GIQBIAEoCzI1Lm5ldHBpbG90LnYxLkFkb3B0TGVnYWN5Um91dGluZ1BvbGljeUF1dG'
    'hvcml0eVJlcXVlc3RIAFIhYWRvcHRMZWdhY3lSb3V0aW5nUG9saWN5QXV0aG9yaXR5EmgKGWJ1'
    'aWxkX3JvdXRlX3BsYW5fc25hcHNob3QYhQEgASgLMioubmV0cGlsb3QudjEuQnVpbGRSb3V0ZV'
    'BsYW5TbmFwc2hvdFJlcXVlc3RIAFIWYnVpbGRSb3V0ZVBsYW5TbmFwc2hvdBJYChNyZXBvcnRf'
    'dWlfaGVhcnRiZWF0GMgBIAEoCzIlLm5ldHBpbG90LnYxLlJlcG9ydFVpSGVhcnRiZWF0UmVxdW'
    'VzdEgAUhFyZXBvcnRVaUhlYXJ0YmVhdBJcChVyZXBvcnRfdWlfc2Vzc2lvbl9lbmQYyQEgASgL'
    'MiYubmV0cGlsb3QudjEuUmVwb3J0VWlTZXNzaW9uRW5kUmVxdWVzdEgAUhJyZXBvcnRVaVNlc3'
    'Npb25FbmQSQgoLcHJvYmVfcGF0aHMYygEgASgLMh4ubmV0cGlsb3QudjEuUHJvYmVQYXRoc1Jl'
    'cXVlc3RIAFIKcHJvYmVQYXRocxJYChNsb2FkX3VpX3ByZWZlcmVuY2VzGMsBIAEoCzIlLm5ldH'
    'BpbG90LnYxLkxvYWRVaVByZWZlcmVuY2VzUmVxdWVzdEgAUhFsb2FkVWlQcmVmZXJlbmNlcxJe'
    'ChV1cGRhdGVfdWlfcHJlZmVyZW5jZXMYzAEgASgLMicubmV0cGlsb3QudjEuVXBkYXRlVWlQcm'
    'VmZXJlbmNlc1JlcXVlc3RIAFITdXBkYXRlVWlQcmVmZXJlbmNlcxJnChhhcHBseV90dW5uZWxf'
    'cHJlZmVyZW5jZXMYzQEgASgLMioubmV0cGlsb3QudjEuQXBwbHlUdW5uZWxQcmVmZXJlbmNlc1'
    'JlcXVlc3RIAFIWYXBwbHlUdW5uZWxQcmVmZXJlbmNlcxKAAQoiZ2V0X25vdGlmaWNhdGlvbl9w'
    'ZXJtaXNzaW9uX3N0YXR1cxjOASABKAsyMC5uZXRwaWxvdC52MS5Ob3RpZmljYXRpb25QZXJtaX'
    'NzaW9uU3RhdHVzUmVxdWVzdEgAUh9nZXROb3RpZmljYXRpb25QZXJtaXNzaW9uU3RhdHVzEnkK'
    'HmVuc3VyZV9ub3RpZmljYXRpb25fcGVybWlzc2lvbhjPASABKAsyMC5uZXRwaWxvdC52MS5Fbn'
    'N1cmVOb3RpZmljYXRpb25QZXJtaXNzaW9uUmVxdWVzdEgAUhxlbnN1cmVOb3RpZmljYXRpb25Q'
    'ZXJtaXNzaW9uEk8KEW9wZW5fYXBwX3NldHRpbmdzGNABIAEoCzIgLm5ldHBpbG90LnYxLk9wZW'
    '5TZXR0aW5nc1JlcXVlc3RIAFIPb3BlbkFwcFNldHRpbmdzEnUKIm9wZW5fYmF0dGVyeV9vcHRp'
    'bWl6YXRpb25fc2V0dGluZ3MY0QEgASgLMiUubmV0cGlsb3QudjEuRGVmZXJyZWRPcGVyYXRpb2'
    '5SZXF1ZXN0SABSH29wZW5CYXR0ZXJ5T3B0aW1pemF0aW9uU2V0dGluZ3MSVwoSZXhwb3J0X2Rp'
    'YWdub3N0aWNzGNIBIAEoCzIlLm5ldHBpbG90LnYxLkV4cG9ydERpYWdub3N0aWNzUmVxdWVzdE'
    'gAUhFleHBvcnREaWFnbm9zdGljcxJSChFwaWNrX3Byb2ZpbGVfZmlsZRjTASABKAsyIy5uZXRw'
    'aWxvdC52MS5QaWNrUHJvZmlsZUZpbGVSZXF1ZXN0SABSD3BpY2tQcm9maWxlRmlsZRJFCgxzdG'
    'FydF90dW5uZWwY1AEgASgLMh8ubmV0cGlsb3QudjEuU3RhcnRUdW5uZWxSZXF1ZXN0SABSC3N0'
    'YXJ0VHVubmVsEkIKC3N0b3BfdHVubmVsGNUBIAEoCzIeLm5ldHBpbG90LnYxLlN0b3BUdW5uZW'
    'xSZXF1ZXN0SABSCnN0b3BUdW5uZWwSTwoRZ2V0X3R1bm5lbF9zdGF0dXMY1gEgASgLMiAubmV0'
    'cGlsb3QudjEuVHVubmVsU3RhdHVzUmVxdWVzdEgAUg9nZXRUdW5uZWxTdGF0dXMSYQoWcmVjb3'
    'Zlcl90dW5uZWxfc2Vzc2lvbhjXASABKAsyKC5uZXRwaWxvdC52MS5SZWNvdmVyVHVubmVsU2Vz'
    'c2lvblJlcXVlc3RIAFIUcmVjb3ZlclR1bm5lbFNlc3Npb24SVQoScXVlcnlfaG9zdF9jb21tYW'
    '5kGNgBIAEoCzIkLm5ldHBpbG90LnYxLlF1ZXJ5SG9zdENvbW1hbmRSZXF1ZXN0SABSEHF1ZXJ5'
    'SG9zdENvbW1hbmQSVQoSbGlzdF9ob3N0X2NvbW1hbmRzGNkBIAEoCzIkLm5ldHBpbG90LnYxLk'
    'xpc3RIb3N0Q29tbWFuZHNSZXF1ZXN0SABSEGxpc3RIb3N0Q29tbWFuZHMSWAoUZ2V0X2hvc3Rf'
    'ZGlhZ25vc3RpY3MY2gEgASgLMiMubmV0cGlsb3QudjEuSG9zdERpYWdub3N0aWNzUmVxdWVzdE'
    'gAUhJnZXRIb3N0RGlhZ25vc3RpY3MSTwoRZ2V0X2hvc3Rfc25hcHNob3QY2wEgASgLMiAubmV0'
    'cGlsb3QudjEuSG9zdFNuYXBzaG90UmVxdWVzdEgAUg9nZXRIb3N0U25hcHNob3RCCwoJb3Blcm'
    'F0aW9u');

@$core.Deprecated('Use executeResponseDescriptor instead')
const ExecuteResponse$json = {
  '1': 'ExecuteResponse',
  '2': [
    {
      '1': 'initialize_core',
      '3': 100,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.CoreLifecycleResponse',
      '9': 0,
      '10': 'initializeCore'
    },
    {
      '1': 'flush_core',
      '3': 101,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.CoreLifecycleResponse',
      '9': 0,
      '10': 'flushCore'
    },
    {
      '1': 'close_core',
      '3': 102,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.CoreLifecycleResponse',
      '9': 0,
      '10': 'closeCore'
    },
    {
      '1': 'import_profile',
      '3': 103,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ImportProfileResponse',
      '9': 0,
      '10': 'importProfile'
    },
    {
      '1': 'save_profile',
      '3': 104,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SaveProfileResponse',
      '9': 0,
      '10': 'saveProfile'
    },
    {
      '1': 'list_profiles',
      '3': 105,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListProfilesResponse',
      '9': 0,
      '10': 'listProfiles'
    },
    {
      '1': 'activate_profile',
      '3': 106,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ActivateProfileResponse',
      '9': 0,
      '10': 'activateProfile'
    },
    {
      '1': 'rename_profile',
      '3': 107,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RenameProfileResponse',
      '9': 0,
      '10': 'renameProfile'
    },
    {
      '1': 'delete_profile',
      '3': 108,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DeleteProfileResponse',
      '9': 0,
      '10': 'deleteProfile'
    },
    {
      '1': 'prepare_tunnel_artifact',
      '3': 109,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PrepareTunnelArtifactResponse',
      '9': 0,
      '10': 'prepareTunnelArtifact'
    },
    {
      '1': 'get_runtime_config',
      '3': 110,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeConfigResponse',
      '9': 0,
      '10': 'getRuntimeConfig'
    },
    {
      '1': 'upsert_runtime_policy',
      '3': 111,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeMutationResponse',
      '9': 0,
      '10': 'upsertRuntimePolicy'
    },
    {
      '1': 'upsert_rule_overlay',
      '3': 112,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeMutationResponse',
      '9': 0,
      '10': 'upsertRuleOverlay'
    },
    {
      '1': 'delete_rule_overlay',
      '3': 113,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeMutationResponse',
      '9': 0,
      '10': 'deleteRuleOverlay'
    },
    {
      '1': 'clear_decision_cache',
      '3': 114,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeMutationResponse',
      '9': 0,
      '10': 'clearDecisionCache'
    },
    {
      '1': 'restore_decision_cache',
      '3': 115,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeMutationResponse',
      '9': 0,
      '10': 'restoreDecisionCache'
    },
    {
      '1': 'clear_runtime_diagnostics',
      '3': 116,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeMutationResponse',
      '9': 0,
      '10': 'clearRuntimeDiagnostics'
    },
    {
      '1': 'report_metric_samples',
      '3': 117,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportMetricSamplesResponse',
      '9': 0,
      '10': 'reportMetricSamples'
    },
    {
      '1': 'report_runtime_observations',
      '3': 118,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportRuntimeObservationsResponse',
      '9': 0,
      '10': 'reportRuntimeObservations'
    },
    {
      '1': 'redact_text',
      '3': 119,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RedactTextResponse',
      '9': 0,
      '10': 'redactText'
    },
    {
      '1': 'query_mutation',
      '3': 120,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.QueryMutationResponse',
      '9': 0,
      '10': 'queryMutation'
    },
    {
      '1': 'list_mutations',
      '3': 121,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListMutationsResponse',
      '9': 0,
      '10': 'listMutations'
    },
    {
      '1': 'reconcile_expired_decision_caches',
      '3': 122,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReconcileExpiredDecisionCachesResponse',
      '9': 0,
      '10': 'reconcileExpiredDecisionCaches'
    },
    {
      '1': 'plan_runtime_paths',
      '3': 123,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PlanRuntimePathsResponse',
      '9': 0,
      '10': 'planRuntimePaths'
    },
    {
      '1': 'get_profile_content',
      '3': 124,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.GetProfileContentResponse',
      '9': 0,
      '10': 'getProfileContent'
    },
    {
      '1': 'put_profile_content',
      '3': 125,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PutProfileContentResponse',
      '9': 0,
      '10': 'putProfileContent'
    },
    {
      '1': 'preview_profile_artifact',
      '3': 126,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PreviewProfileArtifactResponse',
      '9': 0,
      '10': 'previewProfileArtifact'
    },
    {
      '1': 'list_runtime_observations',
      '3': 127,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListRuntimeObservationsResponse',
      '9': 0,
      '10': 'listRuntimeObservations'
    },
    {
      '1': 'list_runtime_metric_samples',
      '3': 128,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListRuntimeMetricSamplesResponse',
      '9': 0,
      '10': 'listRuntimeMetricSamples'
    },
    {
      '1': 'list_runtime_changes',
      '3': 129,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListRuntimeChangesResponse',
      '9': 0,
      '10': 'listRuntimeChanges'
    },
    {
      '1': 'get_profile_detail',
      '3': 130,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.GetProfileDetailResponse',
      '9': 0,
      '10': 'getProfileDetail'
    },
    {
      '1': 'list_built_in_policies',
      '3': 131,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListBuiltInPoliciesResponse',
      '9': 0,
      '10': 'listBuiltInPolicies'
    },
    {
      '1': 'adopt_legacy_routing_policy_authority',
      '3': 132,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.AdoptLegacyRoutingPolicyAuthorityResponse',
      '9': 0,
      '10': 'adoptLegacyRoutingPolicyAuthority'
    },
    {
      '1': 'build_route_plan_snapshot',
      '3': 133,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.BuildRoutePlanSnapshotResponse',
      '9': 0,
      '10': 'buildRoutePlanSnapshot'
    },
    {
      '1': 'report_ui_heartbeat',
      '3': 200,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportUiHeartbeatResponse',
      '9': 0,
      '10': 'reportUiHeartbeat'
    },
    {
      '1': 'report_ui_session_end',
      '3': 201,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportUiSessionEndResponse',
      '9': 0,
      '10': 'reportUiSessionEnd'
    },
    {
      '1': 'probe_paths',
      '3': 202,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProbePathsResponse',
      '9': 0,
      '10': 'probePaths'
    },
    {
      '1': 'load_ui_preferences',
      '3': 203,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.LoadUiPreferencesResponse',
      '9': 0,
      '10': 'loadUiPreferences'
    },
    {
      '1': 'update_ui_preferences',
      '3': 204,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UpdateUiPreferencesResponse',
      '9': 0,
      '10': 'updateUiPreferences'
    },
    {
      '1': 'apply_tunnel_preferences',
      '3': 205,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ApplyTunnelPreferencesResponse',
      '9': 0,
      '10': 'applyTunnelPreferences'
    },
    {
      '1': 'get_notification_permission_status',
      '3': 206,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.NotificationPermissionStatusResponse',
      '9': 0,
      '10': 'getNotificationPermissionStatus'
    },
    {
      '1': 'ensure_notification_permission',
      '3': 207,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnsureNotificationPermissionResponse',
      '9': 0,
      '10': 'ensureNotificationPermission'
    },
    {
      '1': 'open_app_settings',
      '3': 208,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.OpenSettingsResponse',
      '9': 0,
      '10': 'openAppSettings'
    },
    {
      '1': 'open_battery_optimization_settings',
      '3': 209,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DeferredOperationResponse',
      '9': 0,
      '10': 'openBatteryOptimizationSettings'
    },
    {
      '1': 'export_diagnostics',
      '3': 210,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ExportDiagnosticsResponse',
      '9': 0,
      '10': 'exportDiagnostics'
    },
    {
      '1': 'pick_profile_file',
      '3': 211,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PickProfileFileResponse',
      '9': 0,
      '10': 'pickProfileFile'
    },
    {
      '1': 'start_tunnel',
      '3': 212,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StartTunnelResponse',
      '9': 0,
      '10': 'startTunnel'
    },
    {
      '1': 'stop_tunnel',
      '3': 213,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StopTunnelResponse',
      '9': 0,
      '10': 'stopTunnel'
    },
    {
      '1': 'get_tunnel_status',
      '3': 214,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TunnelStatusResponse',
      '9': 0,
      '10': 'getTunnelStatus'
    },
    {
      '1': 'recover_tunnel_session',
      '3': 215,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RecoverTunnelSessionResponse',
      '9': 0,
      '10': 'recoverTunnelSession'
    },
    {
      '1': 'query_host_command',
      '3': 216,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.QueryHostCommandResponse',
      '9': 0,
      '10': 'queryHostCommand'
    },
    {
      '1': 'list_host_commands',
      '3': 217,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListHostCommandsResponse',
      '9': 0,
      '10': 'listHostCommands'
    },
    {
      '1': 'get_host_diagnostics',
      '3': 218,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostDiagnosticsResponse',
      '9': 0,
      '10': 'getHostDiagnostics'
    },
    {
      '1': 'get_host_snapshot',
      '3': 219,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.HostSnapshotResponse',
      '9': 0,
      '10': 'getHostSnapshot'
    },
  ],
  '8': [
    {'1': 'result'},
  ],
};

/// Descriptor for `ExecuteResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List executeResponseDescriptor = $convert.base64Decode(
    'Cg9FeGVjdXRlUmVzcG9uc2USTQoPaW5pdGlhbGl6ZV9jb3JlGGQgASgLMiIubmV0cGlsb3Qudj'
    'EuQ29yZUxpZmVjeWNsZVJlc3BvbnNlSABSDmluaXRpYWxpemVDb3JlEkMKCmZsdXNoX2NvcmUY'
    'ZSABKAsyIi5uZXRwaWxvdC52MS5Db3JlTGlmZWN5Y2xlUmVzcG9uc2VIAFIJZmx1c2hDb3JlEk'
    'MKCmNsb3NlX2NvcmUYZiABKAsyIi5uZXRwaWxvdC52MS5Db3JlTGlmZWN5Y2xlUmVzcG9uc2VI'
    'AFIJY2xvc2VDb3JlEksKDmltcG9ydF9wcm9maWxlGGcgASgLMiIubmV0cGlsb3QudjEuSW1wb3'
    'J0UHJvZmlsZVJlc3BvbnNlSABSDWltcG9ydFByb2ZpbGUSRQoMc2F2ZV9wcm9maWxlGGggASgL'
    'MiAubmV0cGlsb3QudjEuU2F2ZVByb2ZpbGVSZXNwb25zZUgAUgtzYXZlUHJvZmlsZRJICg1saX'
    'N0X3Byb2ZpbGVzGGkgASgLMiEubmV0cGlsb3QudjEuTGlzdFByb2ZpbGVzUmVzcG9uc2VIAFIM'
    'bGlzdFByb2ZpbGVzElEKEGFjdGl2YXRlX3Byb2ZpbGUYaiABKAsyJC5uZXRwaWxvdC52MS5BY3'
    'RpdmF0ZVByb2ZpbGVSZXNwb25zZUgAUg9hY3RpdmF0ZVByb2ZpbGUSSwoOcmVuYW1lX3Byb2Zp'
    'bGUYayABKAsyIi5uZXRwaWxvdC52MS5SZW5hbWVQcm9maWxlUmVzcG9uc2VIAFINcmVuYW1lUH'
    'JvZmlsZRJLCg5kZWxldGVfcHJvZmlsZRhsIAEoCzIiLm5ldHBpbG90LnYxLkRlbGV0ZVByb2Zp'
    'bGVSZXNwb25zZUgAUg1kZWxldGVQcm9maWxlEmQKF3ByZXBhcmVfdHVubmVsX2FydGlmYWN0GG'
    '0gASgLMioubmV0cGlsb3QudjEuUHJlcGFyZVR1bm5lbEFydGlmYWN0UmVzcG9uc2VIAFIVcHJl'
    'cGFyZVR1bm5lbEFydGlmYWN0ElIKEmdldF9ydW50aW1lX2NvbmZpZxhuIAEoCzIiLm5ldHBpbG'
    '90LnYxLlJ1bnRpbWVDb25maWdSZXNwb25zZUgAUhBnZXRSdW50aW1lQ29uZmlnEloKFXVwc2Vy'
    'dF9ydW50aW1lX3BvbGljeRhvIAEoCzIkLm5ldHBpbG90LnYxLlJ1bnRpbWVNdXRhdGlvblJlc3'
    'BvbnNlSABSE3Vwc2VydFJ1bnRpbWVQb2xpY3kSVgoTdXBzZXJ0X3J1bGVfb3ZlcmxheRhwIAEo'
    'CzIkLm5ldHBpbG90LnYxLlJ1bnRpbWVNdXRhdGlvblJlc3BvbnNlSABSEXVwc2VydFJ1bGVPdm'
    'VybGF5ElYKE2RlbGV0ZV9ydWxlX292ZXJsYXkYcSABKAsyJC5uZXRwaWxvdC52MS5SdW50aW1l'
    'TXV0YXRpb25SZXNwb25zZUgAUhFkZWxldGVSdWxlT3ZlcmxheRJYChRjbGVhcl9kZWNpc2lvbl'
    '9jYWNoZRhyIAEoCzIkLm5ldHBpbG90LnYxLlJ1bnRpbWVNdXRhdGlvblJlc3BvbnNlSABSEmNs'
    'ZWFyRGVjaXNpb25DYWNoZRJcChZyZXN0b3JlX2RlY2lzaW9uX2NhY2hlGHMgASgLMiQubmV0cG'
    'lsb3QudjEuUnVudGltZU11dGF0aW9uUmVzcG9uc2VIAFIUcmVzdG9yZURlY2lzaW9uQ2FjaGUS'
    'YgoZY2xlYXJfcnVudGltZV9kaWFnbm9zdGljcxh0IAEoCzIkLm5ldHBpbG90LnYxLlJ1bnRpbW'
    'VNdXRhdGlvblJlc3BvbnNlSABSF2NsZWFyUnVudGltZURpYWdub3N0aWNzEl4KFXJlcG9ydF9t'
    'ZXRyaWNfc2FtcGxlcxh1IAEoCzIoLm5ldHBpbG90LnYxLlJlcG9ydE1ldHJpY1NhbXBsZXNSZX'
    'Nwb25zZUgAUhNyZXBvcnRNZXRyaWNTYW1wbGVzEnAKG3JlcG9ydF9ydW50aW1lX29ic2VydmF0'
    'aW9ucxh2IAEoCzIuLm5ldHBpbG90LnYxLlJlcG9ydFJ1bnRpbWVPYnNlcnZhdGlvbnNSZXNwb2'
    '5zZUgAUhlyZXBvcnRSdW50aW1lT2JzZXJ2YXRpb25zEkIKC3JlZGFjdF90ZXh0GHcgASgLMh8u'
    'bmV0cGlsb3QudjEuUmVkYWN0VGV4dFJlc3BvbnNlSABSCnJlZGFjdFRleHQSSwoOcXVlcnlfbX'
    'V0YXRpb24YeCABKAsyIi5uZXRwaWxvdC52MS5RdWVyeU11dGF0aW9uUmVzcG9uc2VIAFINcXVl'
    'cnlNdXRhdGlvbhJLCg5saXN0X211dGF0aW9ucxh5IAEoCzIiLm5ldHBpbG90LnYxLkxpc3RNdX'
    'RhdGlvbnNSZXNwb25zZUgAUg1saXN0TXV0YXRpb25zEoABCiFyZWNvbmNpbGVfZXhwaXJlZF9k'
    'ZWNpc2lvbl9jYWNoZXMYeiABKAsyMy5uZXRwaWxvdC52MS5SZWNvbmNpbGVFeHBpcmVkRGVjaX'
    'Npb25DYWNoZXNSZXNwb25zZUgAUh5yZWNvbmNpbGVFeHBpcmVkRGVjaXNpb25DYWNoZXMSVQoS'
    'cGxhbl9ydW50aW1lX3BhdGhzGHsgASgLMiUubmV0cGlsb3QudjEuUGxhblJ1bnRpbWVQYXRoc1'
    'Jlc3BvbnNlSABSEHBsYW5SdW50aW1lUGF0aHMSWAoTZ2V0X3Byb2ZpbGVfY29udGVudBh8IAEo'
    'CzImLm5ldHBpbG90LnYxLkdldFByb2ZpbGVDb250ZW50UmVzcG9uc2VIAFIRZ2V0UHJvZmlsZU'
    'NvbnRlbnQSWAoTcHV0X3Byb2ZpbGVfY29udGVudBh9IAEoCzImLm5ldHBpbG90LnYxLlB1dFBy'
    'b2ZpbGVDb250ZW50UmVzcG9uc2VIAFIRcHV0UHJvZmlsZUNvbnRlbnQSZwoYcHJldmlld19wcm'
    '9maWxlX2FydGlmYWN0GH4gASgLMisubmV0cGlsb3QudjEuUHJldmlld1Byb2ZpbGVBcnRpZmFj'
    'dFJlc3BvbnNlSABSFnByZXZpZXdQcm9maWxlQXJ0aWZhY3QSagoZbGlzdF9ydW50aW1lX29ic2'
    'VydmF0aW9ucxh/IAEoCzIsLm5ldHBpbG90LnYxLkxpc3RSdW50aW1lT2JzZXJ2YXRpb25zUmVz'
    'cG9uc2VIAFIXbGlzdFJ1bnRpbWVPYnNlcnZhdGlvbnMSbwobbGlzdF9ydW50aW1lX21ldHJpY1'
    '9zYW1wbGVzGIABIAEoCzItLm5ldHBpbG90LnYxLkxpc3RSdW50aW1lTWV0cmljU2FtcGxlc1Jl'
    'c3BvbnNlSABSGGxpc3RSdW50aW1lTWV0cmljU2FtcGxlcxJcChRsaXN0X3J1bnRpbWVfY2hhbm'
    'dlcxiBASABKAsyJy5uZXRwaWxvdC52MS5MaXN0UnVudGltZUNoYW5nZXNSZXNwb25zZUgAUhJs'
    'aXN0UnVudGltZUNoYW5nZXMSVgoSZ2V0X3Byb2ZpbGVfZGV0YWlsGIIBIAEoCzIlLm5ldHBpbG'
    '90LnYxLkdldFByb2ZpbGVEZXRhaWxSZXNwb25zZUgAUhBnZXRQcm9maWxlRGV0YWlsEmAKFmxp'
    'c3RfYnVpbHRfaW5fcG9saWNpZXMYgwEgASgLMigubmV0cGlsb3QudjEuTGlzdEJ1aWx0SW5Qb2'
    'xpY2llc1Jlc3BvbnNlSABSE2xpc3RCdWlsdEluUG9saWNpZXMSiwEKJWFkb3B0X2xlZ2FjeV9y'
    'b3V0aW5nX3BvbGljeV9hdXRob3JpdHkYhAEgASgLMjYubmV0cGlsb3QudjEuQWRvcHRMZWdhY3'
    'lSb3V0aW5nUG9saWN5QXV0aG9yaXR5UmVzcG9uc2VIAFIhYWRvcHRMZWdhY3lSb3V0aW5nUG9s'
    'aWN5QXV0aG9yaXR5EmkKGWJ1aWxkX3JvdXRlX3BsYW5fc25hcHNob3QYhQEgASgLMisubmV0cG'
    'lsb3QudjEuQnVpbGRSb3V0ZVBsYW5TbmFwc2hvdFJlc3BvbnNlSABSFmJ1aWxkUm91dGVQbGFu'
    'U25hcHNob3QSWQoTcmVwb3J0X3VpX2hlYXJ0YmVhdBjIASABKAsyJi5uZXRwaWxvdC52MS5SZX'
    'BvcnRVaUhlYXJ0YmVhdFJlc3BvbnNlSABSEXJlcG9ydFVpSGVhcnRiZWF0El0KFXJlcG9ydF91'
    'aV9zZXNzaW9uX2VuZBjJASABKAsyJy5uZXRwaWxvdC52MS5SZXBvcnRVaVNlc3Npb25FbmRSZX'
    'Nwb25zZUgAUhJyZXBvcnRVaVNlc3Npb25FbmQSQwoLcHJvYmVfcGF0aHMYygEgASgLMh8ubmV0'
    'cGlsb3QudjEuUHJvYmVQYXRoc1Jlc3BvbnNlSABSCnByb2JlUGF0aHMSWQoTbG9hZF91aV9wcm'
    'VmZXJlbmNlcxjLASABKAsyJi5uZXRwaWxvdC52MS5Mb2FkVWlQcmVmZXJlbmNlc1Jlc3BvbnNl'
    'SABSEWxvYWRVaVByZWZlcmVuY2VzEl8KFXVwZGF0ZV91aV9wcmVmZXJlbmNlcxjMASABKAsyKC'
    '5uZXRwaWxvdC52MS5VcGRhdGVVaVByZWZlcmVuY2VzUmVzcG9uc2VIAFITdXBkYXRlVWlQcmVm'
    'ZXJlbmNlcxJoChhhcHBseV90dW5uZWxfcHJlZmVyZW5jZXMYzQEgASgLMisubmV0cGlsb3Qudj'
    'EuQXBwbHlUdW5uZWxQcmVmZXJlbmNlc1Jlc3BvbnNlSABSFmFwcGx5VHVubmVsUHJlZmVyZW5j'
    'ZXMSgQEKImdldF9ub3RpZmljYXRpb25fcGVybWlzc2lvbl9zdGF0dXMYzgEgASgLMjEubmV0cG'
    'lsb3QudjEuTm90aWZpY2F0aW9uUGVybWlzc2lvblN0YXR1c1Jlc3BvbnNlSABSH2dldE5vdGlm'
    'aWNhdGlvblBlcm1pc3Npb25TdGF0dXMSegoeZW5zdXJlX25vdGlmaWNhdGlvbl9wZXJtaXNzaW'
    '9uGM8BIAEoCzIxLm5ldHBpbG90LnYxLkVuc3VyZU5vdGlmaWNhdGlvblBlcm1pc3Npb25SZXNw'
    'b25zZUgAUhxlbnN1cmVOb3RpZmljYXRpb25QZXJtaXNzaW9uElAKEW9wZW5fYXBwX3NldHRpbm'
    'dzGNABIAEoCzIhLm5ldHBpbG90LnYxLk9wZW5TZXR0aW5nc1Jlc3BvbnNlSABSD29wZW5BcHBT'
    'ZXR0aW5ncxJ2CiJvcGVuX2JhdHRlcnlfb3B0aW1pemF0aW9uX3NldHRpbmdzGNEBIAEoCzImLm'
    '5ldHBpbG90LnYxLkRlZmVycmVkT3BlcmF0aW9uUmVzcG9uc2VIAFIfb3BlbkJhdHRlcnlPcHRp'
    'bWl6YXRpb25TZXR0aW5ncxJYChJleHBvcnRfZGlhZ25vc3RpY3MY0gEgASgLMiYubmV0cGlsb3'
    'QudjEuRXhwb3J0RGlhZ25vc3RpY3NSZXNwb25zZUgAUhFleHBvcnREaWFnbm9zdGljcxJTChFw'
    'aWNrX3Byb2ZpbGVfZmlsZRjTASABKAsyJC5uZXRwaWxvdC52MS5QaWNrUHJvZmlsZUZpbGVSZX'
    'Nwb25zZUgAUg9waWNrUHJvZmlsZUZpbGUSRgoMc3RhcnRfdHVubmVsGNQBIAEoCzIgLm5ldHBp'
    'bG90LnYxLlN0YXJ0VHVubmVsUmVzcG9uc2VIAFILc3RhcnRUdW5uZWwSQwoLc3RvcF90dW5uZW'
    'wY1QEgASgLMh8ubmV0cGlsb3QudjEuU3RvcFR1bm5lbFJlc3BvbnNlSABSCnN0b3BUdW5uZWwS'
    'UAoRZ2V0X3R1bm5lbF9zdGF0dXMY1gEgASgLMiEubmV0cGlsb3QudjEuVHVubmVsU3RhdHVzUm'
    'VzcG9uc2VIAFIPZ2V0VHVubmVsU3RhdHVzEmIKFnJlY292ZXJfdHVubmVsX3Nlc3Npb24Y1wEg'
    'ASgLMikubmV0cGlsb3QudjEuUmVjb3ZlclR1bm5lbFNlc3Npb25SZXNwb25zZUgAUhRyZWNvdm'
    'VyVHVubmVsU2Vzc2lvbhJWChJxdWVyeV9ob3N0X2NvbW1hbmQY2AEgASgLMiUubmV0cGlsb3Qu'
    'djEuUXVlcnlIb3N0Q29tbWFuZFJlc3BvbnNlSABSEHF1ZXJ5SG9zdENvbW1hbmQSVgoSbGlzdF'
    '9ob3N0X2NvbW1hbmRzGNkBIAEoCzIlLm5ldHBpbG90LnYxLkxpc3RIb3N0Q29tbWFuZHNSZXNw'
    'b25zZUgAUhBsaXN0SG9zdENvbW1hbmRzElkKFGdldF9ob3N0X2RpYWdub3N0aWNzGNoBIAEoCz'
    'IkLm5ldHBpbG90LnYxLkhvc3REaWFnbm9zdGljc1Jlc3BvbnNlSABSEmdldEhvc3REaWFnbm9z'
    'dGljcxJQChFnZXRfaG9zdF9zbmFwc2hvdBjbASABKAsyIS5uZXRwaWxvdC52MS5Ib3N0U25hcH'
    'Nob3RSZXNwb25zZUgAUg9nZXRIb3N0U25hcHNob3RCCAoGcmVzdWx0');

@$core.Deprecated('Use requestEnvelopeDescriptor instead')
const RequestEnvelope$json = {
  '1': 'RequestEnvelope',
  '2': [
    {
      '1': 'protocol_version',
      '3': 1,
      '4': 1,
      '5': 13,
      '9': 1,
      '10': 'protocolVersion',
      '17': true
    },
    {
      '1': 'schema_fingerprint',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 2,
      '10': 'schemaFingerprint',
      '17': true
    },
    {
      '1': 'request_id',
      '3': 3,
      '4': 1,
      '5': 9,
      '9': 3,
      '10': 'requestId',
      '17': true
    },
    {
      '1': 'deadline_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '9': 4,
      '10': 'deadlineUnixMs',
      '17': true
    },
    {
      '1': 'mutation_ref',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
    {
      '1': 'trace_context',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TraceContext',
      '10': 'traceContext'
    },
    {
      '1': 'profile_content_lease',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileContentLease',
      '10': 'profileContentLease'
    },
    {
      '1': 'negotiate',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.NegotiateRequest',
      '9': 0,
      '10': 'negotiate'
    },
    {
      '1': 'execute',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ExecuteRequest',
      '9': 0,
      '10': 'execute'
    },
    {
      '1': 'cancel',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.CancelRequest',
      '9': 0,
      '10': 'cancel'
    },
  ],
  '8': [
    {'1': 'request'},
    {'1': '_protocol_version'},
    {'1': '_schema_fingerprint'},
    {'1': '_request_id'},
    {'1': '_deadline_unix_ms'},
  ],
};

/// Descriptor for `RequestEnvelope`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List requestEnvelopeDescriptor = $convert.base64Decode(
    'Cg9SZXF1ZXN0RW52ZWxvcGUSLgoQcHJvdG9jb2xfdmVyc2lvbhgBIAEoDUgBUg9wcm90b2NvbF'
    'ZlcnNpb26IAQESMgoSc2NoZW1hX2ZpbmdlcnByaW50GAIgASgJSAJSEXNjaGVtYUZpbmdlcnBy'
    'aW50iAEBEiIKCnJlcXVlc3RfaWQYAyABKAlIA1IJcmVxdWVzdElkiAEBEi0KEGRlYWRsaW5lX3'
    'VuaXhfbXMYBCABKANIBFIOZGVhZGxpbmVVbml4TXOIAQESOwoMbXV0YXRpb25fcmVmGAUgASgL'
    'MhgubmV0cGlsb3QudjEuTXV0YXRpb25SZWZSC211dGF0aW9uUmVmEj4KDXRyYWNlX2NvbnRleH'
    'QYBiABKAsyGS5uZXRwaWxvdC52MS5UcmFjZUNvbnRleHRSDHRyYWNlQ29udGV4dBJUChVwcm9m'
    'aWxlX2NvbnRlbnRfbGVhc2UYByABKAsyIC5uZXRwaWxvdC52MS5Qcm9maWxlQ29udGVudExlYX'
    'NlUhNwcm9maWxlQ29udGVudExlYXNlEj0KCW5lZ290aWF0ZRgKIAEoCzIdLm5ldHBpbG90LnYx'
    'Lk5lZ290aWF0ZVJlcXVlc3RIAFIJbmVnb3RpYXRlEjcKB2V4ZWN1dGUYCyABKAsyGy5uZXRwaW'
    'xvdC52MS5FeGVjdXRlUmVxdWVzdEgAUgdleGVjdXRlEjQKBmNhbmNlbBgMIAEoCzIaLm5ldHBp'
    'bG90LnYxLkNhbmNlbFJlcXVlc3RIAFIGY2FuY2VsQgkKB3JlcXVlc3RCEwoRX3Byb3RvY29sX3'
    'ZlcnNpb25CFQoTX3NjaGVtYV9maW5nZXJwcmludEINCgtfcmVxdWVzdF9pZEITChFfZGVhZGxp'
    'bmVfdW5peF9tcw==');

@$core.Deprecated('Use responseEnvelopeDescriptor instead')
const ResponseEnvelope$json = {
  '1': 'ResponseEnvelope',
  '2': [
    {
      '1': 'protocol_version',
      '3': 1,
      '4': 1,
      '5': 13,
      '9': 1,
      '10': 'protocolVersion',
      '17': true
    },
    {
      '1': 'schema_fingerprint',
      '3': 2,
      '4': 1,
      '5': 9,
      '9': 2,
      '10': 'schemaFingerprint',
      '17': true
    },
    {
      '1': 'request_id',
      '3': 3,
      '4': 1,
      '5': 9,
      '9': 3,
      '10': 'requestId',
      '17': true
    },
    {
      '1': 'completed_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '9': 4,
      '10': 'completedUnixMs',
      '17': true
    },
    {
      '1': 'trace_context',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TraceContext',
      '10': 'traceContext'
    },
    {
      '1': 'negotiate',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.NegotiateResponse',
      '9': 0,
      '10': 'negotiate'
    },
    {
      '1': 'execute',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ExecuteResponse',
      '9': 0,
      '10': 'execute'
    },
    {
      '1': 'cancel',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.CancelResponse',
      '9': 0,
      '10': 'cancel'
    },
    {
      '1': 'error',
      '3': 13,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StructuredError',
      '9': 0,
      '10': 'error'
    },
  ],
  '8': [
    {'1': 'response'},
    {'1': '_protocol_version'},
    {'1': '_schema_fingerprint'},
    {'1': '_request_id'},
    {'1': '_completed_unix_ms'},
  ],
};

/// Descriptor for `ResponseEnvelope`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List responseEnvelopeDescriptor = $convert.base64Decode(
    'ChBSZXNwb25zZUVudmVsb3BlEi4KEHByb3RvY29sX3ZlcnNpb24YASABKA1IAVIPcHJvdG9jb2'
    'xWZXJzaW9uiAEBEjIKEnNjaGVtYV9maW5nZXJwcmludBgCIAEoCUgCUhFzY2hlbWFGaW5nZXJw'
    'cmludIgBARIiCgpyZXF1ZXN0X2lkGAMgASgJSANSCXJlcXVlc3RJZIgBARIvChFjb21wbGV0ZW'
    'RfdW5peF9tcxgEIAEoA0gEUg9jb21wbGV0ZWRVbml4TXOIAQESPgoNdHJhY2VfY29udGV4dBgF'
    'IAEoCzIZLm5ldHBpbG90LnYxLlRyYWNlQ29udGV4dFIMdHJhY2VDb250ZXh0Ej4KCW5lZ290aW'
    'F0ZRgKIAEoCzIeLm5ldHBpbG90LnYxLk5lZ290aWF0ZVJlc3BvbnNlSABSCW5lZ290aWF0ZRI4'
    'CgdleGVjdXRlGAsgASgLMhwubmV0cGlsb3QudjEuRXhlY3V0ZVJlc3BvbnNlSABSB2V4ZWN1dG'
    'USNQoGY2FuY2VsGAwgASgLMhsubmV0cGlsb3QudjEuQ2FuY2VsUmVzcG9uc2VIAFIGY2FuY2Vs'
    'EjQKBWVycm9yGA0gASgLMhwubmV0cGlsb3QudjEuU3RydWN0dXJlZEVycm9ySABSBWVycm9yQg'
    'oKCHJlc3BvbnNlQhMKEV9wcm90b2NvbF92ZXJzaW9uQhUKE19zY2hlbWFfZmluZ2VycHJpbnRC'
    'DQoLX3JlcXVlc3RfaWRCFAoSX2NvbXBsZXRlZF91bml4X21z');
