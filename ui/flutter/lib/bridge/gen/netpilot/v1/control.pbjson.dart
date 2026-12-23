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
    {'1': 'ROUTE_PLAN_REASON_CODE_TARGET_TRANSFER_PREFERRED', '2': 6},
  ],
};

/// Descriptor for `RoutePlanReasonCode`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List routePlanReasonCodeDescriptor = $convert.base64Decode(
    'ChNSb3V0ZVBsYW5SZWFzb25Db2RlEiYKIlJPVVRFX1BMQU5fUkVBU09OX0NPREVfVU5TUEVDSU'
    'ZJRUQQABIlCiFST1VURV9QTEFOX1JFQVNPTl9DT0RFX0ZJWEVEX1BBVEgQARItCilST1VURV9Q'
    'TEFOX1JFQVNPTl9DT0RFX09OTFlfRUxJR0lCTEVfUEFUSBACEjEKLVJPVVRFX1BMQU5fUkVBU0'
    '9OX0NPREVfSElHSEVTVF9XRUlHSFRFRF9TQ09SRRADEi8KK1JPVVRFX1BMQU5fUkVBU09OX0NP'
    'REVfUFJFRkVSRU5DRV9USUVfQlJFQUsQBBIzCi9ST1VURV9QTEFOX1JFQVNPTl9DT0RFX1BSRV'
    'ZJT1VTX1BMQU5fSFlTVEVSRVNJUxAFEjQKMFJPVVRFX1BMQU5fUkVBU09OX0NPREVfVEFSR0VU'
    'X1RSQU5TRkVSX1BSRUZFUlJFRBAG');

@$core.Deprecated('Use runtimeTemporaryTargetRouteStateDescriptor instead')
const RuntimeTemporaryTargetRouteState$json = {
  '1': 'RuntimeTemporaryTargetRouteState',
  '2': [
    {'1': 'RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE', '2': 1},
    {'1': 'RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED', '2': 2},
    {'1': 'RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_EXPIRED', '2': 3},
    {'1': 'RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_INVALIDATED', '2': 4},
  ],
};

/// Descriptor for `RuntimeTemporaryTargetRouteState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetRouteStateDescriptor = $convert.base64Decode(
    'CiBSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVTdGF0ZRI0CjBSVU5USU1FX1RFTVBPUkFSWV'
    '9UQVJHRVRfUk9VVEVfU1RBVEVfVU5TUEVDSUZJRUQQABIvCitSVU5USU1FX1RFTVBPUkFSWV9U'
    'QVJHRVRfUk9VVEVfU1RBVEVfQUNUSVZFEAESMAosUlVOVElNRV9URU1QT1JBUllfVEFSR0VUX1'
    'JPVVRFX1NUQVRFX1JFVk9LRUQQAhIwCixSVU5USU1FX1RFTVBPUkFSWV9UQVJHRVRfUk9VVEVf'
    'U1RBVEVfRVhQSVJFRBADEjQKMFJVTlRJTUVfVEVNUE9SQVJZX1RBUkdFVF9ST1VURV9TVEFURV'
    '9JTlZBTElEQVRFRBAE');

@$core.Deprecated('Use runtimeTemporaryTargetExecutionStateDescriptor instead')
const RuntimeTemporaryTargetExecutionState$json = {
  '1': 'RuntimeTemporaryTargetExecutionState',
  '2': [
    {'1': 'RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE', '2': 1},
    {'1': 'RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_PENDING_INSTALL', '2': 2},
    {'1': 'RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE', '2': 3},
    {
      '1': 'RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE',
      '2': 4
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetExecutionState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetExecutionStateDescriptor = $convert.base64Decode(
    'CiRSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0RXhlY3V0aW9uU3RhdGUSOAo0UlVOVElNRV9URU1QT1'
    'JBUllfVEFSR0VUX0VYRUNVVElPTl9TVEFURV9VTlNQRUNJRklFRBAAEjgKNFJVTlRJTUVfVEVN'
    'UE9SQVJZX1RBUkdFVF9FWEVDVVRJT05fU1RBVEVfVU5BVkFJTEFCTEUQARI8CjhSVU5USU1FX1'
    'RFTVBPUkFSWV9UQVJHRVRfRVhFQ1VUSU9OX1NUQVRFX1BFTkRJTkdfSU5TVEFMTBACEj0KOVJV'
    'TlRJTUVfVEVNUE9SQVJZX1RBUkdFVF9FWEVDVVRJT05fU1RBVEVfQ09ORklSTUVEX0FDVElWRR'
    'ADEj8KO1JVTlRJTUVfVEVNUE9SQVJZX1RBUkdFVF9FWEVDVVRJT05fU1RBVEVfQ09ORklSTUVE'
    'X0lOQUNUSVZFEAQ=');

@$core.Deprecated('Use runtimePersistentRepairStateDescriptor instead')
const RuntimePersistentRepairState$json = {
  '1': 'RuntimePersistentRepairState',
  '2': [
    {'1': 'RUNTIME_PERSISTENT_REPAIR_STATE_UNSPECIFIED', '2': 0},
    {'1': 'RUNTIME_PERSISTENT_REPAIR_STATE_ENABLED', '2': 1},
    {'1': 'RUNTIME_PERSISTENT_REPAIR_STATE_DISABLED', '2': 2},
    {'1': 'RUNTIME_PERSISTENT_REPAIR_STATE_NEEDS_REVIEW', '2': 3},
    {'1': 'RUNTIME_PERSISTENT_REPAIR_STATE_REVOKED', '2': 4},
  ],
};

/// Descriptor for `RuntimePersistentRepairState`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List runtimePersistentRepairStateDescriptor = $convert.base64Decode(
    'ChxSdW50aW1lUGVyc2lzdGVudFJlcGFpclN0YXRlEi8KK1JVTlRJTUVfUEVSU0lTVEVOVF9SRV'
    'BBSVJfU1RBVEVfVU5TUEVDSUZJRUQQABIrCidSVU5USU1FX1BFUlNJU1RFTlRfUkVQQUlSX1NU'
    'QVRFX0VOQUJMRUQQARIsCihSVU5USU1FX1BFUlNJU1RFTlRfUkVQQUlSX1NUQVRFX0RJU0FCTE'
    'VEEAISMAosUlVOVElNRV9QRVJTSVNURU5UX1JFUEFJUl9TVEFURV9ORUVEU19SRVZJRVcQAxIr'
    'CidSVU5USU1FX1BFUlNJU1RFTlRfUkVQQUlSX1NUQVRFX1JFVk9LRUQQBA==');

@$core.Deprecated('Use enhancementGrantChoiceKindDescriptor instead')
const EnhancementGrantChoiceKind$json = {
  '1': 'EnhancementGrantChoiceKind',
  '2': [
    {'1': 'ENHANCEMENT_GRANT_CHOICE_KIND_UNSPECIFIED', '2': 0},
    {'1': 'ENHANCEMENT_GRANT_CHOICE_KIND_GROUP', '2': 1},
    {'1': 'ENHANCEMENT_GRANT_CHOICE_KIND_RULE', '2': 2},
    {'1': 'ENHANCEMENT_GRANT_CHOICE_KIND_TARGET', '2': 3},
  ],
};

/// Descriptor for `EnhancementGrantChoiceKind`. Decode as a `google.protobuf.EnumDescriptorProto`.
final $typed_data.Uint8List enhancementGrantChoiceKindDescriptor = $convert.base64Decode(
    'ChpFbmhhbmNlbWVudEdyYW50Q2hvaWNlS2luZBItCilFTkhBTkNFTUVOVF9HUkFOVF9DSE9JQ0'
    'VfS0lORF9VTlNQRUNJRklFRBAAEicKI0VOSEFOQ0VNRU5UX0dSQU5UX0NIT0lDRV9LSU5EX0dS'
    'T1VQEAESJgoiRU5IQU5DRU1FTlRfR1JBTlRfQ0hPSUNFX0tJTkRfUlVMRRACEigKJEVOSEFOQ0'
    'VNRU5UX0dSQU5UX0NIT0lDRV9LSU5EX1RBUkdFVBAD');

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
      '1': 'target_clear',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetClearResult',
      '10': 'targetClear'
    },
    {
      '1': 'temporary_target_route',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteMutationResult',
      '10': 'temporaryTargetRoute'
    },
    {
      '1': 'persistent_repair',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairMutationResult',
      '10': 'persistentRepair'
    },
    {
      '1': 'enhancement_grant',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantMutationResult',
      '10': 'enhancementGrant'
    },
    {
      '1': 'enhancement_target_cache',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCacheMutationResult',
      '10': 'enhancementTargetCache'
    },
    {
      '1': 'target_transfer_control',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferControlMutationResult',
      '10': 'targetTransferControl'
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
    'UhJjb21taXR0ZWRQcm9maWxlSWSIAQESSAoMdGFyZ2V0X2NsZWFyGAMgASgLMiUubmV0cGlsb3'
    'QudjEuUnVudGltZVRhcmdldENsZWFyUmVzdWx0Ugt0YXJnZXRDbGVhchJsChZ0ZW1wb3Jhcnlf'
    'dGFyZ2V0X3JvdXRlGAQgASgLMjYubmV0cGlsb3QudjEuUnVudGltZVRlbXBvcmFyeVRhcmdldF'
    'JvdXRlTXV0YXRpb25SZXN1bHRSFHRlbXBvcmFyeVRhcmdldFJvdXRlEl8KEXBlcnNpc3RlbnRf'
    'cmVwYWlyGAUgASgLMjIubmV0cGlsb3QudjEuUnVudGltZVBlcnNpc3RlbnRSZXBhaXJNdXRhdG'
    'lvblJlc3VsdFIQcGVyc2lzdGVudFJlcGFpchJYChFlbmhhbmNlbWVudF9ncmFudBgGIAEoCzIr'
    'Lm5ldHBpbG90LnYxLkVuaGFuY2VtZW50R3JhbnRNdXRhdGlvblJlc3VsdFIQZW5oYW5jZW1lbn'
    'RHcmFudBJyChhlbmhhbmNlbWVudF90YXJnZXRfY2FjaGUYByABKAsyOC5uZXRwaWxvdC52MS5S'
    'dW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNoZU11dGF0aW9uUmVzdWx0UhZlbmhhbmNlbWVudF'
    'RhcmdldENhY2hlEm8KF3RhcmdldF90cmFuc2Zlcl9jb250cm9sGAggASgLMjcubmV0cGlsb3Qu'
    'djEuUnVudGltZVRhcmdldFRyYW5zZmVyQ29udHJvbE11dGF0aW9uUmVzdWx0UhV0YXJnZXRUcm'
    'Fuc2ZlckNvbnRyb2wSQwoOdGVybWluYWxfZXJyb3IYDSABKAsyHC5uZXRwaWxvdC52MS5TdHJ1'
    'Y3R1cmVkRXJyb3JSDXRlcm1pbmFsRXJyb3JCFwoVX2NvbW1pdHRlZF9wcm9maWxlX2lk');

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
    {
      '1': 'receipt_only',
      '3': 7,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'receiptOnly',
      '17': true
    },
  ],
  '8': [
    {'1': '_receipt_only'},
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
    'cHJvdmVuYW5jZRImCgxyZWNlaXB0X29ubHkYByABKAhIAFILcmVjZWlwdE9ubHmIAQFCDwoNX3'
    'JlY2VpcHRfb25seQ==');

@$core.Deprecated('Use runtimeObservationReportReceiptDescriptor instead')
const RuntimeObservationReportReceipt$json = {
  '1': 'RuntimeObservationReportReceipt',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'committed_state_version',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'committedStateVersion'
    },
  ],
};

/// Descriptor for `RuntimeObservationReportReceipt`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeObservationReportReceiptDescriptor =
    $convert.base64Decode(
        'Ch9SdW50aW1lT2JzZXJ2YXRpb25SZXBvcnRSZWNlaXB0Eh0KCnByb2ZpbGVfaWQYASABKAlSCX'
        'Byb2ZpbGVJZBJRChdjb21taXR0ZWRfc3RhdGVfdmVyc2lvbhgCIAEoCzIZLm5ldHBpbG90LnYx'
        'LlN0YXRlVmVyc2lvblIVY29tbWl0dGVkU3RhdGVWZXJzaW9u');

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
    {
      '1': 'receipt',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeObservationReportReceipt',
      '10': 'receipt'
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
    'cHJvdmVuYW5jZRJGCgdyZWNlaXB0GAcgASgLMiwubmV0cGlsb3QudjEuUnVudGltZU9ic2Vydm'
    'F0aW9uUmVwb3J0UmVjZWlwdFIHcmVjZWlwdA==');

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
    {
      '1': 'stable_underlay_sha256',
      '3': 9,
      '4': 1,
      '5': 9,
      '10': 'stableUnderlaySha256'
    },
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
    'cG9jaBgIIAEoBFIKcm91dGVFcG9jaBI0ChZzdGFibGVfdW5kZXJsYXlfc2hhMjU2GAkgASgJUh'
    'RzdGFibGVVbmRlcmxheVNoYTI1Ng==');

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
    {'1': 'additional_hosts', '3': 4, '4': 3, '5': 9, '10': 'additionalHosts'},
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
    'hQbGFubmluZ0NvbnRleHRIAVIHY29udGV4dIgBARIpChBhZGRpdGlvbmFsX2hvc3RzGAQgAygJ'
    'Ug9hZGRpdGlvbmFsSG9zdHNCCwoJX3NuYXBzaG90QgoKCF9jb250ZXh0');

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
    {
      '1': 'additional_plans',
      '3': 19,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeHostPlan',
      '10': 'additionalPlans'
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
    'RleHRJZBJHChBhZGRpdGlvbmFsX3BsYW5zGBMgAygLMhwubmV0cGlsb3QudjEuUnVudGltZUhv'
    'c3RQbGFuUg9hZGRpdGlvbmFsUGxhbnNCDQoLX3Byb2ZpbGVfaWRCDAoKX3NlY29uZGFyeQ==');

@$core.Deprecated('Use runtimeHostPlanDescriptor instead')
const RuntimeHostPlan$json = {
  '1': 'RuntimeHostPlan',
  '2': [
    {'1': 'host', '3': 1, '4': 1, '5': 9, '10': 'host'},
    {
      '1': 'plan',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PlanRuntimePathsResponse',
      '10': 'plan'
    },
  ],
};

/// Descriptor for `RuntimeHostPlan`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeHostPlanDescriptor = $convert.base64Decode(
    'Cg9SdW50aW1lSG9zdFBsYW4SEgoEaG9zdBgBIAEoCVIEaG9zdBI5CgRwbGFuGAIgASgLMiUubm'
    'V0cGlsb3QudjEuUGxhblJ1bnRpbWVQYXRoc1Jlc3BvbnNlUgRwbGFu');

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
    {'1': 'artifact_sha256', '3': 2, '4': 1, '5': 9, '10': 'artifactSha256'},
  ],
};

/// Descriptor for `BuildRoutePlanSnapshotRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List buildRoutePlanSnapshotRequestDescriptor =
    $convert.base64Decode(
        'Ch1CdWlsZFJvdXRlUGxhblNuYXBzaG90UmVxdWVzdBJBCgdjb250ZXh0GAEgASgLMicubmV0cG'
        'lsb3QudjEuUnVudGltZVBhdGhQbGFubmluZ0NvbnRleHRSB2NvbnRleHQSJwoPYXJ0aWZhY3Rf'
        'c2hhMjU2GAIgASgJUg5hcnRpZmFjdFNoYTI1Ng==');

@$core.Deprecated('Use runtimeTargetEventDescriptor instead')
const RuntimeTargetEvent$json = {
  '1': 'RuntimeTargetEvent',
  '2': [
    {'1': 'schema_version', '3': 1, '4': 1, '5': 13, '10': 'schemaVersion'},
    {'1': 'attempt_id', '3': 2, '4': 1, '5': 9, '10': 'attemptId'},
    {'1': 'stage', '3': 3, '4': 1, '5': 9, '10': 'stage'},
    {'1': 'host', '3': 4, '4': 1, '5': 9, '10': 'host'},
    {'1': 'host_source', '3': 5, '4': 1, '5': 9, '10': 'hostSource'},
    {'1': 'host_confidence', '3': 6, '4': 1, '5': 9, '10': 'hostConfidence'},
    {
      '1': 'dns_valid_until_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'dnsValidUntilUnixMs'
    },
    {'1': 'original_ip', '3': 8, '4': 1, '5': 9, '10': 'originalIp'},
    {
      '1': 'destination_is_fake_ip',
      '3': 9,
      '4': 1,
      '5': 8,
      '10': 'destinationIsFakeIp'
    },
    {'1': 'destination_ip', '3': 10, '4': 1, '5': 9, '10': 'destinationIp'},
    {
      '1': 'destination_port',
      '3': 11,
      '4': 1,
      '5': 13,
      '10': 'destinationPort'
    },
    {'1': 'transport', '3': 12, '4': 1, '5': 9, '10': 'transport'},
    {'1': 'inbound_type', '3': 13, '4': 1, '5': 9, '10': 'inboundType'},
    {'1': 'resolution_kind', '3': 14, '4': 1, '5': 9, '10': 'resolutionKind'},
    {'1': 'resolution_mode', '3': 15, '4': 1, '5': 9, '10': 'resolutionMode'},
    {'1': 'rule_fingerprint', '3': 16, '4': 1, '5': 9, '10': 'ruleFingerprint'},
    {'1': 'original_adapter', '3': 17, '4': 1, '5': 9, '10': 'originalAdapter'},
    {'1': 'plan_identity', '3': 18, '4': 1, '5': 9, '10': 'planIdentity'},
    {'1': 'plan_generation', '3': 19, '4': 1, '5': 4, '10': 'planGeneration'},
    {
      '1': 'target_scope_identity',
      '3': 20,
      '4': 1,
      '5': 9,
      '10': 'targetScopeIdentity'
    },
    {
      '1': 'target_scope_epoch',
      '3': 21,
      '4': 1,
      '5': 4,
      '10': 'targetScopeEpoch'
    },
    {'1': 'target_epoch', '3': 22, '4': 1, '5': 4, '10': 'targetEpoch'},
    {
      '1': 'candidate_adapter',
      '3': 23,
      '4': 1,
      '5': 9,
      '10': 'candidateAdapter'
    },
    {'1': 'actual_adapter', '3': 24, '4': 1, '5': 9, '10': 'actualAdapter'},
    {'1': 'adapter_chain', '3': 25, '4': 3, '5': 9, '10': 'adapterChain'},
    {'1': 'started_unix_ns', '3': 26, '4': 1, '5': 3, '10': 'startedUnixNs'},
    {'1': 'observed_unix_ns', '3': 27, '4': 1, '5': 3, '10': 'observedUnixNs'},
    {'1': 'ended_unix_ns', '3': 28, '4': 1, '5': 3, '10': 'endedUnixNs'},
    {'1': 'elapsed_ns', '3': 29, '4': 1, '5': 3, '10': 'elapsedNs'},
    {'1': 'dial_outcome', '3': 30, '4': 1, '5': 9, '10': 'dialOutcome'},
    {'1': 'failure_kind', '3': 31, '4': 1, '5': 9, '10': 'failureKind'},
    {'1': 'context_state', '3': 32, '4': 1, '5': 9, '10': 'contextState'},
    {'1': 'disposition', '3': 33, '4': 1, '5': 9, '10': 'disposition'},
    {
      '1': 'cancellation_reason',
      '3': 34,
      '4': 1,
      '5': 9,
      '10': 'cancellationReason'
    },
    {
      '1': 'connection_close_requested',
      '3': 35,
      '4': 1,
      '5': 8,
      '10': 'connectionCloseRequested'
    },
    {
      '1': 'close_failure_kind',
      '3': 36,
      '4': 1,
      '5': 9,
      '10': 'closeFailureKind'
    },
    {'1': 'identity_omitted', '3': 37, '4': 1, '5': 8, '10': 'identityOmitted'},
    {'1': 'owner_epoch', '3': 38, '4': 1, '5': 9, '10': 'ownerEpoch'},
    {
      '1': 'catalog_identity_sha256',
      '3': 39,
      '4': 1,
      '5': 9,
      '10': 'catalogIdentitySha256'
    },
    {
      '1': 'template_identity_sha256',
      '3': 40,
      '4': 1,
      '5': 9,
      '10': 'templateIdentitySha256'
    },
    {'1': 'rule_space', '3': 41, '4': 1, '5': 9, '10': 'ruleSpace'},
    {'1': 'rule_index', '3': 42, '4': 1, '5': 13, '10': 'ruleIndex'},
    {'1': 'rule_index_known', '3': 43, '4': 1, '5': 8, '10': 'ruleIndexKnown'},
    {'1': 'native_epoch', '3': 44, '4': 1, '5': 4, '10': 'nativeEpoch'},
    {'1': 'rule_revision', '3': 45, '4': 1, '5': 9, '10': 'ruleRevision'},
    {'1': 'proxy_revision', '3': 46, '4': 1, '5': 9, '10': 'proxyRevision'},
    {
      '1': 'route_selection_kind',
      '3': 47,
      '4': 1,
      '5': 9,
      '10': 'routeSelectionKind'
    },
    {
      '1': 'temporary_record_id',
      '3': 48,
      '4': 1,
      '5': 9,
      '10': 'temporaryRecordId'
    },
    {
      '1': 'temporary_record_revision',
      '3': 49,
      '4': 1,
      '5': 4,
      '10': 'temporaryRecordRevision'
    },
    {
      '1': 'temporary_execution_identity_sha256',
      '3': 50,
      '4': 1,
      '5': 9,
      '10': 'temporaryExecutionIdentitySha256'
    },
    {
      '1': 'temporary_routes_epoch',
      '3': 51,
      '4': 1,
      '5': 4,
      '10': 'temporaryRoutesEpoch'
    },
    {
      '1': 'persistent_record_id',
      '3': 52,
      '4': 1,
      '5': 9,
      '10': 'persistentRecordId'
    },
    {
      '1': 'persistent_record_revision',
      '3': 53,
      '4': 1,
      '5': 4,
      '10': 'persistentRecordRevision'
    },
    {
      '1': 'persistent_execution_identity_sha256',
      '3': 54,
      '4': 1,
      '5': 9,
      '10': 'persistentExecutionIdentitySha256'
    },
    {
      '1': 'persistent_routes_epoch',
      '3': 55,
      '4': 1,
      '5': 4,
      '10': 'persistentRoutesEpoch'
    },
    {
      '1': 'transfer_trial_identity_sha256',
      '3': 56,
      '4': 1,
      '5': 9,
      '10': 'transferTrialIdentitySha256'
    },
    {
      '1': 'ordinary_observation',
      '3': 57,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeOrdinaryTargetObservationMetadata',
      '10': 'ordinaryObservation'
    },
    {'1': 'rule_type', '3': 58, '4': 1, '5': 9, '10': 'ruleType'},
    {
      '1': 'rule_provider_name',
      '3': 59,
      '4': 1,
      '5': 9,
      '10': 'ruleProviderName'
    },
    {
      '1': 'rule_provider_revision',
      '3': 60,
      '4': 1,
      '5': 9,
      '10': 'ruleProviderRevision'
    },
  ],
};

/// Descriptor for `RuntimeTargetEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetEventDescriptor = $convert.base64Decode(
    'ChJSdW50aW1lVGFyZ2V0RXZlbnQSJQoOc2NoZW1hX3ZlcnNpb24YASABKA1SDXNjaGVtYVZlcn'
    'Npb24SHQoKYXR0ZW1wdF9pZBgCIAEoCVIJYXR0ZW1wdElkEhQKBXN0YWdlGAMgASgJUgVzdGFn'
    'ZRISCgRob3N0GAQgASgJUgRob3N0Eh8KC2hvc3Rfc291cmNlGAUgASgJUgpob3N0U291cmNlEi'
    'cKD2hvc3RfY29uZmlkZW5jZRgGIAEoCVIOaG9zdENvbmZpZGVuY2USNAoXZG5zX3ZhbGlkX3Vu'
    'dGlsX3VuaXhfbXMYByABKANSE2Ruc1ZhbGlkVW50aWxVbml4TXMSHwoLb3JpZ2luYWxfaXAYCC'
    'ABKAlSCm9yaWdpbmFsSXASMwoWZGVzdGluYXRpb25faXNfZmFrZV9pcBgJIAEoCFITZGVzdGlu'
    'YXRpb25Jc0Zha2VJcBIlCg5kZXN0aW5hdGlvbl9pcBgKIAEoCVINZGVzdGluYXRpb25JcBIpCh'
    'BkZXN0aW5hdGlvbl9wb3J0GAsgASgNUg9kZXN0aW5hdGlvblBvcnQSHAoJdHJhbnNwb3J0GAwg'
    'ASgJUgl0cmFuc3BvcnQSIQoMaW5ib3VuZF90eXBlGA0gASgJUgtpbmJvdW5kVHlwZRInCg9yZX'
    'NvbHV0aW9uX2tpbmQYDiABKAlSDnJlc29sdXRpb25LaW5kEicKD3Jlc29sdXRpb25fbW9kZRgP'
    'IAEoCVIOcmVzb2x1dGlvbk1vZGUSKQoQcnVsZV9maW5nZXJwcmludBgQIAEoCVIPcnVsZUZpbm'
    'dlcnByaW50EikKEG9yaWdpbmFsX2FkYXB0ZXIYESABKAlSD29yaWdpbmFsQWRhcHRlchIjCg1w'
    'bGFuX2lkZW50aXR5GBIgASgJUgxwbGFuSWRlbnRpdHkSJwoPcGxhbl9nZW5lcmF0aW9uGBMgAS'
    'gEUg5wbGFuR2VuZXJhdGlvbhIyChV0YXJnZXRfc2NvcGVfaWRlbnRpdHkYFCABKAlSE3Rhcmdl'
    'dFNjb3BlSWRlbnRpdHkSLAoSdGFyZ2V0X3Njb3BlX2Vwb2NoGBUgASgEUhB0YXJnZXRTY29wZU'
    'Vwb2NoEiEKDHRhcmdldF9lcG9jaBgWIAEoBFILdGFyZ2V0RXBvY2gSKwoRY2FuZGlkYXRlX2Fk'
    'YXB0ZXIYFyABKAlSEGNhbmRpZGF0ZUFkYXB0ZXISJQoOYWN0dWFsX2FkYXB0ZXIYGCABKAlSDW'
    'FjdHVhbEFkYXB0ZXISIwoNYWRhcHRlcl9jaGFpbhgZIAMoCVIMYWRhcHRlckNoYWluEiYKD3N0'
    'YXJ0ZWRfdW5peF9ucxgaIAEoA1INc3RhcnRlZFVuaXhOcxIoChBvYnNlcnZlZF91bml4X25zGB'
    'sgASgDUg5vYnNlcnZlZFVuaXhOcxIiCg1lbmRlZF91bml4X25zGBwgASgDUgtlbmRlZFVuaXhO'
    'cxIdCgplbGFwc2VkX25zGB0gASgDUgllbGFwc2VkTnMSIQoMZGlhbF9vdXRjb21lGB4gASgJUg'
    'tkaWFsT3V0Y29tZRIhCgxmYWlsdXJlX2tpbmQYHyABKAlSC2ZhaWx1cmVLaW5kEiMKDWNvbnRl'
    'eHRfc3RhdGUYICABKAlSDGNvbnRleHRTdGF0ZRIgCgtkaXNwb3NpdGlvbhghIAEoCVILZGlzcG'
    '9zaXRpb24SLwoTY2FuY2VsbGF0aW9uX3JlYXNvbhgiIAEoCVISY2FuY2VsbGF0aW9uUmVhc29u'
    'EjwKGmNvbm5lY3Rpb25fY2xvc2VfcmVxdWVzdGVkGCMgASgIUhhjb25uZWN0aW9uQ2xvc2VSZX'
    'F1ZXN0ZWQSLAoSY2xvc2VfZmFpbHVyZV9raW5kGCQgASgJUhBjbG9zZUZhaWx1cmVLaW5kEikK'
    'EGlkZW50aXR5X29taXR0ZWQYJSABKAhSD2lkZW50aXR5T21pdHRlZBIfCgtvd25lcl9lcG9jaB'
    'gmIAEoCVIKb3duZXJFcG9jaBI2ChdjYXRhbG9nX2lkZW50aXR5X3NoYTI1NhgnIAEoCVIVY2F0'
    'YWxvZ0lkZW50aXR5U2hhMjU2EjgKGHRlbXBsYXRlX2lkZW50aXR5X3NoYTI1NhgoIAEoCVIWdG'
    'VtcGxhdGVJZGVudGl0eVNoYTI1NhIdCgpydWxlX3NwYWNlGCkgASgJUglydWxlU3BhY2USHQoK'
    'cnVsZV9pbmRleBgqIAEoDVIJcnVsZUluZGV4EigKEHJ1bGVfaW5kZXhfa25vd24YKyABKAhSDn'
    'J1bGVJbmRleEtub3duEiEKDG5hdGl2ZV9lcG9jaBgsIAEoBFILbmF0aXZlRXBvY2gSIwoNcnVs'
    'ZV9yZXZpc2lvbhgtIAEoCVIMcnVsZVJldmlzaW9uEiUKDnByb3h5X3JldmlzaW9uGC4gASgJUg'
    '1wcm94eVJldmlzaW9uEjAKFHJvdXRlX3NlbGVjdGlvbl9raW5kGC8gASgJUhJyb3V0ZVNlbGVj'
    'dGlvbktpbmQSLgoTdGVtcG9yYXJ5X3JlY29yZF9pZBgwIAEoCVIRdGVtcG9yYXJ5UmVjb3JkSW'
    'QSOgoZdGVtcG9yYXJ5X3JlY29yZF9yZXZpc2lvbhgxIAEoBFIXdGVtcG9yYXJ5UmVjb3JkUmV2'
    'aXNpb24STQojdGVtcG9yYXJ5X2V4ZWN1dGlvbl9pZGVudGl0eV9zaGEyNTYYMiABKAlSIHRlbX'
    'BvcmFyeUV4ZWN1dGlvbklkZW50aXR5U2hhMjU2EjQKFnRlbXBvcmFyeV9yb3V0ZXNfZXBvY2gY'
    'MyABKARSFHRlbXBvcmFyeVJvdXRlc0Vwb2NoEjAKFHBlcnNpc3RlbnRfcmVjb3JkX2lkGDQgAS'
    'gJUhJwZXJzaXN0ZW50UmVjb3JkSWQSPAoacGVyc2lzdGVudF9yZWNvcmRfcmV2aXNpb24YNSAB'
    'KARSGHBlcnNpc3RlbnRSZWNvcmRSZXZpc2lvbhJPCiRwZXJzaXN0ZW50X2V4ZWN1dGlvbl9pZG'
    'VudGl0eV9zaGEyNTYYNiABKAlSIXBlcnNpc3RlbnRFeGVjdXRpb25JZGVudGl0eVNoYTI1NhI2'
    'ChdwZXJzaXN0ZW50X3JvdXRlc19lcG9jaBg3IAEoBFIVcGVyc2lzdGVudFJvdXRlc0Vwb2NoEk'
    'MKHnRyYW5zZmVyX3RyaWFsX2lkZW50aXR5X3NoYTI1Nhg4IAEoCVIbdHJhbnNmZXJUcmlhbElk'
    'ZW50aXR5U2hhMjU2EmgKFG9yZGluYXJ5X29ic2VydmF0aW9uGDkgASgLMjUubmV0cGlsb3Qudj'
    'EuUnVudGltZU9yZGluYXJ5VGFyZ2V0T2JzZXJ2YXRpb25NZXRhZGF0YVITb3JkaW5hcnlPYnNl'
    'cnZhdGlvbhIbCglydWxlX3R5cGUYOiABKAlSCHJ1bGVUeXBlEiwKEnJ1bGVfcHJvdmlkZXJfbm'
    'FtZRg7IAEoCVIQcnVsZVByb3ZpZGVyTmFtZRI0ChZydWxlX3Byb3ZpZGVyX3JldmlzaW9uGDwg'
    'ASgJUhRydWxlUHJvdmlkZXJSZXZpc2lvbg==');

@$core
    .Deprecated('Use runtimeOrdinaryTargetObservationSourceDescriptor instead')
const RuntimeOrdinaryTargetObservationSource$json = {
  '1': 'RuntimeOrdinaryTargetObservationSource',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'profile_content_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'profileContentSha256'
    },
    {
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'publication',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCachePublication',
      '10': 'publication'
    },
    {
      '1': 'network_context',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeNetworkContextSnapshot',
      '10': 'networkContext'
    },
    {'1': 'dns_context_id', '3': 6, '4': 1, '5': 9, '10': 'dnsContextId'},
    {'1': 'issued_at_unix_ms', '3': 7, '4': 1, '5': 3, '10': 'issuedAtUnixMs'},
    {
      '1': 'valid_until_unix_ms',
      '3': 8,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {'1': 'identity_sha256', '3': 9, '4': 1, '5': 9, '10': 'identitySha256'},
  ],
};

/// Descriptor for `RuntimeOrdinaryTargetObservationSource`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeOrdinaryTargetObservationSourceDescriptor = $convert.base64Decode(
    'CiZSdW50aW1lT3JkaW5hcnlUYXJnZXRPYnNlcnZhdGlvblNvdXJjZRIdCgpwcm9maWxlX2lkGA'
    'EgASgJUglwcm9maWxlSWQSNAoWcHJvZmlsZV9jb250ZW50X3NoYTI1NhgCIAEoCVIUcHJvZmls'
    'ZUNvbnRlbnRTaGEyNTYSNQoWY29uZmlndXJhdGlvbl9yZXZpc2lvbhgDIAEoCVIVY29uZmlndX'
    'JhdGlvblJldmlzaW9uElcKC3B1YmxpY2F0aW9uGAQgASgLMjUubmV0cGlsb3QudjEuUnVudGlt'
    'ZUVuaGFuY2VtZW50VGFyZ2V0Q2FjaGVQdWJsaWNhdGlvblILcHVibGljYXRpb24SUwoPbmV0d2'
    '9ya19jb250ZXh0GAUgASgLMioubmV0cGlsb3QudjEuUnVudGltZU5ldHdvcmtDb250ZXh0U25h'
    'cHNob3RSDm5ldHdvcmtDb250ZXh0EiQKDmRuc19jb250ZXh0X2lkGAYgASgJUgxkbnNDb250ZX'
    'h0SWQSKQoRaXNzdWVkX2F0X3VuaXhfbXMYByABKANSDmlzc3VlZEF0VW5peE1zEi0KE3ZhbGlk'
    'X3VudGlsX3VuaXhfbXMYCCABKANSEHZhbGlkVW50aWxVbml4TXMSJwoPaWRlbnRpdHlfc2hhMj'
    'U2GAkgASgJUg5pZGVudGl0eVNoYTI1Ng==');

@$core.Deprecated(
    'Use runtimeOrdinaryTargetObservationMetadataDescriptor instead')
const RuntimeOrdinaryTargetObservationMetadata$json = {
  '1': 'RuntimeOrdinaryTargetObservationMetadata',
  '2': [
    {
      '1': 'source',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeOrdinaryTargetObservationSource',
      '10': 'source'
    },
    {'1': 'uid', '3': 2, '4': 1, '5': 13, '9': 0, '10': 'uid', '17': true},
    {'1': 'inbound_id', '3': 3, '4': 1, '5': 9, '10': 'inboundId'},
    {'1': 'peer_ip', '3': 4, '4': 1, '5': 9, '10': 'peerIp'},
    {'1': 'peer_port', '3': 5, '4': 1, '5': 13, '10': 'peerPort'},
    {'1': 'sent_bytes', '3': 6, '4': 1, '5': 4, '10': 'sentBytes'},
    {'1': 'received_bytes', '3': 7, '4': 1, '5': 4, '10': 'receivedBytes'},
    {
      '1': 'diagnostic_until_unix_ms',
      '3': 8,
      '4': 1,
      '5': 3,
      '10': 'diagnosticUntilUnixMs'
    },
    {'1': 'matched_datagram', '3': 9, '4': 1, '5': 8, '10': 'matchedDatagram'},
    {
      '1': 'configuration_source_kind',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'configurationSourceKind'
    },
    {
      '1': 'configuration_source_name',
      '3': 11,
      '4': 1,
      '5': 9,
      '10': 'configurationSourceName'
    },
    {
      '1': 'subscription_url_sha256',
      '3': 12,
      '4': 1,
      '5': 9,
      '10': 'subscriptionUrlSha256'
    },
  ],
  '8': [
    {'1': '_uid'},
  ],
};

/// Descriptor for `RuntimeOrdinaryTargetObservationMetadata`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeOrdinaryTargetObservationMetadataDescriptor = $convert.base64Decode(
    'CihSdW50aW1lT3JkaW5hcnlUYXJnZXRPYnNlcnZhdGlvbk1ldGFkYXRhEksKBnNvdXJjZRgBIA'
    'EoCzIzLm5ldHBpbG90LnYxLlJ1bnRpbWVPcmRpbmFyeVRhcmdldE9ic2VydmF0aW9uU291cmNl'
    'UgZzb3VyY2USFQoDdWlkGAIgASgNSABSA3VpZIgBARIdCgppbmJvdW5kX2lkGAMgASgJUglpbm'
    'JvdW5kSWQSFwoHcGVlcl9pcBgEIAEoCVIGcGVlcklwEhsKCXBlZXJfcG9ydBgFIAEoDVIIcGVl'
    'clBvcnQSHQoKc2VudF9ieXRlcxgGIAEoBFIJc2VudEJ5dGVzEiUKDnJlY2VpdmVkX2J5dGVzGA'
    'cgASgEUg1yZWNlaXZlZEJ5dGVzEjcKGGRpYWdub3N0aWNfdW50aWxfdW5peF9tcxgIIAEoA1IV'
    'ZGlhZ25vc3RpY1VudGlsVW5peE1zEikKEG1hdGNoZWRfZGF0YWdyYW0YCSABKAhSD21hdGNoZW'
    'REYXRhZ3JhbRI6Chljb25maWd1cmF0aW9uX3NvdXJjZV9raW5kGAogASgJUhdjb25maWd1cmF0'
    'aW9uU291cmNlS2luZBI6Chljb25maWd1cmF0aW9uX3NvdXJjZV9uYW1lGAsgASgJUhdjb25maW'
    'd1cmF0aW9uU291cmNlTmFtZRI2ChdzdWJzY3JpcHRpb25fdXJsX3NoYTI1NhgMIAEoCVIVc3Vi'
    'c2NyaXB0aW9uVXJsU2hhMjU2QgYKBF91aWQ=');

@$core.Deprecated('Use runtimeTargetIdentityDescriptor instead')
const RuntimeTargetIdentity$json = {
  '1': 'RuntimeTargetIdentity',
  '2': [
    {'1': 'kind', '3': 1, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'value', '3': 2, '4': 1, '5': 9, '10': 'value'},
    {'1': 'port', '3': 3, '4': 1, '5': 13, '10': 'port'},
    {'1': 'protocol', '3': 4, '4': 1, '5': 9, '10': 'protocol'},
    {'1': 'family', '3': 5, '4': 1, '5': 9, '10': 'family'},
  ],
};

/// Descriptor for `RuntimeTargetIdentity`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetIdentityDescriptor = $convert.base64Decode(
    'ChVSdW50aW1lVGFyZ2V0SWRlbnRpdHkSEgoEa2luZBgBIAEoCVIEa2luZBIUCgV2YWx1ZRgCIA'
    'EoCVIFdmFsdWUSEgoEcG9ydBgDIAEoDVIEcG9ydBIaCghwcm90b2NvbBgEIAEoCVIIcHJvdG9j'
    'b2wSFgoGZmFtaWx5GAUgASgJUgZmYW1pbHk=');

@$core.Deprecated('Use runtimeTargetEventReceiptDescriptor instead')
const RuntimeTargetEventReceipt$json = {
  '1': 'RuntimeTargetEventReceipt',
  '2': [
    {'1': 'attempt_id', '3': 1, '4': 1, '5': 9, '10': 'attemptId'},
    {'1': 'stage', '3': 2, '4': 1, '5': 9, '10': 'stage'},
    {'1': 'disposition', '3': 3, '4': 1, '5': 9, '10': 'disposition'},
    {'1': 'reason_code', '3': 4, '4': 1, '5': 9, '10': 'reasonCode'},
    {
      '1': 'target',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {
      '1': 'producer_target_epoch',
      '3': 6,
      '4': 1,
      '5': 4,
      '10': 'producerTargetEpoch'
    },
    {
      '1': 'accepted_target_epoch',
      '3': 7,
      '4': 1,
      '5': 4,
      '10': 'acceptedTargetEpoch'
    },
  ],
};

/// Descriptor for `RuntimeTargetEventReceipt`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetEventReceiptDescriptor = $convert.base64Decode(
    'ChlSdW50aW1lVGFyZ2V0RXZlbnRSZWNlaXB0Eh0KCmF0dGVtcHRfaWQYASABKAlSCWF0dGVtcH'
    'RJZBIUCgVzdGFnZRgCIAEoCVIFc3RhZ2USIAoLZGlzcG9zaXRpb24YAyABKAlSC2Rpc3Bvc2l0'
    'aW9uEh8KC3JlYXNvbl9jb2RlGAQgASgJUgpyZWFzb25Db2RlEjoKBnRhcmdldBgFIAEoCzIiLm'
    '5ldHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRJZGVudGl0eVIGdGFyZ2V0EjIKFXByb2R1Y2VyX3Rh'
    'cmdldF9lcG9jaBgGIAEoBFITcHJvZHVjZXJUYXJnZXRFcG9jaBIyChVhY2NlcHRlZF90YXJnZX'
    'RfZXBvY2gYByABKARSE2FjY2VwdGVkVGFyZ2V0RXBvY2g=');

@$core.Deprecated('Use reportRuntimeTargetEvidenceRequestDescriptor instead')
const ReportRuntimeTargetEvidenceRequest$json = {
  '1': 'ReportRuntimeTargetEvidenceRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'evidence_batch_id', '3': 2, '4': 1, '5': 9, '10': 'evidenceBatchId'},
    {
      '1': 'provenance',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProvenance',
      '10': 'provenance'
    },
    {
      '1': 'network_context',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeNetworkContextSnapshot',
      '10': 'networkContext'
    },
    {
      '1': 'events',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetEvent',
      '10': 'events'
    },
  ],
};

/// Descriptor for `ReportRuntimeTargetEvidenceRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportRuntimeTargetEvidenceRequestDescriptor = $convert.base64Decode(
    'CiJSZXBvcnRSdW50aW1lVGFyZ2V0RXZpZGVuY2VSZXF1ZXN0Eh0KCnByb2ZpbGVfaWQYASABKA'
    'lSCXByb2ZpbGVJZBIqChFldmlkZW5jZV9iYXRjaF9pZBgCIAEoCVIPZXZpZGVuY2VCYXRjaElk'
    'EkYKCnByb3ZlbmFuY2UYAyABKAsyJi5uZXRwaWxvdC52MS5SdW50aW1lRXZpZGVuY2VQcm92ZW'
    '5hbmNlUgpwcm92ZW5hbmNlElMKD25ldHdvcmtfY29udGV4dBgEIAEoCzIqLm5ldHBpbG90LnYx'
    'LlJ1bnRpbWVOZXR3b3JrQ29udGV4dFNuYXBzaG90Ug5uZXR3b3JrQ29udGV4dBI3CgZldmVudH'
    'MYBSADKAsyHy5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0RXZlbnRSBmV2ZW50cw==');

@$core.Deprecated('Use reportRuntimeTargetEvidenceResponseDescriptor instead')
const ReportRuntimeTargetEvidenceResponse$json = {
  '1': 'ReportRuntimeTargetEvidenceResponse',
  '2': [
    {'1': 'evidence_batch_id', '3': 1, '4': 1, '5': 9, '10': 'evidenceBatchId'},
    {'1': 'accepted_count', '3': 2, '4': 1, '5': 13, '10': 'acceptedCount'},
    {'1': 'duplicate_count', '3': 3, '4': 1, '5': 13, '10': 'duplicateCount'},
    {'1': 'ignored_count', '3': 4, '4': 1, '5': 13, '10': 'ignoredCount'},
    {'1': 'rejected_count', '3': 5, '4': 1, '5': 13, '10': 'rejectedCount'},
    {
      '1': 'receipts',
      '3': 6,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetEventReceipt',
      '10': 'receipts'
    },
    {
      '1': 'source_state_version',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'sourceStateVersion'
    },
    {
      '1': 'configuration_revision',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'scope_identity_sha256',
      '3': 9,
      '4': 1,
      '5': 9,
      '10': 'scopeIdentitySha256'
    },
    {'1': 'scope_epoch', '3': 10, '4': 1, '5': 4, '10': 'scopeEpoch'},
    {
      '1': 'provenance',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProvenance',
      '10': 'provenance'
    },
  ],
};

/// Descriptor for `ReportRuntimeTargetEvidenceResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportRuntimeTargetEvidenceResponseDescriptor = $convert.base64Decode(
    'CiNSZXBvcnRSdW50aW1lVGFyZ2V0RXZpZGVuY2VSZXNwb25zZRIqChFldmlkZW5jZV9iYXRjaF'
    '9pZBgBIAEoCVIPZXZpZGVuY2VCYXRjaElkEiUKDmFjY2VwdGVkX2NvdW50GAIgASgNUg1hY2Nl'
    'cHRlZENvdW50EicKD2R1cGxpY2F0ZV9jb3VudBgDIAEoDVIOZHVwbGljYXRlQ291bnQSIwoNaW'
    'dub3JlZF9jb3VudBgEIAEoDVIMaWdub3JlZENvdW50EiUKDnJlamVjdGVkX2NvdW50GAUgASgN'
    'Ug1yZWplY3RlZENvdW50EkIKCHJlY2VpcHRzGAYgAygLMiYubmV0cGlsb3QudjEuUnVudGltZV'
    'RhcmdldEV2ZW50UmVjZWlwdFIIcmVjZWlwdHMSSwoUc291cmNlX3N0YXRlX3ZlcnNpb24YByAB'
    'KAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcnNpb25SEnNvdXJjZVN0YXRlVmVyc2lvbhI1ChZjb2'
    '5maWd1cmF0aW9uX3JldmlzaW9uGAggASgJUhVjb25maWd1cmF0aW9uUmV2aXNpb24SMgoVc2Nv'
    'cGVfaWRlbnRpdHlfc2hhMjU2GAkgASgJUhNzY29wZUlkZW50aXR5U2hhMjU2Eh8KC3Njb3BlX2'
    'Vwb2NoGAogASgEUgpzY29wZUVwb2NoEkYKCnByb3ZlbmFuY2UYCyABKAsyJi5uZXRwaWxvdC52'
    'MS5SdW50aW1lRXZpZGVuY2VQcm92ZW5hbmNlUgpwcm92ZW5hbmNl');

@$core.Deprecated('Use runtimeTargetAddressFilterDescriptor instead')
const RuntimeTargetAddressFilter$json = {
  '1': 'RuntimeTargetAddressFilter',
  '2': [
    {'1': 'kind', '3': 1, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'value', '3': 2, '4': 1, '5': 9, '10': 'value'},
    {'1': 'port', '3': 3, '4': 1, '5': 13, '10': 'port'},
  ],
};

/// Descriptor for `RuntimeTargetAddressFilter`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetAddressFilterDescriptor =
    $convert.base64Decode(
        'ChpSdW50aW1lVGFyZ2V0QWRkcmVzc0ZpbHRlchISCgRraW5kGAEgASgJUgRraW5kEhQKBXZhbH'
        'VlGAIgASgJUgV2YWx1ZRISCgRwb3J0GAMgASgNUgRwb3J0');

@$core.Deprecated('Use runtimeTargetEvidenceFirstPageDescriptor instead')
const RuntimeTargetEvidenceFirstPage$json = {
  '1': 'RuntimeTargetEvidenceFirstPage',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'target',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'page_size', '3': 3, '4': 1, '5': 13, '10': 'pageSize'},
    {
      '1': 'minimum_state_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'minimumStateVersion'
    },
    {
      '1': 'network_context',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeNetworkContextSnapshot',
      '10': 'networkContext'
    },
    {
      '1': 'address',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetAddressFilter',
      '10': 'address'
    },
  ],
};

/// Descriptor for `RuntimeTargetEvidenceFirstPage`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetEvidenceFirstPageDescriptor = $convert.base64Decode(
    'Ch5SdW50aW1lVGFyZ2V0RXZpZGVuY2VGaXJzdFBhZ2USHQoKcHJvZmlsZV9pZBgBIAEoCVIJcH'
    'JvZmlsZUlkEjoKBnRhcmdldBgCIAEoCzIiLm5ldHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRJZGVu'
    'dGl0eVIGdGFyZ2V0EhsKCXBhZ2Vfc2l6ZRgDIAEoDVIIcGFnZVNpemUSTQoVbWluaW11bV9zdG'
    'F0ZV92ZXJzaW9uGAQgASgLMhkubmV0cGlsb3QudjEuU3RhdGVWZXJzaW9uUhNtaW5pbXVtU3Rh'
    'dGVWZXJzaW9uElMKD25ldHdvcmtfY29udGV4dBgFIAEoCzIqLm5ldHBpbG90LnYxLlJ1bnRpbW'
    'VOZXR3b3JrQ29udGV4dFNuYXBzaG90Ug5uZXR3b3JrQ29udGV4dBJBCgdhZGRyZXNzGAYgASgL'
    'MicubmV0cGlsb3QudjEuUnVudGltZVRhcmdldEFkZHJlc3NGaWx0ZXJSB2FkZHJlc3M=');

@$core.Deprecated('Use readRuntimeTargetEvidenceRequestDescriptor instead')
const ReadRuntimeTargetEvidenceRequest$json = {
  '1': 'ReadRuntimeTargetEvidenceRequest',
  '2': [
    {
      '1': 'first_page',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetEvidenceFirstPage',
      '9': 0,
      '10': 'firstPage'
    },
    {'1': 'page_token', '3': 2, '4': 1, '5': 9, '9': 0, '10': 'pageToken'},
  ],
  '8': [
    {'1': 'selector'},
  ],
};

/// Descriptor for `ReadRuntimeTargetEvidenceRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuntimeTargetEvidenceRequestDescriptor =
    $convert.base64Decode(
        'CiBSZWFkUnVudGltZVRhcmdldEV2aWRlbmNlUmVxdWVzdBJMCgpmaXJzdF9wYWdlGAEgASgLMi'
        'submV0cGlsb3QudjEuUnVudGltZVRhcmdldEV2aWRlbmNlRmlyc3RQYWdlSABSCWZpcnN0UGFn'
        'ZRIfCgpwYWdlX3Rva2VuGAIgASgJSABSCXBhZ2VUb2tlbkIKCghzZWxlY3Rvcg==');

@$core.Deprecated('Use runtimeTargetLearningScopeDescriptor instead')
const RuntimeTargetLearningScope$json = {
  '1': 'RuntimeTargetLearningScope',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'profile_content_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'profileContentSha256'
    },
    {
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {'1': 'policy_sha256', '3': 4, '4': 1, '5': 9, '10': 'policySha256'},
    {'1': 'path_graph_sha256', '3': 5, '4': 1, '5': 9, '10': 'pathGraphSha256'},
    {
      '1': 'network_context_id',
      '3': 6,
      '4': 1,
      '5': 9,
      '10': 'networkContextId'
    },
    {'1': 'dns_context_id', '3': 7, '4': 1, '5': 9, '10': 'dnsContextId'},
    {'1': 'identity_sha256', '3': 8, '4': 1, '5': 9, '10': 'identitySha256'},
    {'1': 'epoch', '3': 9, '4': 1, '5': 4, '10': 'epoch'},
    {
      '1': 'observed_at_unix_ms',
      '3': 10,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeTargetLearningScope`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetLearningScopeDescriptor = $convert.base64Decode(
    'ChpSdW50aW1lVGFyZ2V0TGVhcm5pbmdTY29wZRIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maW'
    'xlSWQSNAoWcHJvZmlsZV9jb250ZW50X3NoYTI1NhgCIAEoCVIUcHJvZmlsZUNvbnRlbnRTaGEy'
    'NTYSNQoWY29uZmlndXJhdGlvbl9yZXZpc2lvbhgDIAEoCVIVY29uZmlndXJhdGlvblJldmlzaW'
    '9uEiMKDXBvbGljeV9zaGEyNTYYBCABKAlSDHBvbGljeVNoYTI1NhIqChFwYXRoX2dyYXBoX3No'
    'YTI1NhgFIAEoCVIPcGF0aEdyYXBoU2hhMjU2EiwKEm5ldHdvcmtfY29udGV4dF9pZBgGIAEoCV'
    'IQbmV0d29ya0NvbnRleHRJZBIkCg5kbnNfY29udGV4dF9pZBgHIAEoCVIMZG5zQ29udGV4dElk'
    'EicKD2lkZW50aXR5X3NoYTI1NhgIIAEoCVIOaWRlbnRpdHlTaGEyNTYSFAoFZXBvY2gYCSABKA'
    'RSBWVwb2NoEi0KE29ic2VydmVkX2F0X3VuaXhfbXMYCiABKANSEG9ic2VydmVkQXRVbml4TXM=');

@$core.Deprecated('Use runtimeTargetRetentionDescriptor instead')
const RuntimeTargetRetention$json = {
  '1': 'RuntimeTargetRetention',
  '2': [
    {'1': 'target_limit', '3': 1, '4': 1, '5': 13, '10': 'targetLimit'},
    {
      '1': 'target_path_limit',
      '3': 2,
      '4': 1,
      '5': 13,
      '10': 'targetPathLimit'
    },
    {
      '1': 'events_per_target_path_limit',
      '3': 3,
      '4': 1,
      '5': 13,
      '10': 'eventsPerTargetPathLimit'
    },
    {'1': 'raw_event_limit', '3': 4, '4': 1, '5': 13, '10': 'rawEventLimit'},
    {
      '1': 'capacity_saturated',
      '3': 5,
      '4': 1,
      '5': 8,
      '10': 'capacitySaturated'
    },
    {'1': 'history_trimmed', '3': 6, '4': 1, '5': 8, '10': 'historyTrimmed'},
    {
      '1': 'raw_retention_saturated',
      '3': 7,
      '4': 1,
      '5': 8,
      '10': 'rawRetentionSaturated'
    },
    {
      '1': 'retained_scope_only',
      '3': 8,
      '4': 1,
      '5': 8,
      '10': 'retainedScopeOnly'
    },
  ],
};

/// Descriptor for `RuntimeTargetRetention`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetRetentionDescriptor = $convert.base64Decode(
    'ChZSdW50aW1lVGFyZ2V0UmV0ZW50aW9uEiEKDHRhcmdldF9saW1pdBgBIAEoDVILdGFyZ2V0TG'
    'ltaXQSKgoRdGFyZ2V0X3BhdGhfbGltaXQYAiABKA1SD3RhcmdldFBhdGhMaW1pdBI+ChxldmVu'
    'dHNfcGVyX3RhcmdldF9wYXRoX2xpbWl0GAMgASgNUhhldmVudHNQZXJUYXJnZXRQYXRoTGltaX'
    'QSJgoPcmF3X2V2ZW50X2xpbWl0GAQgASgNUg1yYXdFdmVudExpbWl0Ei0KEmNhcGFjaXR5X3Nh'
    'dHVyYXRlZBgFIAEoCFIRY2FwYWNpdHlTYXR1cmF0ZWQSJwoPaGlzdG9yeV90cmltbWVkGAYgAS'
    'gIUg5oaXN0b3J5VHJpbW1lZBI2ChdyYXdfcmV0ZW50aW9uX3NhdHVyYXRlZBgHIAEoCFIVcmF3'
    'UmV0ZW50aW9uU2F0dXJhdGVkEi4KE3JldGFpbmVkX3Njb3BlX29ubHkYCCABKAhSEXJldGFpbm'
    'VkU2NvcGVPbmx5');

@$core.Deprecated('Use runtimeTargetSummaryDescriptor instead')
const RuntimeTargetSummary$json = {
  '1': 'RuntimeTargetSummary',
  '2': [
    {
      '1': 'target',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'epoch', '3': 2, '4': 1, '5': 4, '10': 'epoch'},
    {'1': 'issued_at_unix_ms', '3': 3, '4': 1, '5': 3, '10': 'issuedAtUnixMs'},
    {'1': 'last_used_unix_ms', '3': 4, '4': 1, '5': 3, '10': 'lastUsedUnixMs'},
    {
      '1': 'retained_record_count',
      '3': 5,
      '4': 1,
      '5': 13,
      '10': 'retainedRecordCount'
    },
    {
      '1': 'retained_event_count',
      '3': 6,
      '4': 1,
      '5': 13,
      '10': 'retainedEventCount'
    },
    {
      '1': 'recent_result',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetRecentResult',
      '10': 'recentResult'
    },
  ],
};

/// Descriptor for `RuntimeTargetSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetSummaryDescriptor = $convert.base64Decode(
    'ChRSdW50aW1lVGFyZ2V0U3VtbWFyeRI6CgZ0YXJnZXQYASABKAsyIi5uZXRwaWxvdC52MS5SdW'
    '50aW1lVGFyZ2V0SWRlbnRpdHlSBnRhcmdldBIUCgVlcG9jaBgCIAEoBFIFZXBvY2gSKQoRaXNz'
    'dWVkX2F0X3VuaXhfbXMYAyABKANSDmlzc3VlZEF0VW5peE1zEikKEWxhc3RfdXNlZF91bml4X2'
    '1zGAQgASgDUg5sYXN0VXNlZFVuaXhNcxIyChVyZXRhaW5lZF9yZWNvcmRfY291bnQYBSABKA1S'
    'E3JldGFpbmVkUmVjb3JkQ291bnQSMAoUcmV0YWluZWRfZXZlbnRfY291bnQYBiABKA1SEnJldG'
    'FpbmVkRXZlbnRDb3VudBJLCg1yZWNlbnRfcmVzdWx0GAcgASgLMiYubmV0cGlsb3QudjEuUnVu'
    'dGltZVRhcmdldFJlY2VudFJlc3VsdFIMcmVjZW50UmVzdWx0');

@$core.Deprecated('Use runtimeTargetRecentResultDescriptor instead')
const RuntimeTargetRecentResult$json = {
  '1': 'RuntimeTargetRecentResult',
  '2': [
    {
      '1': 'path',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetPath',
      '10': 'path'
    },
    {'1': 'level', '3': 2, '4': 1, '5': 9, '10': 'level'},
    {'1': 'verification_id', '3': 3, '4': 1, '5': 9, '10': 'verificationId'},
    {'1': 'source', '3': 4, '4': 1, '5': 9, '10': 'source'},
    {'1': 'outcome', '3': 5, '4': 1, '5': 9, '10': 'outcome'},
    {'1': 'failure_code', '3': 6, '4': 1, '5': 9, '10': 'failureCode'},
    {
      '1': 'observed_at_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 8,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {'1': 'same_time_count', '3': 9, '4': 1, '5': 13, '10': 'sameTimeCount'},
  ],
};

/// Descriptor for `RuntimeTargetRecentResult`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetRecentResultDescriptor = $convert.base64Decode(
    'ChlSdW50aW1lVGFyZ2V0UmVjZW50UmVzdWx0EjIKBHBhdGgYASABKAsyHi5uZXRwaWxvdC52MS'
    '5SdW50aW1lVGFyZ2V0UGF0aFIEcGF0aBIUCgVsZXZlbBgCIAEoCVIFbGV2ZWwSJwoPdmVyaWZp'
    'Y2F0aW9uX2lkGAMgASgJUg52ZXJpZmljYXRpb25JZBIWCgZzb3VyY2UYBCABKAlSBnNvdXJjZR'
    'IYCgdvdXRjb21lGAUgASgJUgdvdXRjb21lEiEKDGZhaWx1cmVfY29kZRgGIAEoCVILZmFpbHVy'
    'ZUNvZGUSLQoTb2JzZXJ2ZWRfYXRfdW5peF9tcxgHIAEoA1IQb2JzZXJ2ZWRBdFVuaXhNcxItCh'
    'N2YWxpZF91bnRpbF91bml4X21zGAggASgDUhB2YWxpZFVudGlsVW5peE1zEiYKD3NhbWVfdGlt'
    'ZV9jb3VudBgJIAEoDVINc2FtZVRpbWVDb3VudA==');

@$core.Deprecated('Use runtimeTargetPathDescriptor instead')
const RuntimeTargetPath$json = {
  '1': 'RuntimeTargetPath',
  '2': [
    {'1': 'type', '3': 1, '4': 1, '5': 9, '10': 'type'},
    {'1': 'name', '3': 2, '4': 1, '5': 9, '10': 'name'},
    {'1': 'graph_generation', '3': 3, '4': 1, '5': 4, '10': 'graphGeneration'},
  ],
};

/// Descriptor for `RuntimeTargetPath`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetPathDescriptor = $convert.base64Decode(
    'ChFSdW50aW1lVGFyZ2V0UGF0aBISCgR0eXBlGAEgASgJUgR0eXBlEhIKBG5hbWUYAiABKAlSBG'
    '5hbWUSKQoQZ3JhcGhfZ2VuZXJhdGlvbhgDIAEoBFIPZ3JhcGhHZW5lcmF0aW9u');

@$core.Deprecated('Use runtimeTargetLayerSummaryDescriptor instead')
const RuntimeTargetLayerSummary$json = {
  '1': 'RuntimeTargetLayerSummary',
  '2': [
    {'1': 'state', '3': 1, '4': 1, '5': 9, '10': 'state'},
    {'1': 'success_count', '3': 2, '4': 1, '5': 13, '10': 'successCount'},
    {'1': 'failure_count', '3': 3, '4': 1, '5': 13, '10': 'failureCount'},
    {'1': 'unknown_count', '3': 4, '4': 1, '5': 13, '10': 'unknownCount'},
    {'1': 'cancelled_count', '3': 5, '4': 1, '5': 13, '10': 'cancelledCount'},
    {
      '1': 'consecutive_failures',
      '3': 6,
      '4': 1,
      '5': 13,
      '10': 'consecutiveFailures'
    },
    {'1': 'confidence_bps', '3': 7, '4': 1, '5': 13, '10': 'confidenceBps'},
    {'1': 'latency_p50_ms', '3': 8, '4': 1, '5': 13, '10': 'latencyP50Ms'},
    {
      '1': 'last_observed_unix_ms',
      '3': 9,
      '4': 1,
      '5': 3,
      '10': 'lastObservedUnixMs'
    },
    {
      '1': 'cooldown_until_unix_ms',
      '3': 10,
      '4': 1,
      '5': 3,
      '10': 'cooldownUntilUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 11,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeTargetLayerSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetLayerSummaryDescriptor = $convert.base64Decode(
    'ChlSdW50aW1lVGFyZ2V0TGF5ZXJTdW1tYXJ5EhQKBXN0YXRlGAEgASgJUgVzdGF0ZRIjCg1zdW'
    'NjZXNzX2NvdW50GAIgASgNUgxzdWNjZXNzQ291bnQSIwoNZmFpbHVyZV9jb3VudBgDIAEoDVIM'
    'ZmFpbHVyZUNvdW50EiMKDXVua25vd25fY291bnQYBCABKA1SDHVua25vd25Db3VudBInCg9jYW'
    '5jZWxsZWRfY291bnQYBSABKA1SDmNhbmNlbGxlZENvdW50EjEKFGNvbnNlY3V0aXZlX2ZhaWx1'
    'cmVzGAYgASgNUhNjb25zZWN1dGl2ZUZhaWx1cmVzEiUKDmNvbmZpZGVuY2VfYnBzGAcgASgNUg'
    '1jb25maWRlbmNlQnBzEiQKDmxhdGVuY3lfcDUwX21zGAggASgNUgxsYXRlbmN5UDUwTXMSMQoV'
    'bGFzdF9vYnNlcnZlZF91bml4X21zGAkgASgDUhJsYXN0T2JzZXJ2ZWRVbml4TXMSMwoWY29vbG'
    'Rvd25fdW50aWxfdW5peF9tcxgKIAEoA1ITY29vbGRvd25VbnRpbFVuaXhNcxItChN2YWxpZF91'
    'bnRpbF91bml4X21zGAsgASgDUhB2YWxpZFVudGlsVW5peE1z');

@$core.Deprecated('Use runtimeTargetObservationFactDescriptor instead')
const RuntimeTargetObservationFact$json = {
  '1': 'RuntimeTargetObservationFact',
  '2': [
    {'1': 'host_source', '3': 1, '4': 1, '5': 9, '10': 'hostSource'},
    {'1': 'host_confidence', '3': 2, '4': 1, '5': 9, '10': 'hostConfidence'},
    {
      '1': 'dns_valid_until_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '10': 'dnsValidUntilUnixMs'
    },
    {
      '1': 'producer_target_epoch',
      '3': 4,
      '4': 1,
      '5': 4,
      '10': 'producerTargetEpoch'
    },
    {'1': 'plan_generation', '3': 5, '4': 1, '5': 4, '10': 'planGeneration'},
    {
      '1': 'plan_identity_sha256',
      '3': 6,
      '4': 1,
      '5': 9,
      '10': 'planIdentitySha256'
    },
    {'1': 'request_id', '3': 7, '4': 1, '5': 9, '10': 'requestId'},
    {'1': 'attempt_id', '3': 8, '4': 1, '5': 9, '10': 'attemptId'},
    {'1': 'artifact_sha256', '3': 9, '4': 1, '5': 9, '10': 'artifactSha256'},
    {'1': 'source', '3': 10, '4': 1, '5': 9, '10': 'source'},
    {'1': 'outcome', '3': 11, '4': 1, '5': 9, '10': 'outcome'},
    {'1': 'failure_code', '3': 12, '4': 1, '5': 9, '10': 'failureCode'},
    {'1': 'confidence_bps', '3': 13, '4': 1, '5': 13, '10': 'confidenceBps'},
    {
      '1': 'started_at_unix_ms',
      '3': 14,
      '4': 1,
      '5': 3,
      '10': 'startedAtUnixMs'
    },
    {
      '1': 'observed_at_unix_ms',
      '3': 15,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 16,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {'1': 'latency_ms', '3': 17, '4': 1, '5': 13, '10': 'latencyMs'},
    {
      '1': 'core_admitted_target_epoch',
      '3': 18,
      '4': 1,
      '5': 4,
      '10': 'coreAdmittedTargetEpoch'
    },
    {
      '1': 'core_admitted_at_unix_ms',
      '3': 19,
      '4': 1,
      '5': 3,
      '10': 'coreAdmittedAtUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeTargetObservationFact`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetObservationFactDescriptor = $convert.base64Decode(
    'ChxSdW50aW1lVGFyZ2V0T2JzZXJ2YXRpb25GYWN0Eh8KC2hvc3Rfc291cmNlGAEgASgJUgpob3'
    'N0U291cmNlEicKD2hvc3RfY29uZmlkZW5jZRgCIAEoCVIOaG9zdENvbmZpZGVuY2USNAoXZG5z'
    'X3ZhbGlkX3VudGlsX3VuaXhfbXMYAyABKANSE2Ruc1ZhbGlkVW50aWxVbml4TXMSMgoVcHJvZH'
    'VjZXJfdGFyZ2V0X2Vwb2NoGAQgASgEUhNwcm9kdWNlclRhcmdldEVwb2NoEicKD3BsYW5fZ2Vu'
    'ZXJhdGlvbhgFIAEoBFIOcGxhbkdlbmVyYXRpb24SMAoUcGxhbl9pZGVudGl0eV9zaGEyNTYYBi'
    'ABKAlSEnBsYW5JZGVudGl0eVNoYTI1NhIdCgpyZXF1ZXN0X2lkGAcgASgJUglyZXF1ZXN0SWQS'
    'HQoKYXR0ZW1wdF9pZBgIIAEoCVIJYXR0ZW1wdElkEicKD2FydGlmYWN0X3NoYTI1NhgJIAEoCV'
    'IOYXJ0aWZhY3RTaGEyNTYSFgoGc291cmNlGAogASgJUgZzb3VyY2USGAoHb3V0Y29tZRgLIAEo'
    'CVIHb3V0Y29tZRIhCgxmYWlsdXJlX2NvZGUYDCABKAlSC2ZhaWx1cmVDb2RlEiUKDmNvbmZpZG'
    'VuY2VfYnBzGA0gASgNUg1jb25maWRlbmNlQnBzEisKEnN0YXJ0ZWRfYXRfdW5peF9tcxgOIAEo'
    'A1IPc3RhcnRlZEF0VW5peE1zEi0KE29ic2VydmVkX2F0X3VuaXhfbXMYDyABKANSEG9ic2Vydm'
    'VkQXRVbml4TXMSLQoTdmFsaWRfdW50aWxfdW5peF9tcxgQIAEoA1IQdmFsaWRVbnRpbFVuaXhN'
    'cxIdCgpsYXRlbmN5X21zGBEgASgNUglsYXRlbmN5TXMSOwoaY29yZV9hZG1pdHRlZF90YXJnZX'
    'RfZXBvY2gYEiABKARSF2NvcmVBZG1pdHRlZFRhcmdldEVwb2NoEjYKGGNvcmVfYWRtaXR0ZWRf'
    'YXRfdW5peF9tcxgTIAEoA1IUY29yZUFkbWl0dGVkQXRVbml4TXM=');

@$core.Deprecated('Use runtimeTargetEvidenceDetailDescriptor instead')
const RuntimeTargetEvidenceDetail$json = {
  '1': 'RuntimeTargetEvidenceDetail',
  '2': [
    {
      '1': 'path',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetPath',
      '10': 'path'
    },
    {'1': 'level', '3': 2, '4': 1, '5': 9, '10': 'level'},
    {'1': 'verification_id', '3': 3, '4': 1, '5': 9, '10': 'verificationId'},
    {
      '1': 'summary',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetLayerSummary',
      '10': 'summary'
    },
    {
      '1': 'observation',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetObservationFact',
      '10': 'observation'
    },
    {
      '1': 'raw_event',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetEvent',
      '10': 'rawEvent'
    },
    {
      '1': 'discarded_through_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'discardedThroughUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeTargetEvidenceDetail`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetEvidenceDetailDescriptor = $convert.base64Decode(
    'ChtSdW50aW1lVGFyZ2V0RXZpZGVuY2VEZXRhaWwSMgoEcGF0aBgBIAEoCzIeLm5ldHBpbG90Ln'
    'YxLlJ1bnRpbWVUYXJnZXRQYXRoUgRwYXRoEhQKBWxldmVsGAIgASgJUgVsZXZlbBInCg92ZXJp'
    'ZmljYXRpb25faWQYAyABKAlSDnZlcmlmaWNhdGlvbklkEkAKB3N1bW1hcnkYBCABKAsyJi5uZX'
    'RwaWxvdC52MS5SdW50aW1lVGFyZ2V0TGF5ZXJTdW1tYXJ5UgdzdW1tYXJ5EksKC29ic2VydmF0'
    'aW9uGAUgASgLMikubmV0cGlsb3QudjEuUnVudGltZVRhcmdldE9ic2VydmF0aW9uRmFjdFILb2'
    'JzZXJ2YXRpb24SPAoJcmF3X2V2ZW50GAYgASgLMh8ubmV0cGlsb3QudjEuUnVudGltZVRhcmdl'
    'dEV2ZW50UghyYXdFdmVudBI5ChlkaXNjYXJkZWRfdGhyb3VnaF91bml4X21zGAcgASgDUhZkaX'
    'NjYXJkZWRUaHJvdWdoVW5peE1z');

@$core.Deprecated('Use runtimeTargetEvidenceItemDescriptor instead')
const RuntimeTargetEvidenceItem$json = {
  '1': 'RuntimeTargetEvidenceItem',
  '2': [
    {
      '1': 'target',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetSummary',
      '10': 'target'
    },
    {
      '1': 'detail',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetEvidenceDetail',
      '10': 'detail'
    },
    {
      '1': 'transfer',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferEvidence',
      '10': 'transfer'
    },
    {'1': 'observation_only', '3': 4, '4': 1, '5': 8, '10': 'observationOnly'},
    {
      '1': 'observation_source_sha256',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'observationSourceSha256'
    },
  ],
};

/// Descriptor for `RuntimeTargetEvidenceItem`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetEvidenceItemDescriptor = $convert.base64Decode(
    'ChlSdW50aW1lVGFyZ2V0RXZpZGVuY2VJdGVtEjkKBnRhcmdldBgBIAEoCzIhLm5ldHBpbG90Ln'
    'YxLlJ1bnRpbWVUYXJnZXRTdW1tYXJ5UgZ0YXJnZXQSQAoGZGV0YWlsGAIgASgLMigubmV0cGls'
    'b3QudjEuUnVudGltZVRhcmdldEV2aWRlbmNlRGV0YWlsUgZkZXRhaWwSRgoIdHJhbnNmZXIYAy'
    'ABKAsyKi5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0VHJhbnNmZXJFdmlkZW5jZVIIdHJhbnNm'
    'ZXISKQoQb2JzZXJ2YXRpb25fb25seRgEIAEoCFIPb2JzZXJ2YXRpb25Pbmx5EjoKGW9ic2Vydm'
    'F0aW9uX3NvdXJjZV9zaGEyNTYYBSABKAlSF29ic2VydmF0aW9uU291cmNlU2hhMjU2');

@$core.Deprecated('Use runtimeTargetTransferPathSummaryDescriptor instead')
const RuntimeTargetTransferPathSummary$json = {
  '1': 'RuntimeTargetTransferPathSummary',
  '2': [
    {
      '1': 'path',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetPath',
      '10': 'path'
    },
    {'1': 'sample_count', '3': 2, '4': 1, '5': 13, '10': 'sampleCount'},
    {
      '1': 'trial_sample_count',
      '3': 3,
      '4': 1,
      '5': 13,
      '10': 'trialSampleCount'
    },
    {
      '1': 'lower_bytes_per_second',
      '3': 4,
      '4': 1,
      '5': 4,
      '10': 'lowerBytesPerSecond'
    },
    {
      '1': 'upper_bytes_per_second',
      '3': 5,
      '4': 1,
      '5': 4,
      '10': 'upperBytesPerSecond'
    },
    {
      '1': 'first_observed_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'firstObservedUnixMs'
    },
    {
      '1': 'last_observed_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'lastObservedUnixMs'
    },
    {
      '1': 'consistent_identity',
      '3': 8,
      '4': 1,
      '5': 8,
      '10': 'consistentIdentity'
    },
    {'1': 'adapter_chain', '3': 9, '4': 3, '5': 9, '10': 'adapterChain'},
    {
      '1': 'requested_address',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'requestedAddress'
    },
    {
      '1': 'destination_is_fake_ip',
      '3': 11,
      '4': 1,
      '5': 8,
      '10': 'destinationIsFakeIp'
    },
    {
      '1': 'min_sample_duration_ms',
      '3': 12,
      '4': 1,
      '5': 4,
      '10': 'minSampleDurationMs'
    },
    {
      '1': 'max_sample_duration_ms',
      '3': 13,
      '4': 1,
      '5': 4,
      '10': 'maxSampleDurationMs'
    },
  ],
};

/// Descriptor for `RuntimeTargetTransferPathSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetTransferPathSummaryDescriptor = $convert.base64Decode(
    'CiBSdW50aW1lVGFyZ2V0VHJhbnNmZXJQYXRoU3VtbWFyeRIyCgRwYXRoGAEgASgLMh4ubmV0cG'
    'lsb3QudjEuUnVudGltZVRhcmdldFBhdGhSBHBhdGgSIQoMc2FtcGxlX2NvdW50GAIgASgNUgtz'
    'YW1wbGVDb3VudBIsChJ0cmlhbF9zYW1wbGVfY291bnQYAyABKA1SEHRyaWFsU2FtcGxlQ291bn'
    'QSMwoWbG93ZXJfYnl0ZXNfcGVyX3NlY29uZBgEIAEoBFITbG93ZXJCeXRlc1BlclNlY29uZBIz'
    'ChZ1cHBlcl9ieXRlc19wZXJfc2Vjb25kGAUgASgEUhN1cHBlckJ5dGVzUGVyU2Vjb25kEjMKFm'
    'ZpcnN0X29ic2VydmVkX3VuaXhfbXMYBiABKANSE2ZpcnN0T2JzZXJ2ZWRVbml4TXMSMQoVbGFz'
    'dF9vYnNlcnZlZF91bml4X21zGAcgASgDUhJsYXN0T2JzZXJ2ZWRVbml4TXMSLwoTY29uc2lzdG'
    'VudF9pZGVudGl0eRgIIAEoCFISY29uc2lzdGVudElkZW50aXR5EiMKDWFkYXB0ZXJfY2hhaW4Y'
    'CSADKAlSDGFkYXB0ZXJDaGFpbhIrChFyZXF1ZXN0ZWRfYWRkcmVzcxgKIAEoCVIQcmVxdWVzdG'
    'VkQWRkcmVzcxIzChZkZXN0aW5hdGlvbl9pc19mYWtlX2lwGAsgASgIUhNkZXN0aW5hdGlvbklz'
    'RmFrZUlwEjMKFm1pbl9zYW1wbGVfZHVyYXRpb25fbXMYDCABKARSE21pblNhbXBsZUR1cmF0aW'
    '9uTXMSMwoWbWF4X3NhbXBsZV9kdXJhdGlvbl9tcxgNIAEoBFITbWF4U2FtcGxlRHVyYXRpb25N'
    'cw==');

@$core.Deprecated('Use runtimeTargetTransferTrialSummaryDescriptor instead')
const RuntimeTargetTransferTrialSummary$json = {
  '1': 'RuntimeTargetTransferTrialSummary',
  '2': [
    {
      '1': 'baseline',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetPath',
      '10': 'baseline'
    },
    {
      '1': 'candidate',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetPath',
      '10': 'candidate'
    },
    {'1': 'identity_sha256', '3': 3, '4': 1, '5': 9, '10': 'identitySha256'},
    {'1': 'issued_at_unix_ms', '3': 4, '4': 1, '5': 3, '10': 'issuedAtUnixMs'},
    {
      '1': 'valid_until_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {
      '1': 'max_new_connections',
      '3': 6,
      '4': 1,
      '5': 13,
      '10': 'maxNewConnections'
    },
  ],
};

/// Descriptor for `RuntimeTargetTransferTrialSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetTransferTrialSummaryDescriptor = $convert.base64Decode(
    'CiFSdW50aW1lVGFyZ2V0VHJhbnNmZXJUcmlhbFN1bW1hcnkSOgoIYmFzZWxpbmUYASABKAsyHi'
    '5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0UGF0aFIIYmFzZWxpbmUSPAoJY2FuZGlkYXRlGAIg'
    'ASgLMh4ubmV0cGlsb3QudjEuUnVudGltZVRhcmdldFBhdGhSCWNhbmRpZGF0ZRInCg9pZGVudG'
    'l0eV9zaGEyNTYYAyABKAlSDmlkZW50aXR5U2hhMjU2EikKEWlzc3VlZF9hdF91bml4X21zGAQg'
    'ASgDUg5pc3N1ZWRBdFVuaXhNcxItChN2YWxpZF91bnRpbF91bml4X21zGAUgASgDUhB2YWxpZF'
    'VudGlsVW5peE1zEi4KE21heF9uZXdfY29ubmVjdGlvbnMYBiABKA1SEW1heE5ld0Nvbm5lY3Rp'
    'b25z');

@$core.Deprecated('Use runtimeTargetTransferEvidenceDescriptor instead')
const RuntimeTargetTransferEvidence$json = {
  '1': 'RuntimeTargetTransferEvidence',
  '2': [
    {'1': 'rule_fingerprint', '3': 1, '4': 1, '5': 9, '10': 'ruleFingerprint'},
    {'1': 'rule_space', '3': 2, '4': 1, '5': 9, '10': 'ruleSpace'},
    {'1': 'rule_index', '3': 3, '4': 1, '5': 13, '10': 'ruleIndex'},
    {
      '1': 'original_path',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetPath',
      '10': 'originalPath'
    },
    {
      '1': 'created_at_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'createdAtUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {'1': 'state', '3': 7, '4': 1, '5': 9, '10': 'state'},
    {
      '1': 'requested_destination_relation',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'requestedDestinationRelation'
    },
    {
      '1': 'trial',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferTrialSummary',
      '10': 'trial'
    },
    {
      '1': 'paths',
      '3': 10,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferPathSummary',
      '10': 'paths'
    },
    {
      '1': 'review_paths',
      '3': 11,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferPathSummary',
      '10': 'reviewPaths'
    },
    {
      '1': 'review_continuation',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferContinuationSummary',
      '10': 'reviewContinuation'
    },
  ],
};

/// Descriptor for `RuntimeTargetTransferEvidence`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetTransferEvidenceDescriptor = $convert.base64Decode(
    'Ch1SdW50aW1lVGFyZ2V0VHJhbnNmZXJFdmlkZW5jZRIpChBydWxlX2ZpbmdlcnByaW50GAEgAS'
    'gJUg9ydWxlRmluZ2VycHJpbnQSHQoKcnVsZV9zcGFjZRgCIAEoCVIJcnVsZVNwYWNlEh0KCnJ1'
    'bGVfaW5kZXgYAyABKA1SCXJ1bGVJbmRleBJDCg1vcmlnaW5hbF9wYXRoGAQgASgLMh4ubmV0cG'
    'lsb3QudjEuUnVudGltZVRhcmdldFBhdGhSDG9yaWdpbmFsUGF0aBIrChJjcmVhdGVkX2F0X3Vu'
    'aXhfbXMYBSABKANSD2NyZWF0ZWRBdFVuaXhNcxItChN2YWxpZF91bnRpbF91bml4X21zGAYgAS'
    'gDUhB2YWxpZFVudGlsVW5peE1zEhQKBXN0YXRlGAcgASgJUgVzdGF0ZRJECh5yZXF1ZXN0ZWRf'
    'ZGVzdGluYXRpb25fcmVsYXRpb24YCCABKAlSHHJlcXVlc3RlZERlc3RpbmF0aW9uUmVsYXRpb2'
    '4SRAoFdHJpYWwYCSABKAsyLi5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0VHJhbnNmZXJUcmlh'
    'bFN1bW1hcnlSBXRyaWFsEkMKBXBhdGhzGAogAygLMi0ubmV0cGlsb3QudjEuUnVudGltZVRhcm'
    'dldFRyYW5zZmVyUGF0aFN1bW1hcnlSBXBhdGhzElAKDHJldmlld19wYXRocxgLIAMoCzItLm5l'
    'dHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRUcmFuc2ZlclBhdGhTdW1tYXJ5UgtyZXZpZXdQYXRocx'
    'JmChNyZXZpZXdfY29udGludWF0aW9uGAwgASgLMjUubmV0cGlsb3QudjEuUnVudGltZVRhcmdl'
    'dFRyYW5zZmVyQ29udGludWF0aW9uU3VtbWFyeVIScmV2aWV3Q29udGludWF0aW9u');

@$core
    .Deprecated('Use runtimeTargetTransferContinuationCohortDescriptor instead')
const RuntimeTargetTransferContinuationCohort$json = {
  '1': 'RuntimeTargetTransferContinuationCohort',
  '2': [
    {'1': 'source', '3': 1, '4': 1, '5': 9, '10': 'source'},
    {
      '1': 'sealed_generation',
      '3': 2,
      '4': 1,
      '5': 13,
      '10': 'sealedGeneration'
    },
    {
      '1': 'path',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferPathSummary',
      '10': 'path'
    },
  ],
};

/// Descriptor for `RuntimeTargetTransferContinuationCohort`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetTransferContinuationCohortDescriptor =
    $convert.base64Decode(
        'CidSdW50aW1lVGFyZ2V0VHJhbnNmZXJDb250aW51YXRpb25Db2hvcnQSFgoGc291cmNlGAEgAS'
        'gJUgZzb3VyY2USKwoRc2VhbGVkX2dlbmVyYXRpb24YAiABKA1SEHNlYWxlZEdlbmVyYXRpb24S'
        'QQoEcGF0aBgDIAEoCzItLm5ldHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRUcmFuc2ZlclBhdGhTdW'
        '1tYXJ5UgRwYXRo');

@$core.Deprecated(
    'Use runtimeTargetTransferContinuationSummaryDescriptor instead')
const RuntimeTargetTransferContinuationSummary$json = {
  '1': 'RuntimeTargetTransferContinuationSummary',
  '2': [
    {'1': 'generation', '3': 1, '4': 1, '5': 13, '10': 'generation'},
    {'1': 'phase', '3': 2, '4': 1, '5': 9, '10': 'phase'},
    {
      '1': 'current_comparison_identity_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'currentComparisonIdentitySha256'
    },
    {
      '1': 'requested_destination_relation',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'requestedDestinationRelation'
    },
    {
      '1': 'first_retired_at_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'firstRetiredAtUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {
      '1': 'comparison_valid_until_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'comparisonValidUntilUnixMs'
    },
    {
      '1': 'latest',
      '3': 8,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferContinuationCohort',
      '10': 'latest'
    },
    {
      '1': 'pending',
      '3': 9,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferPathSummary',
      '10': 'pending'
    },
    {
      '1': 'last_withdrawal_identity_sha256',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'lastWithdrawalIdentitySha256'
    },
    {
      '1': 'last_withdrawal_generation',
      '3': 11,
      '4': 1,
      '5': 13,
      '10': 'lastWithdrawalGeneration'
    },
    {
      '1': 'last_withdrawal_at_unix_ms',
      '3': 12,
      '4': 1,
      '5': 3,
      '10': 'lastWithdrawalAtUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeTargetTransferContinuationSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetTransferContinuationSummaryDescriptor = $convert.base64Decode(
    'CihSdW50aW1lVGFyZ2V0VHJhbnNmZXJDb250aW51YXRpb25TdW1tYXJ5Eh4KCmdlbmVyYXRpb2'
    '4YASABKA1SCmdlbmVyYXRpb24SFAoFcGhhc2UYAiABKAlSBXBoYXNlEksKImN1cnJlbnRfY29t'
    'cGFyaXNvbl9pZGVudGl0eV9zaGEyNTYYAyABKAlSH2N1cnJlbnRDb21wYXJpc29uSWRlbnRpdH'
    'lTaGEyNTYSRAoecmVxdWVzdGVkX2Rlc3RpbmF0aW9uX3JlbGF0aW9uGAQgASgJUhxyZXF1ZXN0'
    'ZWREZXN0aW5hdGlvblJlbGF0aW9uEjYKGGZpcnN0X3JldGlyZWRfYXRfdW5peF9tcxgFIAEoA1'
    'IUZmlyc3RSZXRpcmVkQXRVbml4TXMSLQoTdmFsaWRfdW50aWxfdW5peF9tcxgGIAEoA1IQdmFs'
    'aWRVbnRpbFVuaXhNcxJCCh5jb21wYXJpc29uX3ZhbGlkX3VudGlsX3VuaXhfbXMYByABKANSGm'
    'NvbXBhcmlzb25WYWxpZFVudGlsVW5peE1zEkwKBmxhdGVzdBgIIAMoCzI0Lm5ldHBpbG90LnYx'
    'LlJ1bnRpbWVUYXJnZXRUcmFuc2ZlckNvbnRpbnVhdGlvbkNvaG9ydFIGbGF0ZXN0EkcKB3Blbm'
    'RpbmcYCSADKAsyLS5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0VHJhbnNmZXJQYXRoU3VtbWFy'
    'eVIHcGVuZGluZxJFCh9sYXN0X3dpdGhkcmF3YWxfaWRlbnRpdHlfc2hhMjU2GAogASgJUhxsYX'
    'N0V2l0aGRyYXdhbElkZW50aXR5U2hhMjU2EjwKGmxhc3Rfd2l0aGRyYXdhbF9nZW5lcmF0aW9u'
    'GAsgASgNUhhsYXN0V2l0aGRyYXdhbEdlbmVyYXRpb24SOgoabGFzdF93aXRoZHJhd2FsX2F0X3'
    'VuaXhfbXMYDCABKANSFmxhc3RXaXRoZHJhd2FsQXRVbml4TXM=');

@$core.Deprecated('Use readRuntimeTargetEvidenceResponseDescriptor instead')
const ReadRuntimeTargetEvidenceResponse$json = {
  '1': 'ReadRuntimeTargetEvidenceResponse',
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
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'scope',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetLearningScope',
      '10': 'scope'
    },
    {'1': 'scope_status', '3': 5, '4': 1, '5': 9, '10': 'scopeStatus'},
    {
      '1': 'current_network_verified',
      '3': 6,
      '4': 1,
      '5': 8,
      '10': 'currentNetworkVerified'
    },
    {
      '1': 'retention',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetRetention',
      '10': 'retention'
    },
    {
      '1': 'selected_target',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'selectedTarget'
    },
    {'1': 'target_found', '3': 9, '4': 1, '5': 8, '10': 'targetFound'},
    {
      '1': 'items',
      '3': 10,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetEvidenceItem',
      '10': 'items'
    },
    {'1': 'snapshot_id', '3': 11, '4': 1, '5': 9, '10': 'snapshotId'},
    {'1': 'snapshot_unix_ms', '3': 12, '4': 1, '5': 3, '10': 'snapshotUnixMs'},
    {'1': 'offset', '3': 13, '4': 1, '5': 13, '10': 'offset'},
    {
      '1': 'total_retained_items',
      '3': 14,
      '4': 1,
      '5': 13,
      '10': 'totalRetainedItems'
    },
    {'1': 'next_page_token', '3': 15, '4': 1, '5': 9, '10': 'nextPageToken'},
    {'1': 'complete', '3': 16, '4': 1, '5': 8, '10': 'complete'},
    {'1': 'observation_only', '3': 17, '4': 1, '5': 8, '10': 'observationOnly'},
    {
      '1': 'transfer_control',
      '3': 18,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferControl',
      '10': 'transferControl'
    },
    {
      '1': 'selected_address',
      '3': 19,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetAddressFilter',
      '10': 'selectedAddress'
    },
  ],
};

/// Descriptor for `ReadRuntimeTargetEvidenceResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuntimeTargetEvidenceResponseDescriptor = $convert.base64Decode(
    'CiFSZWFkUnVudGltZVRhcmdldEV2aWRlbmNlUmVzcG9uc2USHQoKcHJvZmlsZV9pZBgBIAEoCV'
    'IJcHJvZmlsZUlkEksKFHNvdXJjZV9zdGF0ZV92ZXJzaW9uGAIgASgLMhkubmV0cGlsb3QudjEu'
    'U3RhdGVWZXJzaW9uUhJzb3VyY2VTdGF0ZVZlcnNpb24SNQoWY29uZmlndXJhdGlvbl9yZXZpc2'
    'lvbhgDIAEoCVIVY29uZmlndXJhdGlvblJldmlzaW9uEj0KBXNjb3BlGAQgASgLMicubmV0cGls'
    'b3QudjEuUnVudGltZVRhcmdldExlYXJuaW5nU2NvcGVSBXNjb3BlEiEKDHNjb3BlX3N0YXR1cx'
    'gFIAEoCVILc2NvcGVTdGF0dXMSOAoYY3VycmVudF9uZXR3b3JrX3ZlcmlmaWVkGAYgASgIUhZj'
    'dXJyZW50TmV0d29ya1ZlcmlmaWVkEkEKCXJldGVudGlvbhgHIAEoCzIjLm5ldHBpbG90LnYxLl'
    'J1bnRpbWVUYXJnZXRSZXRlbnRpb25SCXJldGVudGlvbhJLCg9zZWxlY3RlZF90YXJnZXQYCCAB'
    'KAsyIi5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0SWRlbnRpdHlSDnNlbGVjdGVkVGFyZ2V0Ei'
    'EKDHRhcmdldF9mb3VuZBgJIAEoCFILdGFyZ2V0Rm91bmQSPAoFaXRlbXMYCiADKAsyJi5uZXRw'
    'aWxvdC52MS5SdW50aW1lVGFyZ2V0RXZpZGVuY2VJdGVtUgVpdGVtcxIfCgtzbmFwc2hvdF9pZB'
    'gLIAEoCVIKc25hcHNob3RJZBIoChBzbmFwc2hvdF91bml4X21zGAwgASgDUg5zbmFwc2hvdFVu'
    'aXhNcxIWCgZvZmZzZXQYDSABKA1SBm9mZnNldBIwChR0b3RhbF9yZXRhaW5lZF9pdGVtcxgOIA'
    'EoDVISdG90YWxSZXRhaW5lZEl0ZW1zEiYKD25leHRfcGFnZV90b2tlbhgPIAEoCVINbmV4dFBh'
    'Z2VUb2tlbhIaCghjb21wbGV0ZRgQIAEoCFIIY29tcGxldGUSKQoQb2JzZXJ2YXRpb25fb25seR'
    'gRIAEoCFIPb2JzZXJ2YXRpb25Pbmx5ElQKEHRyYW5zZmVyX2NvbnRyb2wYEiABKAsyKS5uZXRw'
    'aWxvdC52MS5SdW50aW1lVGFyZ2V0VHJhbnNmZXJDb250cm9sUg90cmFuc2ZlckNvbnRyb2wSUg'
    'oQc2VsZWN0ZWRfYWRkcmVzcxgTIAEoCzInLm5ldHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRBZGRy'
    'ZXNzRmlsdGVyUg9zZWxlY3RlZEFkZHJlc3M=');

@$core.Deprecated('Use runtimeTargetTransferControlDescriptor instead')
const RuntimeTargetTransferControl$json = {
  '1': 'RuntimeTargetTransferControl',
  '2': [
    {'1': 'revision', '3': 1, '4': 1, '5': 4, '10': 'revision'},
    {'1': 'paused', '3': 2, '4': 1, '5': 8, '9': 0, '10': 'paused', '17': true},
  ],
  '8': [
    {'1': '_paused'},
  ],
};

/// Descriptor for `RuntimeTargetTransferControl`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetTransferControlDescriptor =
    $convert.base64Decode(
        'ChxSdW50aW1lVGFyZ2V0VHJhbnNmZXJDb250cm9sEhoKCHJldmlzaW9uGAEgASgEUghyZXZpc2'
        'lvbhIbCgZwYXVzZWQYAiABKAhIAFIGcGF1c2VkiAEBQgkKB19wYXVzZWQ=');

@$core.Deprecated('Use setRuntimeTargetTransferPausedRequestDescriptor instead')
const SetRuntimeTargetTransferPausedRequest$json = {
  '1': 'SetRuntimeTargetTransferPausedRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'target',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {
      '1': 'expected_configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {
      '1': 'expected_control_revision',
      '3': 4,
      '4': 1,
      '5': 4,
      '9': 0,
      '10': 'expectedControlRevision',
      '17': true
    },
    {'1': 'paused', '3': 5, '4': 1, '5': 8, '9': 1, '10': 'paused', '17': true},
  ],
  '8': [
    {'1': '_expected_control_revision'},
    {'1': '_paused'},
  ],
};

/// Descriptor for `SetRuntimeTargetTransferPausedRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setRuntimeTargetTransferPausedRequestDescriptor = $convert.base64Decode(
    'CiVTZXRSdW50aW1lVGFyZ2V0VHJhbnNmZXJQYXVzZWRSZXF1ZXN0Eh0KCnByb2ZpbGVfaWQYAS'
    'ABKAlSCXByb2ZpbGVJZBI6CgZ0YXJnZXQYAiABKAsyIi5uZXRwaWxvdC52MS5SdW50aW1lVGFy'
    'Z2V0SWRlbnRpdHlSBnRhcmdldBJGCh9leHBlY3RlZF9jb25maWd1cmF0aW9uX3JldmlzaW9uGA'
    'MgASgJUh1leHBlY3RlZENvbmZpZ3VyYXRpb25SZXZpc2lvbhI/ChlleHBlY3RlZF9jb250cm9s'
    'X3JldmlzaW9uGAQgASgESABSF2V4cGVjdGVkQ29udHJvbFJldmlzaW9uiAEBEhsKBnBhdXNlZB'
    'gFIAEoCEgBUgZwYXVzZWSIAQFCHAoaX2V4cGVjdGVkX2NvbnRyb2xfcmV2aXNpb25CCQoHX3Bh'
    'dXNlZA==');

@$core.Deprecated(
    'Use runtimeTargetTransferControlMutationResultDescriptor instead')
const RuntimeTargetTransferControlMutationResult$json = {
  '1': 'RuntimeTargetTransferControlMutationResult',
  '2': [
    {
      '1': 'configuration_revision',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'previous_control_revision',
      '3': 2,
      '4': 1,
      '5': 4,
      '10': 'previousControlRevision'
    },
    {'1': 'control_revision', '3': 3, '4': 1, '5': 4, '10': 'controlRevision'},
    {
      '1': 'target',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'paused', '3': 5, '4': 1, '5': 8, '9': 0, '10': 'paused', '17': true},
    {
      '1': 'applies_to_new_connections',
      '3': 6,
      '4': 1,
      '5': 8,
      '10': 'appliesToNewConnections'
    },
  ],
  '8': [
    {'1': '_paused'},
  ],
};

/// Descriptor for `RuntimeTargetTransferControlMutationResult`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    runtimeTargetTransferControlMutationResultDescriptor =
    $convert.base64Decode(
        'CipSdW50aW1lVGFyZ2V0VHJhbnNmZXJDb250cm9sTXV0YXRpb25SZXN1bHQSNQoWY29uZmlndX'
        'JhdGlvbl9yZXZpc2lvbhgBIAEoCVIVY29uZmlndXJhdGlvblJldmlzaW9uEjoKGXByZXZpb3Vz'
        'X2NvbnRyb2xfcmV2aXNpb24YAiABKARSF3ByZXZpb3VzQ29udHJvbFJldmlzaW9uEikKEGNvbn'
        'Ryb2xfcmV2aXNpb24YAyABKARSD2NvbnRyb2xSZXZpc2lvbhI6CgZ0YXJnZXQYBCABKAsyIi5u'
        'ZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0SWRlbnRpdHlSBnRhcmdldBIbCgZwYXVzZWQYBSABKA'
        'hIAFIGcGF1c2VkiAEBEjsKGmFwcGxpZXNfdG9fbmV3X2Nvbm5lY3Rpb25zGAYgASgIUhdhcHBs'
        'aWVzVG9OZXdDb25uZWN0aW9uc0IJCgdfcGF1c2Vk');

@$core.Deprecated(
    'Use runtimeTargetTransferControlMutationResponseDescriptor instead')
const RuntimeTargetTransferControlMutationResponse$json = {
  '1': 'RuntimeTargetTransferControlMutationResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'mutation',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
    {
      '1': 'result',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferControlMutationResult',
      '10': 'result'
    },
  ],
};

/// Descriptor for `RuntimeTargetTransferControlMutationResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    runtimeTargetTransferControlMutationResponseDescriptor =
    $convert.base64Decode(
        'CixSdW50aW1lVGFyZ2V0VHJhbnNmZXJDb250cm9sTXV0YXRpb25SZXNwb25zZRIdCgpwcm9maW'
        'xlX2lkGAEgASgJUglwcm9maWxlSWQSOAoIbXV0YXRpb24YAiABKAsyHC5uZXRwaWxvdC52MS5N'
        'dXRhdGlvblJlY2VpcHRSCG11dGF0aW9uEk8KBnJlc3VsdBgDIAEoCzI3Lm5ldHBpbG90LnYxLl'
        'J1bnRpbWVUYXJnZXRUcmFuc2ZlckNvbnRyb2xNdXRhdGlvblJlc3VsdFIGcmVzdWx0');

@$core.Deprecated('Use selectGroupMemberDescriptor instead')
const SelectGroupMember$json = {
  '1': 'SelectGroupMember',
  '2': [
    {'1': 'group_name', '3': 1, '4': 1, '5': 9, '10': 'groupName'},
    {'1': 'member_name', '3': 2, '4': 1, '5': 9, '10': 'memberName'},
  ],
};

/// Descriptor for `SelectGroupMember`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List selectGroupMemberDescriptor = $convert.base64Decode(
    'ChFTZWxlY3RHcm91cE1lbWJlchIdCgpncm91cF9uYW1lGAEgASgJUglncm91cE5hbWUSHwoLbW'
    'VtYmVyX25hbWUYAiABKAlSCm1lbWJlck5hbWU=');

@$core.Deprecated('Use resetGroupSelectionDescriptor instead')
const ResetGroupSelection$json = {
  '1': 'ResetGroupSelection',
  '2': [
    {'1': 'group_name', '3': 1, '4': 1, '5': 9, '10': 'groupName'},
  ],
};

/// Descriptor for `ResetGroupSelection`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List resetGroupSelectionDescriptor = $convert.base64Decode(
    'ChNSZXNldEdyb3VwU2VsZWN0aW9uEh0KCmdyb3VwX25hbWUYASABKAlSCWdyb3VwTmFtZQ==');

@$core.Deprecated('Use resetAllGroupSelectionsDescriptor instead')
const ResetAllGroupSelections$json = {
  '1': 'ResetAllGroupSelections',
};

/// Descriptor for `ResetAllGroupSelections`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List resetAllGroupSelectionsDescriptor =
    $convert.base64Decode('ChdSZXNldEFsbEdyb3VwU2VsZWN0aW9ucw==');

@$core.Deprecated('Use setSelectorGroupSelectionRequestDescriptor instead')
const SetSelectorGroupSelectionRequest$json = {
  '1': 'SetSelectorGroupSelectionRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_configuration_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {
      '1': 'expected_control_revision',
      '3': 3,
      '4': 1,
      '5': 4,
      '9': 1,
      '10': 'expectedControlRevision',
      '17': true
    },
    {
      '1': 'select',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SelectGroupMember',
      '9': 0,
      '10': 'select'
    },
    {
      '1': 'reset_group',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ResetGroupSelection',
      '9': 0,
      '10': 'resetGroup'
    },
    {
      '1': 'reset_all',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ResetAllGroupSelections',
      '9': 0,
      '10': 'resetAll'
    },
    {
      '1': 'close_existing_connections',
      '3': 7,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'closeExistingConnections',
      '17': true
    },
  ],
  '8': [
    {'1': 'action'},
    {'1': '_expected_control_revision'},
    {'1': '_close_existing_connections'},
  ],
};

/// Descriptor for `SetSelectorGroupSelectionRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setSelectorGroupSelectionRequestDescriptor = $convert.base64Decode(
    'CiBTZXRTZWxlY3Rvckdyb3VwU2VsZWN0aW9uUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgASgJUg'
    'lwcm9maWxlSWQSRgofZXhwZWN0ZWRfY29uZmlndXJhdGlvbl9yZXZpc2lvbhgCIAEoCVIdZXhw'
    'ZWN0ZWRDb25maWd1cmF0aW9uUmV2aXNpb24SPwoZZXhwZWN0ZWRfY29udHJvbF9yZXZpc2lvbh'
    'gDIAEoBEgBUhdleHBlY3RlZENvbnRyb2xSZXZpc2lvbogBARI4CgZzZWxlY3QYBCABKAsyHi5u'
    'ZXRwaWxvdC52MS5TZWxlY3RHcm91cE1lbWJlckgAUgZzZWxlY3QSQwoLcmVzZXRfZ3JvdXAYBS'
    'ABKAsyIC5uZXRwaWxvdC52MS5SZXNldEdyb3VwU2VsZWN0aW9uSABSCnJlc2V0R3JvdXASQwoJ'
    'cmVzZXRfYWxsGAYgASgLMiQubmV0cGlsb3QudjEuUmVzZXRBbGxHcm91cFNlbGVjdGlvbnNIAF'
    'IIcmVzZXRBbGwSQQoaY2xvc2VfZXhpc3RpbmdfY29ubmVjdGlvbnMYByABKAhIAlIYY2xvc2VF'
    'eGlzdGluZ0Nvbm5lY3Rpb25ziAEBQggKBmFjdGlvbkIcChpfZXhwZWN0ZWRfY29udHJvbF9yZX'
    'Zpc2lvbkIdChtfY2xvc2VfZXhpc3RpbmdfY29ubmVjdGlvbnM=');

@$core.Deprecated('Use setSelectorGroupSelectionResponseDescriptor instead')
const SetSelectorGroupSelectionResponse$json = {
  '1': 'SetSelectorGroupSelectionResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'mutation',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
    {'1': 'control_revision', '3': 3, '4': 1, '5': 4, '10': 'controlRevision'},
    {
      '1': 'applies_to_new_connections',
      '3': 4,
      '4': 1,
      '5': 8,
      '10': 'appliesToNewConnections'
    },
    {
      '1': 'close_existing_connections',
      '3': 5,
      '4': 1,
      '5': 8,
      '10': 'closeExistingConnections'
    },
  ],
};

/// Descriptor for `SetSelectorGroupSelectionResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setSelectorGroupSelectionResponseDescriptor = $convert.base64Decode(
    'CiFTZXRTZWxlY3Rvckdyb3VwU2VsZWN0aW9uUmVzcG9uc2USHQoKcHJvZmlsZV9pZBgBIAEoCV'
    'IJcHJvZmlsZUlkEjgKCG11dGF0aW9uGAIgASgLMhwubmV0cGlsb3QudjEuTXV0YXRpb25SZWNl'
    'aXB0UghtdXRhdGlvbhIpChBjb250cm9sX3JldmlzaW9uGAMgASgEUg9jb250cm9sUmV2aXNpb2'
    '4SOwoaYXBwbGllc190b19uZXdfY29ubmVjdGlvbnMYBCABKAhSF2FwcGxpZXNUb05ld0Nvbm5l'
    'Y3Rpb25zEjwKGmNsb3NlX2V4aXN0aW5nX2Nvbm5lY3Rpb25zGAUgASgIUhhjbG9zZUV4aXN0aW'
    '5nQ29ubmVjdGlvbnM=');

@$core.Deprecated('Use readLiveSelectorGroupsRequestDescriptor instead')
const ReadLiveSelectorGroupsRequest$json = {
  '1': 'ReadLiveSelectorGroupsRequest',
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
  ],
  '8': [
    {'1': '_profile_id'},
  ],
};

/// Descriptor for `ReadLiveSelectorGroupsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readLiveSelectorGroupsRequestDescriptor =
    $convert.base64Decode(
        'Ch1SZWFkTGl2ZVNlbGVjdG9yR3JvdXBzUmVxdWVzdBIiCgpwcm9maWxlX2lkGAEgASgJSABSCX'
        'Byb2ZpbGVJZIgBAUINCgtfcHJvZmlsZV9pZA==');

@$core.Deprecated('Use readLiveSelectorGroupsResponseDescriptor instead')
const ReadLiveSelectorGroupsResponse$json = {
  '1': 'ReadLiveSelectorGroupsResponse',
  '2': [
    {'1': 'tunnel_running', '3': 1, '4': 1, '5': 8, '10': 'tunnelRunning'},
    {'1': 'owner_epoch', '3': 2, '4': 1, '5': 9, '10': 'ownerEpoch'},
    {'1': 'proxy_revision', '3': 3, '4': 1, '5': 4, '10': 'proxyRevision'},
    {
      '1': 'groups',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.LiveSelectorGroupState',
      '10': 'groups'
    },
  ],
};

/// Descriptor for `ReadLiveSelectorGroupsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readLiveSelectorGroupsResponseDescriptor =
    $convert.base64Decode(
        'Ch5SZWFkTGl2ZVNlbGVjdG9yR3JvdXBzUmVzcG9uc2USJQoOdHVubmVsX3J1bm5pbmcYASABKA'
        'hSDXR1bm5lbFJ1bm5pbmcSHwoLb3duZXJfZXBvY2gYAiABKAlSCm93bmVyRXBvY2gSJQoOcHJv'
        'eHlfcmV2aXNpb24YAyABKARSDXByb3h5UmV2aXNpb24SOwoGZ3JvdXBzGAQgAygLMiMubmV0cG'
        'lsb3QudjEuTGl2ZVNlbGVjdG9yR3JvdXBTdGF0ZVIGZ3JvdXBz');

@$core.Deprecated('Use clearRuntimeTargetEvidenceRequestDescriptor instead')
const ClearRuntimeTargetEvidenceRequest$json = {
  '1': 'ClearRuntimeTargetEvidenceRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_configuration_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {
      '1': 'expected_scope_identity_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'expectedScopeIdentitySha256'
    },
    {
      '1': 'expected_scope_epoch',
      '3': 4,
      '4': 1,
      '5': 4,
      '10': 'expectedScopeEpoch'
    },
    {
      '1': 'target',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {
      '1': 'expected_target_epoch',
      '3': 6,
      '4': 1,
      '5': 4,
      '10': 'expectedTargetEpoch'
    },
    {'1': 'observation_only', '3': 7, '4': 1, '5': 8, '10': 'observationOnly'},
    {
      '1': 'expected_observation_source_sha256',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'expectedObservationSourceSha256'
    },
    {
      '1': 'expected_state_version',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'expectedStateVersion'
    },
  ],
};

/// Descriptor for `ClearRuntimeTargetEvidenceRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List clearRuntimeTargetEvidenceRequestDescriptor = $convert.base64Decode(
    'CiFDbGVhclJ1bnRpbWVUYXJnZXRFdmlkZW5jZVJlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIAEoCV'
    'IJcHJvZmlsZUlkEkYKH2V4cGVjdGVkX2NvbmZpZ3VyYXRpb25fcmV2aXNpb24YAiABKAlSHWV4'
    'cGVjdGVkQ29uZmlndXJhdGlvblJldmlzaW9uEkMKHmV4cGVjdGVkX3Njb3BlX2lkZW50aXR5X3'
    'NoYTI1NhgDIAEoCVIbZXhwZWN0ZWRTY29wZUlkZW50aXR5U2hhMjU2EjAKFGV4cGVjdGVkX3Nj'
    'b3BlX2Vwb2NoGAQgASgEUhJleHBlY3RlZFNjb3BlRXBvY2gSOgoGdGFyZ2V0GAUgASgLMiIubm'
    'V0cGlsb3QudjEuUnVudGltZVRhcmdldElkZW50aXR5UgZ0YXJnZXQSMgoVZXhwZWN0ZWRfdGFy'
    'Z2V0X2Vwb2NoGAYgASgEUhNleHBlY3RlZFRhcmdldEVwb2NoEikKEG9ic2VydmF0aW9uX29ubH'
    'kYByABKAhSD29ic2VydmF0aW9uT25seRJLCiJleHBlY3RlZF9vYnNlcnZhdGlvbl9zb3VyY2Vf'
    'c2hhMjU2GAggASgJUh9leHBlY3RlZE9ic2VydmF0aW9uU291cmNlU2hhMjU2Ek8KFmV4cGVjdG'
    'VkX3N0YXRlX3ZlcnNpb24YCSABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcnNpb25SFGV4cGVj'
    'dGVkU3RhdGVWZXJzaW9u');

@$core.Deprecated('Use runtimeTargetClearResultDescriptor instead')
const RuntimeTargetClearResult$json = {
  '1': 'RuntimeTargetClearResult',
  '2': [
    {
      '1': 'configuration_revision',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'scope_identity_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'scopeIdentitySha256'
    },
    {'1': 'scope_epoch', '3': 3, '4': 1, '5': 4, '10': 'scopeEpoch'},
    {
      '1': 'target',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {
      '1': 'previous_target_epoch',
      '3': 5,
      '4': 1,
      '5': 4,
      '10': 'previousTargetEpoch'
    },
    {'1': 'target_epoch', '3': 6, '4': 1, '5': 4, '10': 'targetEpoch'},
    {
      '1': 'applies_to_new_connections',
      '3': 7,
      '4': 1,
      '5': 8,
      '10': 'appliesToNewConnections'
    },
    {'1': 'observation_only', '3': 8, '4': 1, '5': 8, '10': 'observationOnly'},
    {
      '1': 'observation_source_sha256',
      '3': 9,
      '4': 1,
      '5': 9,
      '10': 'observationSourceSha256'
    },
  ],
};

/// Descriptor for `RuntimeTargetClearResult`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetClearResultDescriptor = $convert.base64Decode(
    'ChhSdW50aW1lVGFyZ2V0Q2xlYXJSZXN1bHQSNQoWY29uZmlndXJhdGlvbl9yZXZpc2lvbhgBIA'
    'EoCVIVY29uZmlndXJhdGlvblJldmlzaW9uEjIKFXNjb3BlX2lkZW50aXR5X3NoYTI1NhgCIAEo'
    'CVITc2NvcGVJZGVudGl0eVNoYTI1NhIfCgtzY29wZV9lcG9jaBgDIAEoBFIKc2NvcGVFcG9jaB'
    'I6CgZ0YXJnZXQYBCABKAsyIi5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0SWRlbnRpdHlSBnRh'
    'cmdldBIyChVwcmV2aW91c190YXJnZXRfZXBvY2gYBSABKARSE3ByZXZpb3VzVGFyZ2V0RXBvY2'
    'gSIQoMdGFyZ2V0X2Vwb2NoGAYgASgEUgt0YXJnZXRFcG9jaBI7ChphcHBsaWVzX3RvX25ld19j'
    'b25uZWN0aW9ucxgHIAEoCFIXYXBwbGllc1RvTmV3Q29ubmVjdGlvbnMSKQoQb2JzZXJ2YXRpb2'
    '5fb25seRgIIAEoCFIPb2JzZXJ2YXRpb25Pbmx5EjoKGW9ic2VydmF0aW9uX3NvdXJjZV9zaGEy'
    'NTYYCSABKAlSF29ic2VydmF0aW9uU291cmNlU2hhMjU2');

@$core.Deprecated('Use clearRuntimeTargetEvidenceResponseDescriptor instead')
const ClearRuntimeTargetEvidenceResponse$json = {
  '1': 'ClearRuntimeTargetEvidenceResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'mutation',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
    {
      '1': 'result',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetClearResult',
      '10': 'result'
    },
  ],
};

/// Descriptor for `ClearRuntimeTargetEvidenceResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List clearRuntimeTargetEvidenceResponseDescriptor =
    $convert.base64Decode(
        'CiJDbGVhclJ1bnRpbWVUYXJnZXRFdmlkZW5jZVJlc3BvbnNlEh0KCnByb2ZpbGVfaWQYASABKA'
        'lSCXByb2ZpbGVJZBI4CghtdXRhdGlvbhgCIAEoCzIcLm5ldHBpbG90LnYxLk11dGF0aW9uUmVj'
        'ZWlwdFIIbXV0YXRpb24SPQoGcmVzdWx0GAMgASgLMiUubmV0cGlsb3QudjEuUnVudGltZVRhcm'
        'dldENsZWFyUmVzdWx0UgZyZXN1bHQ=');

@$core.Deprecated('Use runtimeDNSCaptureSourceDescriptor instead')
const RuntimeDNSCaptureSource$json = {
  '1': 'RuntimeDNSCaptureSource',
  '2': [
    {'1': 'capture_id', '3': 1, '4': 1, '5': 9, '10': 'captureId'},
    {'1': 'owner_epoch', '3': 2, '4': 1, '5': 9, '10': 'ownerEpoch'},
    {'1': 'artifact_sha256', '3': 3, '4': 1, '5': 9, '10': 'artifactSha256'},
    {
      '1': 'android_network_generation',
      '3': 4,
      '4': 1,
      '5': 4,
      '10': 'androidNetworkGeneration'
    },
    {
      '1': 'network_generation',
      '3': 5,
      '4': 1,
      '5': 4,
      '10': 'networkGeneration'
    },
    {'1': 'dns_epoch', '3': 6, '4': 1, '5': 4, '10': 'dnsEpoch'},
    {
      '1': 'network_context_id',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'networkContextId'
    },
    {'1': 'dns_context_id', '3': 8, '4': 1, '5': 9, '10': 'dnsContextId'},
  ],
};

/// Descriptor for `RuntimeDNSCaptureSource`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeDNSCaptureSourceDescriptor = $convert.base64Decode(
    'ChdSdW50aW1lRE5TQ2FwdHVyZVNvdXJjZRIdCgpjYXB0dXJlX2lkGAEgASgJUgljYXB0dXJlSW'
    'QSHwoLb3duZXJfZXBvY2gYAiABKAlSCm93bmVyRXBvY2gSJwoPYXJ0aWZhY3Rfc2hhMjU2GAMg'
    'ASgJUg5hcnRpZmFjdFNoYTI1NhI8ChphbmRyb2lkX25ldHdvcmtfZ2VuZXJhdGlvbhgEIAEoBF'
    'IYYW5kcm9pZE5ldHdvcmtHZW5lcmF0aW9uEi0KEm5ldHdvcmtfZ2VuZXJhdGlvbhgFIAEoBFIR'
    'bmV0d29ya0dlbmVyYXRpb24SGwoJZG5zX2Vwb2NoGAYgASgEUghkbnNFcG9jaBIsChJuZXR3b3'
    'JrX2NvbnRleHRfaWQYByABKAlSEG5ldHdvcmtDb250ZXh0SWQSJAoOZG5zX2NvbnRleHRfaWQY'
    'CCABKAlSDGRuc0NvbnRleHRJZA==');

@$core.Deprecated('Use runtimeDNSReportScopeDescriptor instead')
const RuntimeDNSReportScope$json = {
  '1': 'RuntimeDNSReportScope',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'configuration_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'current_capture_source',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSCaptureSource',
      '10': 'currentCaptureSource'
    },
  ],
};

/// Descriptor for `RuntimeDNSReportScope`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeDNSReportScopeDescriptor = $convert.base64Decode(
    'ChVSdW50aW1lRE5TUmVwb3J0U2NvcGUSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZmlsZUlkEj'
    'UKFmNvbmZpZ3VyYXRpb25fcmV2aXNpb24YAiABKAlSFWNvbmZpZ3VyYXRpb25SZXZpc2lvbhJa'
    'ChZjdXJyZW50X2NhcHR1cmVfc291cmNlGAMgASgLMiQubmV0cGlsb3QudjEuUnVudGltZUROU0'
    'NhcHR1cmVTb3VyY2VSFGN1cnJlbnRDYXB0dXJlU291cmNl');

@$core.Deprecated('Use runtimeDNSEventDescriptor instead')
const RuntimeDNSEvent$json = {
  '1': 'RuntimeDNSEvent',
  '2': [
    {
      '1': 'source',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSCaptureSource',
      '10': 'source'
    },
    {'1': 'host', '3': 2, '4': 1, '5': 9, '10': 'host'},
    {'1': 'host_source', '3': 3, '4': 1, '5': 9, '10': 'hostSource'},
    {'1': 'host_confidence', '3': 4, '4': 1, '5': 9, '10': 'hostConfidence'},
    {
      '1': 'dns_valid_until_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'dnsValidUntilUnixMs'
    },
    {'1': 'original_ip', '3': 6, '4': 1, '5': 9, '10': 'originalIp'},
    {'1': 'destination_ip', '3': 7, '4': 1, '5': 9, '10': 'destinationIp'},
    {
      '1': 'destination_is_fake_ip',
      '3': 8,
      '4': 1,
      '5': 8,
      '10': 'destinationIsFakeIp'
    },
    {'1': 'destination_port', '3': 9, '4': 1, '5': 13, '10': 'destinationPort'},
    {'1': 'transport', '3': 10, '4': 1, '5': 9, '10': 'transport'},
    {'1': 'recovery_id', '3': 11, '4': 1, '5': 9, '10': 'recoveryId'},
    {
      '1': 'recovery_trigger_operation_id',
      '3': 12,
      '4': 1,
      '5': 9,
      '10': 'recoveryTriggerOperationId'
    },
    {
      '1': 'recovery_candidate_id',
      '3': 13,
      '4': 1,
      '5': 9,
      '10': 'recoveryCandidateId'
    },
    {'1': 'schema_version', '3': 14, '4': 1, '5': 13, '10': 'schemaVersion'},
    {'1': 'operation_id', '3': 15, '4': 1, '5': 9, '10': 'operationId'},
    {
      '1': 'parent_operation_id',
      '3': 16,
      '4': 1,
      '5': 9,
      '10': 'parentOperationId'
    },
    {'1': 'correlation_kind', '3': 17, '4': 1, '5': 9, '10': 'correlationKind'},
    {'1': 'correlation_key', '3': 18, '4': 1, '5': 9, '10': 'correlationKey'},
    {'1': 'stage', '3': 19, '4': 1, '5': 9, '10': 'stage'},
    {'1': 'phase', '3': 20, '4': 1, '5': 9, '10': 'phase'},
    {'1': 'query_type', '3': 21, '4': 1, '5': 13, '10': 'queryType'},
    {'1': 'query_class', '3': 22, '4': 1, '5': 13, '10': 'queryClass'},
    {'1': 'resolver_kind', '3': 23, '4': 1, '5': 9, '10': 'resolverKind'},
    {'1': 'cache_state', '3': 24, '4': 1, '5': 9, '10': 'cacheState'},
    {
      '1': 'cache_valid_until_unix_ms',
      '3': 25,
      '4': 1,
      '5': 3,
      '10': 'cacheValidUntilUnixMs'
    },
    {'1': 'started_unix_ns', '3': 26, '4': 1, '5': 3, '10': 'startedUnixNs'},
    {'1': 'observed_unix_ns', '3': 27, '4': 1, '5': 3, '10': 'observedUnixNs'},
    {'1': 'ended_unix_ns', '3': 28, '4': 1, '5': 3, '10': 'endedUnixNs'},
    {'1': 'elapsed_ns', '3': 29, '4': 1, '5': 3, '10': 'elapsedNs'},
    {'1': 'outcome', '3': 30, '4': 1, '5': 9, '10': 'outcome'},
    {'1': 'failure_kind', '3': 31, '4': 1, '5': 9, '10': 'failureKind'},
    {'1': 'context_state', '3': 32, '4': 1, '5': 9, '10': 'contextState'},
    {'1': 'response_code', '3': 33, '4': 1, '5': 5, '10': 'responseCode'},
    {'1': 'answer_count', '3': 34, '4': 1, '5': 5, '10': 'answerCount'},
    {'1': 'addresses', '3': 35, '4': 3, '5': 9, '10': 'addresses'},
    {
      '1': 'addresses_omitted',
      '3': 36,
      '4': 1,
      '5': 8,
      '10': 'addressesOmitted'
    },
    {
      '1': 'response_ttl_known',
      '3': 37,
      '4': 1,
      '5': 8,
      '10': 'responseTtlKnown'
    },
    {
      '1': 'response_min_ttl_seconds',
      '3': 38,
      '4': 1,
      '5': 13,
      '10': 'responseMinTtlSeconds'
    },
    {'1': 'identity_omitted', '3': 39, '4': 1, '5': 8, '10': 'identityOmitted'},
  ],
};

/// Descriptor for `RuntimeDNSEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeDNSEventDescriptor = $convert.base64Decode(
    'Cg9SdW50aW1lRE5TRXZlbnQSPAoGc291cmNlGAEgASgLMiQubmV0cGlsb3QudjEuUnVudGltZU'
    'ROU0NhcHR1cmVTb3VyY2VSBnNvdXJjZRISCgRob3N0GAIgASgJUgRob3N0Eh8KC2hvc3Rfc291'
    'cmNlGAMgASgJUgpob3N0U291cmNlEicKD2hvc3RfY29uZmlkZW5jZRgEIAEoCVIOaG9zdENvbm'
    'ZpZGVuY2USNAoXZG5zX3ZhbGlkX3VudGlsX3VuaXhfbXMYBSABKANSE2Ruc1ZhbGlkVW50aWxV'
    'bml4TXMSHwoLb3JpZ2luYWxfaXAYBiABKAlSCm9yaWdpbmFsSXASJQoOZGVzdGluYXRpb25faX'
    'AYByABKAlSDWRlc3RpbmF0aW9uSXASMwoWZGVzdGluYXRpb25faXNfZmFrZV9pcBgIIAEoCFIT'
    'ZGVzdGluYXRpb25Jc0Zha2VJcBIpChBkZXN0aW5hdGlvbl9wb3J0GAkgASgNUg9kZXN0aW5hdG'
    'lvblBvcnQSHAoJdHJhbnNwb3J0GAogASgJUgl0cmFuc3BvcnQSHwoLcmVjb3ZlcnlfaWQYCyAB'
    'KAlSCnJlY292ZXJ5SWQSQQodcmVjb3ZlcnlfdHJpZ2dlcl9vcGVyYXRpb25faWQYDCABKAlSGn'
    'JlY292ZXJ5VHJpZ2dlck9wZXJhdGlvbklkEjIKFXJlY292ZXJ5X2NhbmRpZGF0ZV9pZBgNIAEo'
    'CVITcmVjb3ZlcnlDYW5kaWRhdGVJZBIlCg5zY2hlbWFfdmVyc2lvbhgOIAEoDVINc2NoZW1hVm'
    'Vyc2lvbhIhCgxvcGVyYXRpb25faWQYDyABKAlSC29wZXJhdGlvbklkEi4KE3BhcmVudF9vcGVy'
    'YXRpb25faWQYECABKAlSEXBhcmVudE9wZXJhdGlvbklkEikKEGNvcnJlbGF0aW9uX2tpbmQYES'
    'ABKAlSD2NvcnJlbGF0aW9uS2luZBInCg9jb3JyZWxhdGlvbl9rZXkYEiABKAlSDmNvcnJlbGF0'
    'aW9uS2V5EhQKBXN0YWdlGBMgASgJUgVzdGFnZRIUCgVwaGFzZRgUIAEoCVIFcGhhc2USHQoKcX'
    'VlcnlfdHlwZRgVIAEoDVIJcXVlcnlUeXBlEh8KC3F1ZXJ5X2NsYXNzGBYgASgNUgpxdWVyeUNs'
    'YXNzEiMKDXJlc29sdmVyX2tpbmQYFyABKAlSDHJlc29sdmVyS2luZBIfCgtjYWNoZV9zdGF0ZR'
    'gYIAEoCVIKY2FjaGVTdGF0ZRI4ChljYWNoZV92YWxpZF91bnRpbF91bml4X21zGBkgASgDUhVj'
    'YWNoZVZhbGlkVW50aWxVbml4TXMSJgoPc3RhcnRlZF91bml4X25zGBogASgDUg1zdGFydGVkVW'
    '5peE5zEigKEG9ic2VydmVkX3VuaXhfbnMYGyABKANSDm9ic2VydmVkVW5peE5zEiIKDWVuZGVk'
    'X3VuaXhfbnMYHCABKANSC2VuZGVkVW5peE5zEh0KCmVsYXBzZWRfbnMYHSABKANSCWVsYXBzZW'
    'ROcxIYCgdvdXRjb21lGB4gASgJUgdvdXRjb21lEiEKDGZhaWx1cmVfa2luZBgfIAEoCVILZmFp'
    'bHVyZUtpbmQSIwoNY29udGV4dF9zdGF0ZRggIAEoCVIMY29udGV4dFN0YXRlEiMKDXJlc3Bvbn'
    'NlX2NvZGUYISABKAVSDHJlc3BvbnNlQ29kZRIhCgxhbnN3ZXJfY291bnQYIiABKAVSC2Fuc3dl'
    'ckNvdW50EhwKCWFkZHJlc3NlcxgjIAMoCVIJYWRkcmVzc2VzEisKEWFkZHJlc3Nlc19vbWl0dG'
    'VkGCQgASgIUhBhZGRyZXNzZXNPbWl0dGVkEiwKEnJlc3BvbnNlX3R0bF9rbm93bhglIAEoCFIQ'
    'cmVzcG9uc2VUdGxLbm93bhI3ChhyZXNwb25zZV9taW5fdHRsX3NlY29uZHMYJiABKA1SFXJlc3'
    'BvbnNlTWluVHRsU2Vjb25kcxIpChBpZGVudGl0eV9vbWl0dGVkGCcgASgIUg9pZGVudGl0eU9t'
    'aXR0ZWQ=');

@$core.Deprecated('Use runtimeDNSBufferedEventDescriptor instead')
const RuntimeDNSBufferedEvent$json = {
  '1': 'RuntimeDNSBufferedEvent',
  '2': [
    {'1': 'sequence', '3': 1, '4': 1, '5': 4, '10': 'sequence'},
    {
      '1': 'event',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSEvent',
      '10': 'event'
    },
  ],
};

/// Descriptor for `RuntimeDNSBufferedEvent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeDNSBufferedEventDescriptor =
    $convert.base64Decode(
        'ChdSdW50aW1lRE5TQnVmZmVyZWRFdmVudBIaCghzZXF1ZW5jZRgBIAEoBFIIc2VxdWVuY2USMg'
        'oFZXZlbnQYAiABKAsyHC5uZXRwaWxvdC52MS5SdW50aW1lRE5TRXZlbnRSBWV2ZW50');

@$core.Deprecated('Use runtimeDNSBufferSnapshotDescriptor instead')
const RuntimeDNSBufferSnapshot$json = {
  '1': 'RuntimeDNSBufferSnapshot',
  '2': [
    {'1': 'buffer_epoch', '3': 1, '4': 1, '5': 9, '10': 'bufferEpoch'},
    {'1': 'batch_token', '3': 2, '4': 1, '5': 9, '10': 'batchToken'},
    {'1': 'first_sequence', '3': 3, '4': 1, '5': 4, '10': 'firstSequence'},
    {'1': 'last_sequence', '3': 4, '4': 1, '5': 4, '10': 'lastSequence'},
    {'1': 'offered', '3': 5, '4': 1, '5': 4, '10': 'offered'},
    {'1': 'dropped_capacity', '3': 6, '4': 1, '5': 4, '10': 'droppedCapacity'},
    {
      '1': 'dropped_contended',
      '3': 7,
      '4': 1,
      '5': 4,
      '10': 'droppedContended'
    },
    {'1': 'dropped_invalid', '3': 8, '4': 1, '5': 4, '10': 'droppedInvalid'},
    {
      '1': 'dropped_sequence_exhausted',
      '3': 9,
      '4': 1,
      '5': 4,
      '10': 'droppedSequenceExhausted'
    },
    {
      '1': 'acknowledged_through',
      '3': 10,
      '4': 1,
      '5': 4,
      '10': 'acknowledgedThrough'
    },
    {
      '1': 'buffer_last_sequence',
      '3': 11,
      '4': 1,
      '5': 4,
      '10': 'bufferLastSequence'
    },
    {'1': 'retained', '3': 12, '4': 1, '5': 13, '10': 'retained'},
    {'1': 'capacity', '3': 13, '4': 1, '5': 13, '10': 'capacity'},
    {'1': 'max_batch_bytes', '3': 14, '4': 1, '5': 13, '10': 'maxBatchBytes'},
    {'1': 'pending_batch', '3': 15, '4': 1, '5': 8, '10': 'pendingBatch'},
    {'1': 'evidence_kind', '3': 16, '4': 1, '5': 9, '10': 'evidenceKind'},
  ],
};

/// Descriptor for `RuntimeDNSBufferSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeDNSBufferSnapshotDescriptor = $convert.base64Decode(
    'ChhSdW50aW1lRE5TQnVmZmVyU25hcHNob3QSIQoMYnVmZmVyX2Vwb2NoGAEgASgJUgtidWZmZX'
    'JFcG9jaBIfCgtiYXRjaF90b2tlbhgCIAEoCVIKYmF0Y2hUb2tlbhIlCg5maXJzdF9zZXF1ZW5j'
    'ZRgDIAEoBFINZmlyc3RTZXF1ZW5jZRIjCg1sYXN0X3NlcXVlbmNlGAQgASgEUgxsYXN0U2VxdW'
    'VuY2USGAoHb2ZmZXJlZBgFIAEoBFIHb2ZmZXJlZBIpChBkcm9wcGVkX2NhcGFjaXR5GAYgASgE'
    'Ug9kcm9wcGVkQ2FwYWNpdHkSKwoRZHJvcHBlZF9jb250ZW5kZWQYByABKARSEGRyb3BwZWRDb2'
    '50ZW5kZWQSJwoPZHJvcHBlZF9pbnZhbGlkGAggASgEUg5kcm9wcGVkSW52YWxpZBI8Chpkcm9w'
    'cGVkX3NlcXVlbmNlX2V4aGF1c3RlZBgJIAEoBFIYZHJvcHBlZFNlcXVlbmNlRXhoYXVzdGVkEj'
    'EKFGFja25vd2xlZGdlZF90aHJvdWdoGAogASgEUhNhY2tub3dsZWRnZWRUaHJvdWdoEjAKFGJ1'
    'ZmZlcl9sYXN0X3NlcXVlbmNlGAsgASgEUhJidWZmZXJMYXN0U2VxdWVuY2USGgoIcmV0YWluZW'
    'QYDCABKA1SCHJldGFpbmVkEhoKCGNhcGFjaXR5GA0gASgNUghjYXBhY2l0eRImCg9tYXhfYmF0'
    'Y2hfYnl0ZXMYDiABKA1SDW1heEJhdGNoQnl0ZXMSIwoNcGVuZGluZ19iYXRjaBgPIAEoCFIMcG'
    'VuZGluZ0JhdGNoEiMKDWV2aWRlbmNlX2tpbmQYECABKAlSDGV2aWRlbmNlS2luZA==');

@$core.Deprecated('Use runtimeDNSEventReceiptDescriptor instead')
const RuntimeDNSEventReceipt$json = {
  '1': 'RuntimeDNSEventReceipt',
  '2': [
    {'1': 'sequence', '3': 1, '4': 1, '5': 4, '10': 'sequence'},
    {'1': 'operation_id', '3': 2, '4': 1, '5': 9, '10': 'operationId'},
    {'1': 'stage', '3': 3, '4': 1, '5': 9, '10': 'stage'},
    {'1': 'disposition', '3': 4, '4': 1, '5': 9, '10': 'disposition'},
    {'1': 'reason_code', '3': 5, '4': 1, '5': 9, '10': 'reasonCode'},
  ],
};

/// Descriptor for `RuntimeDNSEventReceipt`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeDNSEventReceiptDescriptor = $convert.base64Decode(
    'ChZSdW50aW1lRE5TRXZlbnRSZWNlaXB0EhoKCHNlcXVlbmNlGAEgASgEUghzZXF1ZW5jZRIhCg'
    'xvcGVyYXRpb25faWQYAiABKAlSC29wZXJhdGlvbklkEhQKBXN0YWdlGAMgASgJUgVzdGFnZRIg'
    'CgtkaXNwb3NpdGlvbhgEIAEoCVILZGlzcG9zaXRpb24SHwoLcmVhc29uX2NvZGUYBSABKAlSCn'
    'JlYXNvbkNvZGU=');

@$core.Deprecated('Use reportRuntimeDNSEvidenceRequestDescriptor instead')
const ReportRuntimeDNSEvidenceRequest$json = {
  '1': 'ReportRuntimeDNSEvidenceRequest',
  '2': [
    {
      '1': 'report_scope',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSReportScope',
      '10': 'reportScope'
    },
    {
      '1': 'provenance',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProvenance',
      '10': 'provenance'
    },
    {'1': 'evidence_batch_id', '3': 3, '4': 1, '5': 9, '10': 'evidenceBatchId'},
    {
      '1': 'buffer_snapshot',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSBufferSnapshot',
      '10': 'bufferSnapshot'
    },
    {
      '1': 'entries',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSBufferedEvent',
      '10': 'entries'
    },
  ],
};

/// Descriptor for `ReportRuntimeDNSEvidenceRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportRuntimeDNSEvidenceRequestDescriptor = $convert.base64Decode(
    'Ch9SZXBvcnRSdW50aW1lRE5TRXZpZGVuY2VSZXF1ZXN0EkUKDHJlcG9ydF9zY29wZRgBIAEoCz'
    'IiLm5ldHBpbG90LnYxLlJ1bnRpbWVETlNSZXBvcnRTY29wZVILcmVwb3J0U2NvcGUSRgoKcHJv'
    'dmVuYW5jZRgCIAEoCzImLm5ldHBpbG90LnYxLlJ1bnRpbWVFdmlkZW5jZVByb3ZlbmFuY2VSCn'
    'Byb3ZlbmFuY2USKgoRZXZpZGVuY2VfYmF0Y2hfaWQYAyABKAlSD2V2aWRlbmNlQmF0Y2hJZBJO'
    'Cg9idWZmZXJfc25hcHNob3QYBCABKAsyJS5uZXRwaWxvdC52MS5SdW50aW1lRE5TQnVmZmVyU2'
    '5hcHNob3RSDmJ1ZmZlclNuYXBzaG90Ej4KB2VudHJpZXMYBSADKAsyJC5uZXRwaWxvdC52MS5S'
    'dW50aW1lRE5TQnVmZmVyZWRFdmVudFIHZW50cmllcw==');

@$core.Deprecated('Use reportRuntimeDNSEvidenceResponseDescriptor instead')
const ReportRuntimeDNSEvidenceResponse$json = {
  '1': 'ReportRuntimeDNSEvidenceResponse',
  '2': [
    {
      '1': 'report_scope',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSReportScope',
      '10': 'reportScope'
    },
    {
      '1': 'provenance',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEvidenceProvenance',
      '10': 'provenance'
    },
    {'1': 'evidence_batch_id', '3': 3, '4': 1, '5': 9, '10': 'evidenceBatchId'},
    {
      '1': 'source_state_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'sourceStateVersion'
    },
    {
      '1': 'configuration_revision',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {'1': 'accepted_count', '3': 6, '4': 1, '5': 13, '10': 'acceptedCount'},
    {'1': 'duplicate_count', '3': 7, '4': 1, '5': 13, '10': 'duplicateCount'},
    {'1': 'ignored_count', '3': 8, '4': 1, '5': 13, '10': 'ignoredCount'},
    {'1': 'rejected_count', '3': 9, '4': 1, '5': 13, '10': 'rejectedCount'},
    {
      '1': 'receipts',
      '3': 10,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSEventReceipt',
      '10': 'receipts'
    },
    {
      '1': 'buffer_snapshot',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSBufferSnapshot',
      '10': 'bufferSnapshot'
    },
  ],
};

/// Descriptor for `ReportRuntimeDNSEvidenceResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List reportRuntimeDNSEvidenceResponseDescriptor = $convert.base64Decode(
    'CiBSZXBvcnRSdW50aW1lRE5TRXZpZGVuY2VSZXNwb25zZRJFCgxyZXBvcnRfc2NvcGUYASABKA'
    'syIi5uZXRwaWxvdC52MS5SdW50aW1lRE5TUmVwb3J0U2NvcGVSC3JlcG9ydFNjb3BlEkYKCnBy'
    'b3ZlbmFuY2UYAiABKAsyJi5uZXRwaWxvdC52MS5SdW50aW1lRXZpZGVuY2VQcm92ZW5hbmNlUg'
    'pwcm92ZW5hbmNlEioKEWV2aWRlbmNlX2JhdGNoX2lkGAMgASgJUg9ldmlkZW5jZUJhdGNoSWQS'
    'SwoUc291cmNlX3N0YXRlX3ZlcnNpb24YBCABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcnNpb2'
    '5SEnNvdXJjZVN0YXRlVmVyc2lvbhI1ChZjb25maWd1cmF0aW9uX3JldmlzaW9uGAUgASgJUhVj'
    'b25maWd1cmF0aW9uUmV2aXNpb24SJQoOYWNjZXB0ZWRfY291bnQYBiABKA1SDWFjY2VwdGVkQ2'
    '91bnQSJwoPZHVwbGljYXRlX2NvdW50GAcgASgNUg5kdXBsaWNhdGVDb3VudBIjCg1pZ25vcmVk'
    'X2NvdW50GAggASgNUgxpZ25vcmVkQ291bnQSJQoOcmVqZWN0ZWRfY291bnQYCSABKA1SDXJlam'
    'VjdGVkQ291bnQSPwoIcmVjZWlwdHMYCiADKAsyIy5uZXRwaWxvdC52MS5SdW50aW1lRE5TRXZl'
    'bnRSZWNlaXB0UghyZWNlaXB0cxJOCg9idWZmZXJfc25hcHNob3QYCyABKAsyJS5uZXRwaWxvdC'
    '52MS5SdW50aW1lRE5TQnVmZmVyU25hcHNob3RSDmJ1ZmZlclNuYXBzaG90');

@$core.Deprecated('Use runtimeDNSEvidenceFirstPageDescriptor instead')
const RuntimeDNSEvidenceFirstPage$json = {
  '1': 'RuntimeDNSEvidenceFirstPage',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'page_size', '3': 2, '4': 1, '5': 13, '10': 'pageSize'},
    {
      '1': 'minimum_state_version',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'minimumStateVersion'
    },
  ],
};

/// Descriptor for `RuntimeDNSEvidenceFirstPage`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeDNSEvidenceFirstPageDescriptor = $convert.base64Decode(
    'ChtSdW50aW1lRE5TRXZpZGVuY2VGaXJzdFBhZ2USHQoKcHJvZmlsZV9pZBgBIAEoCVIJcHJvZm'
    'lsZUlkEhsKCXBhZ2Vfc2l6ZRgCIAEoDVIIcGFnZVNpemUSTQoVbWluaW11bV9zdGF0ZV92ZXJz'
    'aW9uGAMgASgLMhkubmV0cGlsb3QudjEuU3RhdGVWZXJzaW9uUhNtaW5pbXVtU3RhdGVWZXJzaW'
    '9u');

@$core.Deprecated('Use readRuntimeDNSEvidenceRequestDescriptor instead')
const ReadRuntimeDNSEvidenceRequest$json = {
  '1': 'ReadRuntimeDNSEvidenceRequest',
  '2': [
    {
      '1': 'first_page',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSEvidenceFirstPage',
      '9': 0,
      '10': 'firstPage'
    },
    {'1': 'page_token', '3': 2, '4': 1, '5': 9, '9': 0, '10': 'pageToken'},
  ],
  '8': [
    {'1': 'selector'},
  ],
};

/// Descriptor for `ReadRuntimeDNSEvidenceRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuntimeDNSEvidenceRequestDescriptor =
    $convert.base64Decode(
        'Ch1SZWFkUnVudGltZUROU0V2aWRlbmNlUmVxdWVzdBJJCgpmaXJzdF9wYWdlGAEgASgLMigubm'
        'V0cGlsb3QudjEuUnVudGltZUROU0V2aWRlbmNlRmlyc3RQYWdlSABSCWZpcnN0UGFnZRIfCgpw'
        'YWdlX3Rva2VuGAIgASgJSABSCXBhZ2VUb2tlbkIKCghzZWxlY3Rvcg==');

@$core.Deprecated('Use runtimeDNSRetainedRecordDescriptor instead')
const RuntimeDNSRetainedRecord$json = {
  '1': 'RuntimeDNSRetainedRecord',
  '2': [
    {
      '1': 'report_scope',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSReportScope',
      '10': 'reportScope'
    },
    {
      '1': 'event',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSEvent',
      '10': 'event'
    },
    {'1': 'content_sha256', '3': 3, '4': 1, '5': 9, '10': 'contentSha256'},
    {'1': 'evidence_class', '3': 4, '4': 1, '5': 9, '10': 'evidenceClass'},
    {
      '1': 'retained_at_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'retainedAtUnixMs'
    },
    {'1': 'buffer_epoch', '3': 6, '4': 1, '5': 9, '10': 'bufferEpoch'},
    {'1': 'batch_token', '3': 7, '4': 1, '5': 9, '10': 'batchToken'},
    {'1': 'sequence', '3': 8, '4': 1, '5': 4, '10': 'sequence'},
  ],
};

/// Descriptor for `RuntimeDNSRetainedRecord`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeDNSRetainedRecordDescriptor = $convert.base64Decode(
    'ChhSdW50aW1lRE5TUmV0YWluZWRSZWNvcmQSRQoMcmVwb3J0X3Njb3BlGAEgASgLMiIubmV0cG'
    'lsb3QudjEuUnVudGltZUROU1JlcG9ydFNjb3BlUgtyZXBvcnRTY29wZRIyCgVldmVudBgCIAEo'
    'CzIcLm5ldHBpbG90LnYxLlJ1bnRpbWVETlNFdmVudFIFZXZlbnQSJQoOY29udGVudF9zaGEyNT'
    'YYAyABKAlSDWNvbnRlbnRTaGEyNTYSJQoOZXZpZGVuY2VfY2xhc3MYBCABKAlSDWV2aWRlbmNl'
    'Q2xhc3MSLQoTcmV0YWluZWRfYXRfdW5peF9tcxgFIAEoA1IQcmV0YWluZWRBdFVuaXhNcxIhCg'
    'xidWZmZXJfZXBvY2gYBiABKAlSC2J1ZmZlckVwb2NoEh8KC2JhdGNoX3Rva2VuGAcgASgJUgpi'
    'YXRjaFRva2VuEhoKCHNlcXVlbmNlGAggASgEUghzZXF1ZW5jZQ==');

@$core.Deprecated('Use runtimeDNSRetainedBufferSnapshotDescriptor instead')
const RuntimeDNSRetainedBufferSnapshot$json = {
  '1': 'RuntimeDNSRetainedBufferSnapshot',
  '2': [
    {
      '1': 'report_scope',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSReportScope',
      '10': 'reportScope'
    },
    {
      '1': 'snapshot',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSBufferSnapshot',
      '10': 'snapshot'
    },
    {
      '1': 'retained_at_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '10': 'retainedAtUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeDNSRetainedBufferSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeDNSRetainedBufferSnapshotDescriptor =
    $convert.base64Decode(
        'CiBSdW50aW1lRE5TUmV0YWluZWRCdWZmZXJTbmFwc2hvdBJFCgxyZXBvcnRfc2NvcGUYASABKA'
        'syIi5uZXRwaWxvdC52MS5SdW50aW1lRE5TUmVwb3J0U2NvcGVSC3JlcG9ydFNjb3BlEkEKCHNu'
        'YXBzaG90GAIgASgLMiUubmV0cGlsb3QudjEuUnVudGltZUROU0J1ZmZlclNuYXBzaG90Ughzbm'
        'Fwc2hvdBItChNyZXRhaW5lZF9hdF91bml4X21zGAMgASgDUhByZXRhaW5lZEF0VW5peE1z');

@$core.Deprecated('Use readRuntimeDNSEvidenceResponseDescriptor instead')
const ReadRuntimeDNSEvidenceResponse$json = {
  '1': 'ReadRuntimeDNSEvidenceResponse',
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
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'records',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSRetainedRecord',
      '10': 'records'
    },
    {
      '1': 'buffer_snapshots',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSRetainedBufferSnapshot',
      '10': 'bufferSnapshots'
    },
    {
      '1': 'buffer_snapshots_partial',
      '3': 6,
      '4': 1,
      '5': 8,
      '10': 'bufferSnapshotsPartial'
    },
    {'1': 'snapshot_id', '3': 7, '4': 1, '5': 9, '10': 'snapshotId'},
    {'1': 'snapshot_unix_ms', '3': 8, '4': 1, '5': 3, '10': 'snapshotUnixMs'},
    {'1': 'offset', '3': 9, '4': 1, '5': 13, '10': 'offset'},
    {
      '1': 'total_retained_records',
      '3': 10,
      '4': 1,
      '5': 13,
      '10': 'totalRetainedRecords'
    },
    {'1': 'next_page_token', '3': 11, '4': 1, '5': 9, '10': 'nextPageToken'},
    {'1': 'complete', '3': 12, '4': 1, '5': 8, '10': 'complete'},
    {'1': 'record_limit', '3': 13, '4': 1, '5': 13, '10': 'recordLimit'},
    {'1': 'retention_ms', '3': 14, '4': 1, '5': 3, '10': 'retentionMs'},
    {
      '1': 'retention_saturated',
      '3': 15,
      '4': 1,
      '5': 8,
      '10': 'retentionSaturated'
    },
    {
      '1': 'historical_scope_only',
      '3': 16,
      '4': 1,
      '5': 8,
      '10': 'historicalScopeOnly'
    },
  ],
};

/// Descriptor for `ReadRuntimeDNSEvidenceResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuntimeDNSEvidenceResponseDescriptor = $convert.base64Decode(
    'Ch5SZWFkUnVudGltZUROU0V2aWRlbmNlUmVzcG9uc2USHQoKcHJvZmlsZV9pZBgBIAEoCVIJcH'
    'JvZmlsZUlkEksKFHNvdXJjZV9zdGF0ZV92ZXJzaW9uGAIgASgLMhkubmV0cGlsb3QudjEuU3Rh'
    'dGVWZXJzaW9uUhJzb3VyY2VTdGF0ZVZlcnNpb24SNQoWY29uZmlndXJhdGlvbl9yZXZpc2lvbh'
    'gDIAEoCVIVY29uZmlndXJhdGlvblJldmlzaW9uEj8KB3JlY29yZHMYBCADKAsyJS5uZXRwaWxv'
    'dC52MS5SdW50aW1lRE5TUmV0YWluZWRSZWNvcmRSB3JlY29yZHMSWAoQYnVmZmVyX3NuYXBzaG'
    '90cxgFIAMoCzItLm5ldHBpbG90LnYxLlJ1bnRpbWVETlNSZXRhaW5lZEJ1ZmZlclNuYXBzaG90'
    'Ug9idWZmZXJTbmFwc2hvdHMSOAoYYnVmZmVyX3NuYXBzaG90c19wYXJ0aWFsGAYgASgIUhZidW'
    'ZmZXJTbmFwc2hvdHNQYXJ0aWFsEh8KC3NuYXBzaG90X2lkGAcgASgJUgpzbmFwc2hvdElkEigK'
    'EHNuYXBzaG90X3VuaXhfbXMYCCABKANSDnNuYXBzaG90VW5peE1zEhYKBm9mZnNldBgJIAEoDV'
    'IGb2Zmc2V0EjQKFnRvdGFsX3JldGFpbmVkX3JlY29yZHMYCiABKA1SFHRvdGFsUmV0YWluZWRS'
    'ZWNvcmRzEiYKD25leHRfcGFnZV90b2tlbhgLIAEoCVINbmV4dFBhZ2VUb2tlbhIaCghjb21wbG'
    'V0ZRgMIAEoCFIIY29tcGxldGUSIQoMcmVjb3JkX2xpbWl0GA0gASgNUgtyZWNvcmRMaW1pdBIh'
    'CgxyZXRlbnRpb25fbXMYDiABKANSC3JldGVudGlvbk1zEi8KE3JldGVudGlvbl9zYXR1cmF0ZW'
    'QYDyABKAhSEnJldGVudGlvblNhdHVyYXRlZBIyChVoaXN0b3JpY2FsX3Njb3BlX29ubHkYECAB'
    'KAhSE2hpc3RvcmljYWxTY29wZU9ubHk=');

@$core.Deprecated('Use runtimeDNSRecoveryTicketDescriptor instead')
const RuntimeDNSRecoveryTicket$json = {
  '1': 'RuntimeDNSRecoveryTicket',
  '2': [
    {'1': 'recovery_id', '3': 1, '4': 1, '5': 9, '10': 'recoveryId'},
    {
      '1': 'source',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSCaptureSource',
      '10': 'source'
    },
  ],
};

/// Descriptor for `RuntimeDNSRecoveryTicket`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeDNSRecoveryTicketDescriptor = $convert.base64Decode(
    'ChhSdW50aW1lRE5TUmVjb3ZlcnlUaWNrZXQSHwoLcmVjb3ZlcnlfaWQYASABKAlSCnJlY292ZX'
    'J5SWQSPAoGc291cmNlGAIgASgLMiQubmV0cGlsb3QudjEuUnVudGltZUROU0NhcHR1cmVTb3Vy'
    'Y2VSBnNvdXJjZQ==');

@$core.Deprecated('Use runtimeDNSRecoveryBeginDescriptor instead')
const RuntimeDNSRecoveryBegin$json = {
  '1': 'RuntimeDNSRecoveryBegin',
  '2': [
    {
      '1': 'ticket',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSRecoveryTicket',
      '10': 'ticket'
    },
    {'1': 'profile_id', '3': 2, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'trigger_operation_id',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'triggerOperationId'
    },
    {'1': 'candidate_id', '3': 4, '4': 1, '5': 9, '10': 'candidateId'},
    {'1': 'host', '3': 5, '4': 1, '5': 9, '10': 'host'},
    {'1': 'query_type', '3': 6, '4': 1, '5': 13, '10': 'queryType'},
    {'1': 'deadline_unix_ms', '3': 7, '4': 1, '5': 3, '10': 'deadlineUnixMs'},
    {'1': 'max_exchanges', '3': 8, '4': 1, '5': 13, '10': 'maxExchanges'},
  ],
};

/// Descriptor for `RuntimeDNSRecoveryBegin`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeDNSRecoveryBeginDescriptor = $convert.base64Decode(
    'ChdSdW50aW1lRE5TUmVjb3ZlcnlCZWdpbhI9CgZ0aWNrZXQYASABKAsyJS5uZXRwaWxvdC52MS'
    '5SdW50aW1lRE5TUmVjb3ZlcnlUaWNrZXRSBnRpY2tldBIdCgpwcm9maWxlX2lkGAIgASgJUglw'
    'cm9maWxlSWQSMAoUdHJpZ2dlcl9vcGVyYXRpb25faWQYAyABKAlSEnRyaWdnZXJPcGVyYXRpb2'
    '5JZBIhCgxjYW5kaWRhdGVfaWQYBCABKAlSC2NhbmRpZGF0ZUlkEhIKBGhvc3QYBSABKAlSBGhv'
    'c3QSHQoKcXVlcnlfdHlwZRgGIAEoDVIJcXVlcnlUeXBlEigKEGRlYWRsaW5lX3VuaXhfbXMYBy'
    'ABKANSDmRlYWRsaW5lVW5peE1zEiMKDW1heF9leGNoYW5nZXMYCCABKA1SDG1heEV4Y2hhbmdl'
    'cw==');

@$core.Deprecated('Use recoverRuntimeDNSRequestDescriptor instead')
const RecoverRuntimeDNSRequest$json = {
  '1': 'RecoverRuntimeDNSRequest',
  '2': [
    {
      '1': 'begin',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSRecoveryBegin',
      '9': 0,
      '10': 'begin'
    },
    {
      '1': 'query',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSRecoveryTicket',
      '9': 0,
      '10': 'query'
    },
    {
      '1': 'cancel',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSRecoveryTicket',
      '9': 0,
      '10': 'cancel'
    },
  ],
  '8': [
    {'1': 'action'},
  ],
};

/// Descriptor for `RecoverRuntimeDNSRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List recoverRuntimeDNSRequestDescriptor = $convert.base64Decode(
    'ChhSZWNvdmVyUnVudGltZUROU1JlcXVlc3QSPAoFYmVnaW4YASABKAsyJC5uZXRwaWxvdC52MS'
    '5SdW50aW1lRE5TUmVjb3ZlcnlCZWdpbkgAUgViZWdpbhI9CgVxdWVyeRgCIAEoCzIlLm5ldHBp'
    'bG90LnYxLlJ1bnRpbWVETlNSZWNvdmVyeVRpY2tldEgAUgVxdWVyeRI/CgZjYW5jZWwYAyABKA'
    'syJS5uZXRwaWxvdC52MS5SdW50aW1lRE5TUmVjb3ZlcnlUaWNrZXRIAFIGY2FuY2VsQggKBmFj'
    'dGlvbg==');

@$core.Deprecated('Use recoverRuntimeDNSResponseDescriptor instead')
const RecoverRuntimeDNSResponse$json = {
  '1': 'RecoverRuntimeDNSResponse',
  '2': [
    {
      '1': 'ticket',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSRecoveryTicket',
      '10': 'ticket'
    },
    {'1': 'profile_id', '3': 2, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'trigger_operation_id',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'triggerOperationId'
    },
    {'1': 'candidate_id', '3': 4, '4': 1, '5': 9, '10': 'candidateId'},
    {'1': 'disposition', '3': 5, '4': 1, '5': 9, '10': 'disposition'},
    {'1': 'reason_code', '3': 6, '4': 1, '5': 9, '10': 'reasonCode'},
    {'1': 'started_unix_ns', '3': 7, '4': 1, '5': 3, '10': 'startedUnixNs'},
    {'1': 'ended_unix_ns', '3': 8, '4': 1, '5': 3, '10': 'endedUnixNs'},
    {
      '1': 'exchange_attempts',
      '3': 9,
      '4': 1,
      '5': 13,
      '10': 'exchangeAttempts'
    },
    {'1': 'cache_applied', '3': 10, '4': 1, '5': 8, '10': 'cacheApplied'},
  ],
};

/// Descriptor for `RecoverRuntimeDNSResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List recoverRuntimeDNSResponseDescriptor = $convert.base64Decode(
    'ChlSZWNvdmVyUnVudGltZUROU1Jlc3BvbnNlEj0KBnRpY2tldBgBIAEoCzIlLm5ldHBpbG90Ln'
    'YxLlJ1bnRpbWVETlNSZWNvdmVyeVRpY2tldFIGdGlja2V0Eh0KCnByb2ZpbGVfaWQYAiABKAlS'
    'CXByb2ZpbGVJZBIwChR0cmlnZ2VyX29wZXJhdGlvbl9pZBgDIAEoCVISdHJpZ2dlck9wZXJhdG'
    'lvbklkEiEKDGNhbmRpZGF0ZV9pZBgEIAEoCVILY2FuZGlkYXRlSWQSIAoLZGlzcG9zaXRpb24Y'
    'BSABKAlSC2Rpc3Bvc2l0aW9uEh8KC3JlYXNvbl9jb2RlGAYgASgJUgpyZWFzb25Db2RlEiYKD3'
    'N0YXJ0ZWRfdW5peF9ucxgHIAEoA1INc3RhcnRlZFVuaXhOcxIiCg1lbmRlZF91bml4X25zGAgg'
    'ASgDUgtlbmRlZFVuaXhOcxIrChFleGNoYW5nZV9hdHRlbXB0cxgJIAEoDVIQZXhjaGFuZ2VBdH'
    'RlbXB0cxIjCg1jYWNoZV9hcHBsaWVkGAogASgIUgxjYWNoZUFwcGxpZWQ=');

@$core.Deprecated('Use runtimeTargetVerificationTicketDescriptor instead')
const RuntimeTargetVerificationTicket$json = {
  '1': 'RuntimeTargetVerificationTicket',
  '2': [
    {'1': 'verification_id', '3': 1, '4': 1, '5': 9, '10': 'verificationId'},
    {
      '1': 'source',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSCaptureSource',
      '10': 'source'
    },
    {
      '1': 'route_snapshot_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'routeSnapshotSha256'
    },
    {
      '1': 'route_snapshot_generation',
      '3': 4,
      '4': 1,
      '5': 4,
      '10': 'routeSnapshotGeneration'
    },
  ],
};

/// Descriptor for `RuntimeTargetVerificationTicket`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetVerificationTicketDescriptor = $convert.base64Decode(
    'Ch9SdW50aW1lVGFyZ2V0VmVyaWZpY2F0aW9uVGlja2V0EicKD3ZlcmlmaWNhdGlvbl9pZBgBIA'
    'EoCVIOdmVyaWZpY2F0aW9uSWQSPAoGc291cmNlGAIgASgLMiQubmV0cGlsb3QudjEuUnVudGlt'
    'ZUROU0NhcHR1cmVTb3VyY2VSBnNvdXJjZRIyChVyb3V0ZV9zbmFwc2hvdF9zaGEyNTYYAyABKA'
    'lSE3JvdXRlU25hcHNob3RTaGEyNTYSOgoZcm91dGVfc25hcHNob3RfZ2VuZXJhdGlvbhgEIAEo'
    'BFIXcm91dGVTbmFwc2hvdEdlbmVyYXRpb24=');

@$core.Deprecated('Use runtimeTargetVerificationHTTPContractDescriptor instead')
const RuntimeTargetVerificationHTTPContract$json = {
  '1': 'RuntimeTargetVerificationHTTPContract',
  '2': [
    {'1': 'path', '3': 1, '4': 1, '5': 9, '10': 'path'},
    {'1': 'status_code', '3': 2, '4': 1, '5': 13, '10': 'statusCode'},
    {'1': 'body_sha256', '3': 3, '4': 1, '5': 9, '10': 'bodySha256'},
    {'1': 'body_limit', '3': 4, '4': 1, '5': 13, '10': 'bodyLimit'},
  ],
};

/// Descriptor for `RuntimeTargetVerificationHTTPContract`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetVerificationHTTPContractDescriptor =
    $convert.base64Decode(
        'CiVSdW50aW1lVGFyZ2V0VmVyaWZpY2F0aW9uSFRUUENvbnRyYWN0EhIKBHBhdGgYASABKAlSBH'
        'BhdGgSHwoLc3RhdHVzX2NvZGUYAiABKA1SCnN0YXR1c0NvZGUSHwoLYm9keV9zaGEyNTYYAyAB'
        'KAlSCmJvZHlTaGEyNTYSHQoKYm9keV9saW1pdBgEIAEoDVIJYm9keUxpbWl0');

@$core.Deprecated('Use runtimeTargetVerificationBeginDescriptor instead')
const RuntimeTargetVerificationBegin$json = {
  '1': 'RuntimeTargetVerificationBegin',
  '2': [
    {
      '1': 'ticket',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationTicket',
      '10': 'ticket'
    },
    {'1': 'profile_id', '3': 2, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'target',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'candidate_tags', '3': 4, '4': 3, '5': 9, '10': 'candidateTags'},
    {'1': 'timeout_ms', '3': 5, '4': 1, '5': 13, '10': 'timeoutMs'},
    {'1': 'deadline_unix_ms', '3': 6, '4': 1, '5': 3, '10': 'deadlineUnixMs'},
    {
      '1': 'http_contract',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationHTTPContract',
      '10': 'httpContract'
    },
    {
      '1': 'fixed_destination_ip',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'fixedDestinationIp'
    },
    {'1': 'use_rule_paths', '3': 9, '4': 1, '5': 8, '10': 'useRulePaths'},
    {
      '1': 'scoped_capture_reference',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'scopedCaptureReference'
    },
    {
      '1': 'scoped_selected_candidate_reference',
      '3': 11,
      '4': 1,
      '5': 9,
      '10': 'scopedSelectedCandidateReference'
    },
    {
      '1': 'verification_mode',
      '3': 12,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'verificationMode',
      '17': true
    },
  ],
  '8': [
    {'1': '_verification_mode'},
  ],
};

/// Descriptor for `RuntimeTargetVerificationBegin`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetVerificationBeginDescriptor = $convert.base64Decode(
    'Ch5SdW50aW1lVGFyZ2V0VmVyaWZpY2F0aW9uQmVnaW4SRAoGdGlja2V0GAEgASgLMiwubmV0cG'
    'lsb3QudjEuUnVudGltZVRhcmdldFZlcmlmaWNhdGlvblRpY2tldFIGdGlja2V0Eh0KCnByb2Zp'
    'bGVfaWQYAiABKAlSCXByb2ZpbGVJZBI6CgZ0YXJnZXQYAyABKAsyIi5uZXRwaWxvdC52MS5SdW'
    '50aW1lVGFyZ2V0SWRlbnRpdHlSBnRhcmdldBIlCg5jYW5kaWRhdGVfdGFncxgEIAMoCVINY2Fu'
    'ZGlkYXRlVGFncxIdCgp0aW1lb3V0X21zGAUgASgNUgl0aW1lb3V0TXMSKAoQZGVhZGxpbmVfdW'
    '5peF9tcxgGIAEoA1IOZGVhZGxpbmVVbml4TXMSVwoNaHR0cF9jb250cmFjdBgHIAEoCzIyLm5l'
    'dHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRWZXJpZmljYXRpb25IVFRQQ29udHJhY3RSDGh0dHBDb2'
    '50cmFjdBIwChRmaXhlZF9kZXN0aW5hdGlvbl9pcBgIIAEoCVISZml4ZWREZXN0aW5hdGlvbklw'
    'EiQKDnVzZV9ydWxlX3BhdGhzGAkgASgIUgx1c2VSdWxlUGF0aHMSOAoYc2NvcGVkX2NhcHR1cm'
    'VfcmVmZXJlbmNlGAogASgJUhZzY29wZWRDYXB0dXJlUmVmZXJlbmNlEk0KI3Njb3BlZF9zZWxl'
    'Y3RlZF9jYW5kaWRhdGVfcmVmZXJlbmNlGAsgASgJUiBzY29wZWRTZWxlY3RlZENhbmRpZGF0ZV'
    'JlZmVyZW5jZRIwChF2ZXJpZmljYXRpb25fbW9kZRgMIAEoCUgAUhB2ZXJpZmljYXRpb25Nb2Rl'
    'iAEBQhQKEl92ZXJpZmljYXRpb25fbW9kZQ==');

@$core
    .Deprecated('Use runtimeTargetVerificationContextRequestDescriptor instead')
const RuntimeTargetVerificationContextRequest$json = {
  '1': 'RuntimeTargetVerificationContextRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
  ],
};

/// Descriptor for `RuntimeTargetVerificationContextRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetVerificationContextRequestDescriptor =
    $convert.base64Decode(
        'CidSdW50aW1lVGFyZ2V0VmVyaWZpY2F0aW9uQ29udGV4dFJlcXVlc3QSHQoKcHJvZmlsZV9pZB'
        'gBIAEoCVIJcHJvZmlsZUlk');

@$core.Deprecated('Use runtimeTargetVerificationContextDescriptor instead')
const RuntimeTargetVerificationContext$json = {
  '1': 'RuntimeTargetVerificationContext',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'source',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeDNSCaptureSource',
      '10': 'source'
    },
    {
      '1': 'route_snapshot_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'routeSnapshotSha256'
    },
    {
      '1': 'route_snapshot_generation',
      '3': 4,
      '4': 1,
      '5': 4,
      '10': 'routeSnapshotGeneration'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeTargetVerificationContext`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetVerificationContextDescriptor = $convert.base64Decode(
    'CiBSdW50aW1lVGFyZ2V0VmVyaWZpY2F0aW9uQ29udGV4dBIdCgpwcm9maWxlX2lkGAEgASgJUg'
    'lwcm9maWxlSWQSPAoGc291cmNlGAIgASgLMiQubmV0cGlsb3QudjEuUnVudGltZUROU0NhcHR1'
    'cmVTb3VyY2VSBnNvdXJjZRIyChVyb3V0ZV9zbmFwc2hvdF9zaGEyNTYYAyABKAlSE3JvdXRlU2'
    '5hcHNob3RTaGEyNTYSOgoZcm91dGVfc25hcHNob3RfZ2VuZXJhdGlvbhgEIAEoBFIXcm91dGVT'
    'bmFwc2hvdEdlbmVyYXRpb24SLQoTdmFsaWRfdW50aWxfdW5peF9tcxgFIAEoA1IQdmFsaWRVbn'
    'RpbFVuaXhNcw==');

@$core.Deprecated('Use verifyRuntimeTargetRequestDescriptor instead')
const VerifyRuntimeTargetRequest$json = {
  '1': 'VerifyRuntimeTargetRequest',
  '2': [
    {
      '1': 'begin',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationBegin',
      '9': 0,
      '10': 'begin'
    },
    {
      '1': 'query',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationTicket',
      '9': 0,
      '10': 'query'
    },
    {
      '1': 'cancel',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationTicket',
      '9': 0,
      '10': 'cancel'
    },
    {
      '1': 'context',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationContextRequest',
      '9': 0,
      '10': 'context'
    },
  ],
  '8': [
    {'1': 'action'},
  ],
};

/// Descriptor for `VerifyRuntimeTargetRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List verifyRuntimeTargetRequestDescriptor = $convert.base64Decode(
    'ChpWZXJpZnlSdW50aW1lVGFyZ2V0UmVxdWVzdBJDCgViZWdpbhgBIAEoCzIrLm5ldHBpbG90Ln'
    'YxLlJ1bnRpbWVUYXJnZXRWZXJpZmljYXRpb25CZWdpbkgAUgViZWdpbhJECgVxdWVyeRgCIAEo'
    'CzIsLm5ldHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRWZXJpZmljYXRpb25UaWNrZXRIAFIFcXVlcn'
    'kSRgoGY2FuY2VsGAMgASgLMiwubmV0cGlsb3QudjEuUnVudGltZVRhcmdldFZlcmlmaWNhdGlv'
    'blRpY2tldEgAUgZjYW5jZWwSUAoHY29udGV4dBgEIAEoCzI0Lm5ldHBpbG90LnYxLlJ1bnRpbW'
    'VUYXJnZXRWZXJpZmljYXRpb25Db250ZXh0UmVxdWVzdEgAUgdjb250ZXh0QggKBmFjdGlvbg==');

@$core.Deprecated('Use runtimeTargetVerificationLayerDescriptor instead')
const RuntimeTargetVerificationLayer$json = {
  '1': 'RuntimeTargetVerificationLayer',
  '2': [
    {'1': 'name', '3': 1, '4': 1, '5': 9, '10': 'name'},
    {'1': 'outcome', '3': 2, '4': 1, '5': 9, '10': 'outcome'},
    {'1': 'failure', '3': 3, '4': 1, '5': 9, '10': 'failure'},
  ],
};

/// Descriptor for `RuntimeTargetVerificationLayer`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetVerificationLayerDescriptor =
    $convert.base64Decode(
        'Ch5SdW50aW1lVGFyZ2V0VmVyaWZpY2F0aW9uTGF5ZXISEgoEbmFtZRgBIAEoCVIEbmFtZRIYCg'
        'dvdXRjb21lGAIgASgJUgdvdXRjb21lEhgKB2ZhaWx1cmUYAyABKAlSB2ZhaWx1cmU=');

@$core.Deprecated('Use runtimeTargetVerificationResultDescriptor instead')
const RuntimeTargetVerificationResult$json = {
  '1': 'RuntimeTargetVerificationResult',
  '2': [
    {'1': 'path', '3': 1, '4': 1, '5': 9, '10': 'path'},
    {
      '1': 'target',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {
      '1': 'layers',
      '3': 3,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationLayer',
      '10': 'layers'
    },
    {'1': 'context_valid', '3': 4, '4': 1, '5': 8, '10': 'contextValid'},
    {'1': 'elapsed_ms', '3': 5, '4': 1, '5': 3, '10': 'elapsedMs'},
    {'1': 'read_bytes', '3': 6, '4': 1, '5': 13, '10': 'readBytes'},
    {'1': 'written_bytes', '3': 7, '4': 1, '5': 13, '10': 'writtenBytes'},
    {
      '1': 'certificate_sha256',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'certificateSha256'
    },
    {'1': 'http_contract_id', '3': 9, '4': 1, '5': 9, '10': 'httpContractId'},
    {'1': 'http_status', '3': 10, '4': 1, '5': 13, '10': 'httpStatus'},
    {'1': 'body_bytes', '3': 11, '4': 1, '5': 13, '10': 'bodyBytes'},
    {'1': 'body_complete', '3': 12, '4': 1, '5': 8, '10': 'bodyComplete'},
    {'1': 'body_sha256', '3': 13, '4': 1, '5': 9, '10': 'bodySha256'},
    {'1': 'actual_adapter', '3': 14, '4': 1, '5': 9, '10': 'actualAdapter'},
    {'1': 'actual_chain', '3': 15, '4': 3, '5': 9, '10': 'actualChain'},
    {
      '1': 'negotiated_alpn',
      '3': 16,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'negotiatedAlpn',
      '17': true
    },
    {
      '1': 'quic_handshake_ms',
      '3': 17,
      '4': 1,
      '5': 13,
      '9': 1,
      '10': 'quicHandshakeMs',
      '17': true
    },
  ],
  '8': [
    {'1': '_negotiated_alpn'},
    {'1': '_quic_handshake_ms'},
  ],
};

/// Descriptor for `RuntimeTargetVerificationResult`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetVerificationResultDescriptor = $convert.base64Decode(
    'Ch9SdW50aW1lVGFyZ2V0VmVyaWZpY2F0aW9uUmVzdWx0EhIKBHBhdGgYASABKAlSBHBhdGgSOg'
    'oGdGFyZ2V0GAIgASgLMiIubmV0cGlsb3QudjEuUnVudGltZVRhcmdldElkZW50aXR5UgZ0YXJn'
    'ZXQSQwoGbGF5ZXJzGAMgAygLMisubmV0cGlsb3QudjEuUnVudGltZVRhcmdldFZlcmlmaWNhdG'
    'lvbkxheWVyUgZsYXllcnMSIwoNY29udGV4dF92YWxpZBgEIAEoCFIMY29udGV4dFZhbGlkEh0K'
    'CmVsYXBzZWRfbXMYBSABKANSCWVsYXBzZWRNcxIdCgpyZWFkX2J5dGVzGAYgASgNUglyZWFkQn'
    'l0ZXMSIwoNd3JpdHRlbl9ieXRlcxgHIAEoDVIMd3JpdHRlbkJ5dGVzEi0KEmNlcnRpZmljYXRl'
    'X3NoYTI1NhgIIAEoCVIRY2VydGlmaWNhdGVTaGEyNTYSKAoQaHR0cF9jb250cmFjdF9pZBgJIA'
    'EoCVIOaHR0cENvbnRyYWN0SWQSHwoLaHR0cF9zdGF0dXMYCiABKA1SCmh0dHBTdGF0dXMSHQoK'
    'Ym9keV9ieXRlcxgLIAEoDVIJYm9keUJ5dGVzEiMKDWJvZHlfY29tcGxldGUYDCABKAhSDGJvZH'
    'lDb21wbGV0ZRIfCgtib2R5X3NoYTI1NhgNIAEoCVIKYm9keVNoYTI1NhIlCg5hY3R1YWxfYWRh'
    'cHRlchgOIAEoCVINYWN0dWFsQWRhcHRlchIhCgxhY3R1YWxfY2hhaW4YDyADKAlSC2FjdHVhbE'
    'NoYWluEiwKD25lZ290aWF0ZWRfYWxwbhgQIAEoCUgAUg5uZWdvdGlhdGVkQWxwbogBARIvChFx'
    'dWljX2hhbmRzaGFrZV9tcxgRIAEoDUgBUg9xdWljSGFuZHNoYWtlTXOIAQFCEgoQX25lZ290aW'
    'F0ZWRfYWxwbkIUChJfcXVpY19oYW5kc2hha2VfbXM=');

@$core.Deprecated('Use verifyRuntimeTargetResponseDescriptor instead')
const VerifyRuntimeTargetResponse$json = {
  '1': 'VerifyRuntimeTargetResponse',
  '2': [
    {
      '1': 'ticket',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationTicket',
      '10': 'ticket'
    },
    {'1': 'profile_id', '3': 2, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'target',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'disposition', '3': 4, '4': 1, '5': 9, '10': 'disposition'},
    {'1': 'reason_code', '3': 5, '4': 1, '5': 9, '10': 'reasonCode'},
    {'1': 'started_unix_ns', '3': 6, '4': 1, '5': 3, '10': 'startedUnixNs'},
    {'1': 'ended_unix_ns', '3': 7, '4': 1, '5': 3, '10': 'endedUnixNs'},
    {'1': 'manual_scope', '3': 8, '4': 1, '5': 9, '10': 'manualScope'},
    {'1': 'rule_fingerprint', '3': 9, '4': 1, '5': 9, '10': 'ruleFingerprint'},
    {'1': 'original_adapter', '3': 10, '4': 1, '5': 9, '10': 'originalAdapter'},
    {'1': 'constraint_class', '3': 11, '4': 1, '5': 9, '10': 'constraintClass'},
    {
      '1': 'plan_identity_sha256',
      '3': 12,
      '4': 1,
      '5': 9,
      '10': 'planIdentitySha256'
    },
    {
      '1': 'learning_scope_identity',
      '3': 13,
      '4': 1,
      '5': 9,
      '10': 'learningScopeIdentity'
    },
    {
      '1': 'learning_scope_epoch',
      '3': 14,
      '4': 1,
      '5': 4,
      '10': 'learningScopeEpoch'
    },
    {'1': 'target_epoch', '3': 15, '4': 1, '5': 4, '10': 'targetEpoch'},
    {'1': 'dns_exchanges', '3': 16, '4': 1, '5': 13, '10': 'dnsExchanges'},
    {
      '1': 'native_calls_pending',
      '3': 17,
      '4': 1,
      '5': 8,
      '10': 'nativeCallsPending'
    },
    {
      '1': 'results',
      '3': 18,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationResult',
      '10': 'results'
    },
    {
      '1': 'context',
      '3': 19,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationContext',
      '10': 'context'
    },
    {
      '1': 'fixed_destination_ip',
      '3': 20,
      '4': 1,
      '5': 9,
      '10': 'fixedDestinationIp'
    },
    {
      '1': 'comparison_identity_sha256',
      '3': 21,
      '4': 1,
      '5': 9,
      '10': 'comparisonIdentitySha256'
    },
    {
      '1': 'rule_explanation',
      '3': 22,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetRuleExplanation',
      '10': 'ruleExplanation'
    },
    {
      '1': 'verification_mode',
      '3': 23,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'verificationMode',
      '17': true
    },
  ],
  '8': [
    {'1': '_verification_mode'},
  ],
};

/// Descriptor for `VerifyRuntimeTargetResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List verifyRuntimeTargetResponseDescriptor = $convert.base64Decode(
    'ChtWZXJpZnlSdW50aW1lVGFyZ2V0UmVzcG9uc2USRAoGdGlja2V0GAEgASgLMiwubmV0cGlsb3'
    'QudjEuUnVudGltZVRhcmdldFZlcmlmaWNhdGlvblRpY2tldFIGdGlja2V0Eh0KCnByb2ZpbGVf'
    'aWQYAiABKAlSCXByb2ZpbGVJZBI6CgZ0YXJnZXQYAyABKAsyIi5uZXRwaWxvdC52MS5SdW50aW'
    '1lVGFyZ2V0SWRlbnRpdHlSBnRhcmdldBIgCgtkaXNwb3NpdGlvbhgEIAEoCVILZGlzcG9zaXRp'
    'b24SHwoLcmVhc29uX2NvZGUYBSABKAlSCnJlYXNvbkNvZGUSJgoPc3RhcnRlZF91bml4X25zGA'
    'YgASgDUg1zdGFydGVkVW5peE5zEiIKDWVuZGVkX3VuaXhfbnMYByABKANSC2VuZGVkVW5peE5z'
    'EiEKDG1hbnVhbF9zY29wZRgIIAEoCVILbWFudWFsU2NvcGUSKQoQcnVsZV9maW5nZXJwcmludB'
    'gJIAEoCVIPcnVsZUZpbmdlcnByaW50EikKEG9yaWdpbmFsX2FkYXB0ZXIYCiABKAlSD29yaWdp'
    'bmFsQWRhcHRlchIpChBjb25zdHJhaW50X2NsYXNzGAsgASgJUg9jb25zdHJhaW50Q2xhc3MSMA'
    'oUcGxhbl9pZGVudGl0eV9zaGEyNTYYDCABKAlSEnBsYW5JZGVudGl0eVNoYTI1NhI2ChdsZWFy'
    'bmluZ19zY29wZV9pZGVudGl0eRgNIAEoCVIVbGVhcm5pbmdTY29wZUlkZW50aXR5EjAKFGxlYX'
    'JuaW5nX3Njb3BlX2Vwb2NoGA4gASgEUhJsZWFybmluZ1Njb3BlRXBvY2gSIQoMdGFyZ2V0X2Vw'
    'b2NoGA8gASgEUgt0YXJnZXRFcG9jaBIjCg1kbnNfZXhjaGFuZ2VzGBAgASgNUgxkbnNFeGNoYW'
    '5nZXMSMAoUbmF0aXZlX2NhbGxzX3BlbmRpbmcYESABKAhSEm5hdGl2ZUNhbGxzUGVuZGluZxJG'
    'CgdyZXN1bHRzGBIgAygLMiwubmV0cGlsb3QudjEuUnVudGltZVRhcmdldFZlcmlmaWNhdGlvbl'
    'Jlc3VsdFIHcmVzdWx0cxJHCgdjb250ZXh0GBMgASgLMi0ubmV0cGlsb3QudjEuUnVudGltZVRh'
    'cmdldFZlcmlmaWNhdGlvbkNvbnRleHRSB2NvbnRleHQSMAoUZml4ZWRfZGVzdGluYXRpb25faX'
    'AYFCABKAlSEmZpeGVkRGVzdGluYXRpb25JcBI8Chpjb21wYXJpc29uX2lkZW50aXR5X3NoYTI1'
    'NhgVIAEoCVIYY29tcGFyaXNvbklkZW50aXR5U2hhMjU2ElQKEHJ1bGVfZXhwbGFuYXRpb24YFi'
    'ABKAsyKS5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0UnVsZUV4cGxhbmF0aW9uUg9ydWxlRXhw'
    'bGFuYXRpb24SMAoRdmVyaWZpY2F0aW9uX21vZGUYFyABKAlIAFIQdmVyaWZpY2F0aW9uTW9kZY'
    'gBAUIUChJfdmVyaWZpY2F0aW9uX21vZGU=');

@$core.Deprecated('Use runtimeTargetRuleExplanationDescriptor instead')
const RuntimeTargetRuleExplanation$json = {
  '1': 'RuntimeTargetRuleExplanation',
  '2': [
    {'1': 'status', '3': 1, '4': 1, '5': 9, '10': 'status'},
    {'1': 'reason_code', '3': 2, '4': 1, '5': 9, '10': 'reasonCode'},
    {'1': 'snapshot_sha256', '3': 3, '4': 1, '5': 9, '10': 'snapshotSha256'},
    {
      '1': 'configuration_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {'1': 'native_revision', '3': 5, '4': 1, '5': 9, '10': 'nativeRevision'},
    {'1': 'matched_index', '3': 6, '4': 1, '5': 13, '10': 'matchedIndex'},
    {
      '1': 'matched_fingerprint',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'matchedFingerprint'
    },
    {'1': 'original_path', '3': 8, '4': 1, '5': 9, '10': 'originalPath'},
    {
      '1': 'later',
      '3': 9,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetRuleShadowRow',
      '10': 'later'
    },
    {'1': 'total_rules', '3': 10, '4': 1, '5': 13, '10': 'totalRules'},
    {'1': 'complete', '3': 11, '4': 1, '5': 8, '10': 'complete'},
    {'1': 'rows_truncated', '3': 12, '4': 1, '5': 8, '10': 'rowsTruncated'},
    {
      '1': 'captured_at_unix_ms',
      '3': 13,
      '4': 1,
      '5': 3,
      '10': 'capturedAtUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 14,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeTargetRuleExplanation`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetRuleExplanationDescriptor = $convert.base64Decode(
    'ChxSdW50aW1lVGFyZ2V0UnVsZUV4cGxhbmF0aW9uEhYKBnN0YXR1cxgBIAEoCVIGc3RhdHVzEh'
    '8KC3JlYXNvbl9jb2RlGAIgASgJUgpyZWFzb25Db2RlEicKD3NuYXBzaG90X3NoYTI1NhgDIAEo'
    'CVIOc25hcHNob3RTaGEyNTYSNQoWY29uZmlndXJhdGlvbl9yZXZpc2lvbhgEIAEoCVIVY29uZm'
    'lndXJhdGlvblJldmlzaW9uEicKD25hdGl2ZV9yZXZpc2lvbhgFIAEoCVIObmF0aXZlUmV2aXNp'
    'b24SIwoNbWF0Y2hlZF9pbmRleBgGIAEoDVIMbWF0Y2hlZEluZGV4Ei8KE21hdGNoZWRfZmluZ2'
    'VycHJpbnQYByABKAlSEm1hdGNoZWRGaW5nZXJwcmludBIjCg1vcmlnaW5hbF9wYXRoGAggASgJ'
    'UgxvcmlnaW5hbFBhdGgSPQoFbGF0ZXIYCSADKAsyJy5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2'
    'V0UnVsZVNoYWRvd1Jvd1IFbGF0ZXISHwoLdG90YWxfcnVsZXMYCiABKA1SCnRvdGFsUnVsZXMS'
    'GgoIY29tcGxldGUYCyABKAhSCGNvbXBsZXRlEiUKDnJvd3NfdHJ1bmNhdGVkGAwgASgIUg1yb3'
    'dzVHJ1bmNhdGVkEi0KE2NhcHR1cmVkX2F0X3VuaXhfbXMYDSABKANSEGNhcHR1cmVkQXRVbml4'
    'TXMSLQoTdmFsaWRfdW50aWxfdW5peF9tcxgOIAEoA1IQdmFsaWRVbnRpbFVuaXhNcw==');

@$core.Deprecated('Use runtimeTargetRuleShadowRowDescriptor instead')
const RuntimeTargetRuleShadowRow$json = {
  '1': 'RuntimeTargetRuleShadowRow',
  '2': [
    {'1': 'index', '3': 1, '4': 1, '5': 13, '10': 'index'},
    {'1': 'fingerprint', '3': 2, '4': 1, '5': 9, '10': 'fingerprint'},
    {'1': 'path', '3': 3, '4': 1, '5': 9, '10': 'path'},
    {'1': 'predicate_result', '3': 4, '4': 1, '5': 9, '10': 'predicateResult'},
  ],
};

/// Descriptor for `RuntimeTargetRuleShadowRow`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTargetRuleShadowRowDescriptor =
    $convert.base64Decode(
        'ChpSdW50aW1lVGFyZ2V0UnVsZVNoYWRvd1JvdxIUCgVpbmRleBgBIAEoDVIFaW5kZXgSIAoLZm'
        'luZ2VycHJpbnQYAiABKAlSC2ZpbmdlcnByaW50EhIKBHBhdGgYAyABKAlSBHBhdGgSKQoQcHJl'
        'ZGljYXRlX3Jlc3VsdBgEIAEoCVIPcHJlZGljYXRlUmVzdWx0');

@$core.Deprecated('Use runtimeTemporaryTargetBoundPathDescriptor instead')
const RuntimeTemporaryTargetBoundPath$json = {
  '1': 'RuntimeTemporaryTargetBoundPath',
  '2': [
    {
      '1': 'path',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'path'
    },
    {'1': 'profile_id', '3': 2, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'profile_content_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'profileContentSha256'
    },
    {'1': 'graph_generation', '3': 4, '4': 1, '5': 4, '10': 'graphGeneration'},
  ],
};

/// Descriptor for `RuntimeTemporaryTargetBoundPath`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetBoundPathDescriptor =
    $convert.base64Decode(
        'Ch9SdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Qm91bmRQYXRoEigKBHBhdGgYASABKAsyFC5uZXRwaW'
        'xvdC52MS5QYXRoUmVmUgRwYXRoEh0KCnByb2ZpbGVfaWQYAiABKAlSCXByb2ZpbGVJZBI0ChZw'
        'cm9maWxlX2NvbnRlbnRfc2hhMjU2GAMgASgJUhRwcm9maWxlQ29udGVudFNoYTI1NhIpChBncm'
        'FwaF9nZW5lcmF0aW9uGAQgASgEUg9ncmFwaEdlbmVyYXRpb24=');

@$core.Deprecated('Use runtimeTemporaryTargetObservationRefDescriptor instead')
const RuntimeTemporaryTargetObservationRef$json = {
  '1': 'RuntimeTemporaryTargetObservationRef',
  '2': [
    {
      '1': 'scope_identity_sha256',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'scopeIdentitySha256'
    },
    {'1': 'scope_epoch', '3': 2, '4': 1, '5': 4, '10': 'scopeEpoch'},
    {
      '1': 'target',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'target_epoch', '3': 4, '4': 1, '5': 4, '10': 'targetEpoch'},
    {'1': 'attempt_id', '3': 5, '4': 1, '5': 9, '10': 'attemptId'},
    {'1': 'stage', '3': 6, '4': 1, '5': 9, '10': 'stage'},
  ],
};

/// Descriptor for `RuntimeTemporaryTargetObservationRef`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetObservationRefDescriptor =
    $convert.base64Decode(
        'CiRSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0T2JzZXJ2YXRpb25SZWYSMgoVc2NvcGVfaWRlbnRpdH'
        'lfc2hhMjU2GAEgASgJUhNzY29wZUlkZW50aXR5U2hhMjU2Eh8KC3Njb3BlX2Vwb2NoGAIgASgE'
        'UgpzY29wZUVwb2NoEjoKBnRhcmdldBgDIAEoCzIiLm5ldHBpbG90LnYxLlJ1bnRpbWVUYXJnZX'
        'RJZGVudGl0eVIGdGFyZ2V0EiEKDHRhcmdldF9lcG9jaBgEIAEoBFILdGFyZ2V0RXBvY2gSHQoK'
        'YXR0ZW1wdF9pZBgFIAEoCVIJYXR0ZW1wdElkEhQKBXN0YWdlGAYgASgJUgVzdGFnZQ==');

@$core.Deprecated('Use runtimeTemporaryTargetVerifiedAddressDescriptor instead')
const RuntimeTemporaryTargetVerifiedAddress$json = {
  '1': 'RuntimeTemporaryTargetVerifiedAddress',
  '2': [
    {'1': 'address', '3': 1, '4': 1, '5': 9, '10': 'address'},
    {
      '1': 'verification_identity_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'verificationIdentitySha256'
    },
    {
      '1': 'verified_at_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '10': 'verifiedAtUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetVerifiedAddress`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetVerifiedAddressDescriptor =
    $convert.base64Decode(
        'CiVSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0VmVyaWZpZWRBZGRyZXNzEhgKB2FkZHJlc3MYASABKA'
        'lSB2FkZHJlc3MSQAocdmVyaWZpY2F0aW9uX2lkZW50aXR5X3NoYTI1NhgCIAEoCVIadmVyaWZp'
        'Y2F0aW9uSWRlbnRpdHlTaGEyNTYSLQoTdmVyaWZpZWRfYXRfdW5peF9tcxgDIAEoA1IQdmVyaW'
        'ZpZWRBdFVuaXhNcxItChN2YWxpZF91bnRpbF91bml4X21zGAQgASgDUhB2YWxpZFVudGlsVW5p'
        'eE1z');

@$core.Deprecated('Use runtimeTemporaryTargetDomainAddressesDescriptor instead')
const RuntimeTemporaryTargetDomainAddresses$json = {
  '1': 'RuntimeTemporaryTargetDomainAddresses',
  '2': [
    {
      '1': 'target',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {
      '1': 'addresses',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetVerifiedAddress',
      '10': 'addresses'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetDomainAddresses`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetDomainAddressesDescriptor =
    $convert.base64Decode(
        'CiVSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0RG9tYWluQWRkcmVzc2VzEjoKBnRhcmdldBgBIAEoCz'
        'IiLm5ldHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRJZGVudGl0eVIGdGFyZ2V0ElAKCWFkZHJlc3Nl'
        'cxgCIAMoCzIyLm5ldHBpbG90LnYxLlJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRWZXJpZmllZEFkZH'
        'Jlc3NSCWFkZHJlc3Nlcw==');

@$core.Deprecated('Use runtimeTemporaryTargetMatchScopeDescriptor instead')
const RuntimeTemporaryTargetMatchScope$json = {
  '1': 'RuntimeTemporaryTargetMatchScope',
  '2': [
    {
      '1': 'exact_target',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '9': 0,
      '10': 'exactTarget'
    },
    {
      '1': 'domain_and_verified_addresses',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetDomainAddresses',
      '9': 0,
      '10': 'domainAndVerifiedAddresses'
    },
  ],
  '8': [
    {'1': 'scope'},
  ],
};

/// Descriptor for `RuntimeTemporaryTargetMatchScope`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetMatchScopeDescriptor = $convert.base64Decode(
    'CiBSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0TWF0Y2hTY29wZRJHCgxleGFjdF90YXJnZXQYASABKA'
    'syIi5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0SWRlbnRpdHlIAFILZXhhY3RUYXJnZXQSdwod'
    'ZG9tYWluX2FuZF92ZXJpZmllZF9hZGRyZXNzZXMYAiABKAsyMi5uZXRwaWxvdC52MS5SdW50aW'
    '1lVGVtcG9yYXJ5VGFyZ2V0RG9tYWluQWRkcmVzc2VzSABSGmRvbWFpbkFuZFZlcmlmaWVkQWRk'
    'cmVzc2VzQgcKBXNjb3Bl');

@$core.Deprecated('Use runtimeTemporaryTargetRuleBindingDescriptor instead')
const RuntimeTemporaryTargetRuleBinding$json = {
  '1': 'RuntimeTemporaryTargetRuleBinding',
  '2': [
    {'1': 'rule_space', '3': 1, '4': 1, '5': 9, '10': 'ruleSpace'},
    {
      '1': 'rule_index',
      '3': 2,
      '4': 1,
      '5': 13,
      '9': 0,
      '10': 'ruleIndex',
      '17': true
    },
    {'1': 'rule_fingerprint', '3': 3, '4': 1, '5': 9, '10': 'ruleFingerprint'},
    {'1': 'resolution_kind', '3': 4, '4': 1, '5': 9, '10': 'resolutionKind'},
    {
      '1': 'original_path',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetBoundPath',
      '10': 'originalPath'
    },
    {
      '1': 'constraint_sha256',
      '3': 6,
      '4': 1,
      '5': 9,
      '10': 'constraintSha256'
    },
  ],
  '8': [
    {'1': '_rule_index'},
  ],
};

/// Descriptor for `RuntimeTemporaryTargetRuleBinding`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetRuleBindingDescriptor = $convert.base64Decode(
    'CiFSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0UnVsZUJpbmRpbmcSHQoKcnVsZV9zcGFjZRgBIAEoCV'
    'IJcnVsZVNwYWNlEiIKCnJ1bGVfaW5kZXgYAiABKA1IAFIJcnVsZUluZGV4iAEBEikKEHJ1bGVf'
    'ZmluZ2VycHJpbnQYAyABKAlSD3J1bGVGaW5nZXJwcmludBInCg9yZXNvbHV0aW9uX2tpbmQYBC'
    'ABKAlSDnJlc29sdXRpb25LaW5kElEKDW9yaWdpbmFsX3BhdGgYBSABKAsyLC5uZXRwaWxvdC52'
    'MS5SdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Qm91bmRQYXRoUgxvcmlnaW5hbFBhdGgSKwoRY29uc3'
    'RyYWludF9zaGEyNTYYBiABKAlSEGNvbnN0cmFpbnRTaGEyNTZCDQoLX3J1bGVfaW5kZXg=');

@$core.Deprecated('Use runtimeTemporaryTargetRouteAuthorityDescriptor instead')
const RuntimeTemporaryTargetRouteAuthority$json = {
  '1': 'RuntimeTemporaryTargetRouteAuthority',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'profile_content_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'profileContentSha256'
    },
    {
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {'1': 'owner_epoch', '3': 4, '4': 1, '5': 9, '10': 'ownerEpoch'},
    {'1': 'artifact_sha256', '3': 5, '4': 1, '5': 9, '10': 'artifactSha256'},
    {
      '1': 'catalog_identity_sha256',
      '3': 6,
      '4': 1,
      '5': 9,
      '10': 'catalogIdentitySha256'
    },
    {'1': 'native_epoch', '3': 7, '4': 1, '5': 4, '10': 'nativeEpoch'},
    {'1': 'rule_revision', '3': 8, '4': 1, '5': 9, '10': 'ruleRevision'},
    {'1': 'proxy_revision', '3': 9, '4': 1, '5': 9, '10': 'proxyRevision'},
    {'1': 'policy_sha256', '3': 10, '4': 1, '5': 9, '10': 'policySha256'},
    {'1': 'graph_sha256', '3': 11, '4': 1, '5': 9, '10': 'graphSha256'},
    {'1': 'graph_generation', '3': 12, '4': 1, '5': 4, '10': 'graphGeneration'},
    {
      '1': 'network_context_id',
      '3': 13,
      '4': 1,
      '5': 9,
      '10': 'networkContextId'
    },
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
    {'1': 'dns_epoch', '3': 16, '4': 1, '5': 4, '10': 'dnsEpoch'},
    {'1': 'route_epoch', '3': 17, '4': 1, '5': 4, '10': 'routeEpoch'},
    {
      '1': 'transport',
      '3': 18,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeNetworkTransport',
      '10': 'transport'
    },
    {'1': 'metered', '3': 19, '4': 1, '5': 8, '10': 'metered'},
    {'1': 'ipv4_available', '3': 20, '4': 1, '5': 8, '10': 'ipv4Available'},
    {'1': 'ipv6_available', '3': 21, '4': 1, '5': 8, '10': 'ipv6Available'},
    {
      '1': 'rule',
      '3': 22,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRuleBinding',
      '10': 'rule'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetRouteAuthority`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetRouteAuthorityDescriptor = $convert.base64Decode(
    'CiRSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVBdXRob3JpdHkSHQoKcHJvZmlsZV9pZBgBIA'
    'EoCVIJcHJvZmlsZUlkEjQKFnByb2ZpbGVfY29udGVudF9zaGEyNTYYAiABKAlSFHByb2ZpbGVD'
    'b250ZW50U2hhMjU2EjUKFmNvbmZpZ3VyYXRpb25fcmV2aXNpb24YAyABKAlSFWNvbmZpZ3VyYX'
    'Rpb25SZXZpc2lvbhIfCgtvd25lcl9lcG9jaBgEIAEoCVIKb3duZXJFcG9jaBInCg9hcnRpZmFj'
    'dF9zaGEyNTYYBSABKAlSDmFydGlmYWN0U2hhMjU2EjYKF2NhdGFsb2dfaWRlbnRpdHlfc2hhMj'
    'U2GAYgASgJUhVjYXRhbG9nSWRlbnRpdHlTaGEyNTYSIQoMbmF0aXZlX2Vwb2NoGAcgASgEUgtu'
    'YXRpdmVFcG9jaBIjCg1ydWxlX3JldmlzaW9uGAggASgJUgxydWxlUmV2aXNpb24SJQoOcHJveH'
    'lfcmV2aXNpb24YCSABKAlSDXByb3h5UmV2aXNpb24SIwoNcG9saWN5X3NoYTI1NhgKIAEoCVIM'
    'cG9saWN5U2hhMjU2EiEKDGdyYXBoX3NoYTI1NhgLIAEoCVILZ3JhcGhTaGEyNTYSKQoQZ3JhcG'
    'hfZ2VuZXJhdGlvbhgMIAEoBFIPZ3JhcGhHZW5lcmF0aW9uEiwKEm5ldHdvcmtfY29udGV4dF9p'
    'ZBgNIAEoCVIQbmV0d29ya0NvbnRleHRJZBI8ChphbmRyb2lkX25ldHdvcmtfZ2VuZXJhdGlvbh'
    'gOIAEoBFIYYW5kcm9pZE5ldHdvcmtHZW5lcmF0aW9uEi0KEm5ldHdvcmtfZ2VuZXJhdGlvbhgP'
    'IAEoBFIRbmV0d29ya0dlbmVyYXRpb24SGwoJZG5zX2Vwb2NoGBAgASgEUghkbnNFcG9jaBIfCg'
    'tyb3V0ZV9lcG9jaBgRIAEoBFIKcm91dGVFcG9jaBJCCgl0cmFuc3BvcnQYEiABKA4yJC5uZXRw'
    'aWxvdC52MS5SdW50aW1lTmV0d29ya1RyYW5zcG9ydFIJdHJhbnNwb3J0EhgKB21ldGVyZWQYEy'
    'ABKAhSB21ldGVyZWQSJQoOaXB2NF9hdmFpbGFibGUYFCABKAhSDWlwdjRBdmFpbGFibGUSJQoO'
    'aXB2Nl9hdmFpbGFibGUYFSABKAhSDWlwdjZBdmFpbGFibGUSQgoEcnVsZRgWIAEoCzIuLm5ldH'
    'BpbG90LnYxLlJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRSdWxlQmluZGluZ1IEcnVsZQ==');

@$core.Deprecated(
    'Use runtimeTemporaryTargetRouteExecutionStatusDescriptor instead')
const RuntimeTemporaryTargetRouteExecutionStatus$json = {
  '1': 'RuntimeTemporaryTargetRouteExecutionStatus',
  '2': [
    {
      '1': 'state',
      '3': 1,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeTemporaryTargetExecutionState',
      '10': 'state'
    },
    {'1': 'reason_code', '3': 2, '4': 1, '5': 9, '10': 'reasonCode'},
    {
      '1': 'observed_at_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
    {'1': 'snapshot_sha256', '3': 4, '4': 1, '5': 9, '10': 'snapshotSha256'},
    {
      '1': 'snapshot_generation',
      '3': 5,
      '4': 1,
      '5': 4,
      '10': 'snapshotGeneration'
    },
    {
      '1': 'temporary_routes_epoch',
      '3': 6,
      '4': 1,
      '5': 4,
      '10': 'temporaryRoutesEpoch'
    },
    {
      '1': 'collection_identity_sha256',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'collectionIdentitySha256'
    },
    {'1': 'record_id', '3': 8, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'record_revision', '3': 9, '4': 1, '5': 4, '10': 'recordRevision'},
    {
      '1': 'record_identity_sha256',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'recordIdentitySha256'
    },
    {
      '1': 'execution_identity_sha256',
      '3': 11,
      '4': 1,
      '5': 9,
      '10': 'executionIdentitySha256'
    },
    {'1': 'owner_epoch', '3': 12, '4': 1, '5': 9, '10': 'ownerEpoch'},
    {
      '1': 'installation_reference',
      '3': 13,
      '4': 1,
      '5': 9,
      '10': 'installationReference'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetRouteExecutionStatus`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetRouteExecutionStatusDescriptor = $convert.base64Decode(
    'CipSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVFeGVjdXRpb25TdGF0dXMSRwoFc3RhdGUYAS'
    'ABKA4yMS5uZXRwaWxvdC52MS5SdW50aW1lVGVtcG9yYXJ5VGFyZ2V0RXhlY3V0aW9uU3RhdGVS'
    'BXN0YXRlEh8KC3JlYXNvbl9jb2RlGAIgASgJUgpyZWFzb25Db2RlEi0KE29ic2VydmVkX2F0X3'
    'VuaXhfbXMYAyABKANSEG9ic2VydmVkQXRVbml4TXMSJwoPc25hcHNob3Rfc2hhMjU2GAQgASgJ'
    'Ug5zbmFwc2hvdFNoYTI1NhIvChNzbmFwc2hvdF9nZW5lcmF0aW9uGAUgASgEUhJzbmFwc2hvdE'
    'dlbmVyYXRpb24SNAoWdGVtcG9yYXJ5X3JvdXRlc19lcG9jaBgGIAEoBFIUdGVtcG9yYXJ5Um91'
    'dGVzRXBvY2gSPAoaY29sbGVjdGlvbl9pZGVudGl0eV9zaGEyNTYYByABKAlSGGNvbGxlY3Rpb2'
    '5JZGVudGl0eVNoYTI1NhIbCglyZWNvcmRfaWQYCCABKAlSCHJlY29yZElkEicKD3JlY29yZF9y'
    'ZXZpc2lvbhgJIAEoBFIOcmVjb3JkUmV2aXNpb24SNAoWcmVjb3JkX2lkZW50aXR5X3NoYTI1Nh'
    'gKIAEoCVIUcmVjb3JkSWRlbnRpdHlTaGEyNTYSOgoZZXhlY3V0aW9uX2lkZW50aXR5X3NoYTI1'
    'NhgLIAEoCVIXZXhlY3V0aW9uSWRlbnRpdHlTaGEyNTYSHwoLb3duZXJfZXBvY2gYDCABKAlSCm'
    '93bmVyRXBvY2gSNQoWaW5zdGFsbGF0aW9uX3JlZmVyZW5jZRgNIAEoCVIVaW5zdGFsbGF0aW9u'
    'UmVmZXJlbmNl');

@$core.Deprecated('Use runtimeTemporaryTargetRouteRecordDescriptor instead')
const RuntimeTemporaryTargetRouteRecord$json = {
  '1': 'RuntimeTemporaryTargetRouteRecord',
  '2': [
    {'1': 'record_id', '3': 1, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'record_revision', '3': 2, '4': 1, '5': 4, '10': 'recordRevision'},
    {'1': 'record_sha256', '3': 3, '4': 1, '5': 9, '10': 'recordSha256'},
    {'1': 'slot_revision', '3': 4, '4': 1, '5': 9, '10': 'slotRevision'},
    {
      '1': 'state',
      '3': 5,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteState',
      '10': 'state'
    },
    {'1': 'reason_code', '3': 6, '4': 1, '5': 9, '10': 'reasonCode'},
    {
      '1': 'authority',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteAuthority',
      '10': 'authority'
    },
    {
      '1': 'match_scope',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetMatchScope',
      '10': 'matchScope'
    },
    {
      '1': 'selected_path',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetBoundPath',
      '10': 'selectedPath'
    },
    {'1': 'mode', '3': 10, '4': 1, '5': 9, '10': 'mode'},
    {
      '1': 'created_at_unix_ms',
      '3': 11,
      '4': 1,
      '5': 3,
      '10': 'createdAtUnixMs'
    },
    {
      '1': 'expires_at_unix_ms',
      '3': 12,
      '4': 1,
      '5': 3,
      '10': 'expiresAtUnixMs'
    },
    {
      '1': 'source_observation',
      '3': 13,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetObservationRef',
      '10': 'sourceObservation'
    },
    {
      '1': 'execution_status',
      '3': 14,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteExecutionStatus',
      '10': 'executionStatus'
    },
    {
      '1': 'recent_uses',
      '3': 15,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetEvent',
      '10': 'recentUses'
    },
    {
      '1': 'scoped',
      '3': 16,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedRecord',
      '10': 'scoped'
    },
    {
      '1': 'scoped_recent_uses',
      '3': 17,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedUse',
      '10': 'scopedRecentUses'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetRouteRecord`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetRouteRecordDescriptor = $convert.base64Decode(
    'CiFSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVSZWNvcmQSGwoJcmVjb3JkX2lkGAEgASgJUg'
    'hyZWNvcmRJZBInCg9yZWNvcmRfcmV2aXNpb24YAiABKARSDnJlY29yZFJldmlzaW9uEiMKDXJl'
    'Y29yZF9zaGEyNTYYAyABKAlSDHJlY29yZFNoYTI1NhIjCg1zbG90X3JldmlzaW9uGAQgASgJUg'
    'xzbG90UmV2aXNpb24SQwoFc3RhdGUYBSABKA4yLS5uZXRwaWxvdC52MS5SdW50aW1lVGVtcG9y'
    'YXJ5VGFyZ2V0Um91dGVTdGF0ZVIFc3RhdGUSHwoLcmVhc29uX2NvZGUYBiABKAlSCnJlYXNvbk'
    'NvZGUSTwoJYXV0aG9yaXR5GAcgASgLMjEubmV0cGlsb3QudjEuUnVudGltZVRlbXBvcmFyeVRh'
    'cmdldFJvdXRlQXV0aG9yaXR5UglhdXRob3JpdHkSTgoLbWF0Y2hfc2NvcGUYCCABKAsyLS5uZX'
    'RwaWxvdC52MS5SdW50aW1lVGVtcG9yYXJ5VGFyZ2V0TWF0Y2hTY29wZVIKbWF0Y2hTY29wZRJR'
    'Cg1zZWxlY3RlZF9wYXRoGAkgASgLMiwubmV0cGlsb3QudjEuUnVudGltZVRlbXBvcmFyeVRhcm'
    'dldEJvdW5kUGF0aFIMc2VsZWN0ZWRQYXRoEhIKBG1vZGUYCiABKAlSBG1vZGUSKwoSY3JlYXRl'
    'ZF9hdF91bml4X21zGAsgASgDUg9jcmVhdGVkQXRVbml4TXMSKwoSZXhwaXJlc19hdF91bml4X2'
    '1zGAwgASgDUg9leHBpcmVzQXRVbml4TXMSYAoSc291cmNlX29ic2VydmF0aW9uGA0gASgLMjEu'
    'bmV0cGlsb3QudjEuUnVudGltZVRlbXBvcmFyeVRhcmdldE9ic2VydmF0aW9uUmVmUhFzb3VyY2'
    'VPYnNlcnZhdGlvbhJiChBleGVjdXRpb25fc3RhdHVzGA4gASgLMjcubmV0cGlsb3QudjEuUnVu'
    'dGltZVRlbXBvcmFyeVRhcmdldFJvdXRlRXhlY3V0aW9uU3RhdHVzUg9leGVjdXRpb25TdGF0dX'
    'MSQAoLcmVjZW50X3VzZXMYDyADKAsyHy5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0RXZlbnRS'
    'CnJlY2VudFVzZXMSRwoGc2NvcGVkGBAgASgLMi8ubmV0cGlsb3QudjEuUnVudGltZVRlbXBvcm'
    'FyeVRhcmdldFNjb3BlZFJlY29yZFIGc2NvcGVkEloKEnNjb3BlZF9yZWNlbnRfdXNlcxgRIAMo'
    'CzIsLm5ldHBpbG90LnYxLlJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRTY29wZWRVc2VSEHNjb3BlZF'
    'JlY2VudFVzZXM=');

@$core.Deprecated('Use runtimeTemporaryTargetSlotSelectorDescriptor instead')
const RuntimeTemporaryTargetSlotSelector$json = {
  '1': 'RuntimeTemporaryTargetSlotSelector',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'target',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetSlotSelector`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetSlotSelectorDescriptor =
    $convert.base64Decode(
        'CiJSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0U2xvdFNlbGVjdG9yEh0KCnByb2ZpbGVfaWQYASABKA'
        'lSCXByb2ZpbGVJZBI6CgZ0YXJnZXQYAiABKAsyIi5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0'
        'SWRlbnRpdHlSBnRhcmdldA==');

@$core.Deprecated('Use runtimeTemporaryTargetRecordSelectorDescriptor instead')
const RuntimeTemporaryTargetRecordSelector$json = {
  '1': 'RuntimeTemporaryTargetRecordSelector',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
  ],
};

/// Descriptor for `RuntimeTemporaryTargetRecordSelector`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetRecordSelectorDescriptor =
    $convert.base64Decode(
        'CiRSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0UmVjb3JkU2VsZWN0b3ISHQoKcHJvZmlsZV9pZBgBIA'
        'EoCVIJcHJvZmlsZUlkEhsKCXJlY29yZF9pZBgCIAEoCVIIcmVjb3JkSWQ=');

@$core
    .Deprecated('Use readRuntimeTemporaryTargetRouteRequestDescriptor instead')
const ReadRuntimeTemporaryTargetRouteRequest$json = {
  '1': 'ReadRuntimeTemporaryTargetRouteRequest',
  '2': [
    {
      '1': 'target_slot',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetSlotSelector',
      '9': 0,
      '10': 'targetSlot'
    },
    {
      '1': 'record',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRecordSelector',
      '9': 0,
      '10': 'record'
    },
    {'1': 'profile_id', '3': 3, '4': 1, '5': 9, '9': 0, '10': 'profileId'},
  ],
  '8': [
    {'1': 'selector'},
  ],
};

/// Descriptor for `ReadRuntimeTemporaryTargetRouteRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuntimeTemporaryTargetRouteRequestDescriptor =
    $convert.base64Decode(
        'CiZSZWFkUnVudGltZVRlbXBvcmFyeVRhcmdldFJvdXRlUmVxdWVzdBJSCgt0YXJnZXRfc2xvdB'
        'gBIAEoCzIvLm5ldHBpbG90LnYxLlJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRTbG90U2VsZWN0b3JI'
        'AFIKdGFyZ2V0U2xvdBJLCgZyZWNvcmQYAiABKAsyMS5uZXRwaWxvdC52MS5SdW50aW1lVGVtcG'
        '9yYXJ5VGFyZ2V0UmVjb3JkU2VsZWN0b3JIAFIGcmVjb3JkEh8KCnByb2ZpbGVfaWQYAyABKAlI'
        'AFIJcHJvZmlsZUlkQgoKCHNlbGVjdG9y');

@$core
    .Deprecated('Use readRuntimeTemporaryTargetRouteResponseDescriptor instead')
const ReadRuntimeTemporaryTargetRouteResponse$json = {
  '1': 'ReadRuntimeTemporaryTargetRouteResponse',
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
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {'1': 'slot_revision', '3': 4, '4': 1, '5': 9, '10': 'slotRevision'},
    {
      '1': 'records',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteRecord',
      '10': 'records'
    },
    {
      '1': 'temporary_routes_epoch',
      '3': 6,
      '4': 1,
      '5': 4,
      '10': 'temporaryRoutesEpoch'
    },
    {
      '1': 'observed_at_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
    {'1': 'complete', '3': 8, '4': 1, '5': 8, '10': 'complete'},
    {
      '1': 'empty_slot_execution_status',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteExecutionStatus',
      '10': 'emptySlotExecutionStatus'
    },
  ],
};

/// Descriptor for `ReadRuntimeTemporaryTargetRouteResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuntimeTemporaryTargetRouteResponseDescriptor = $convert.base64Decode(
    'CidSZWFkUnVudGltZVRlbXBvcmFyeVRhcmdldFJvdXRlUmVzcG9uc2USHQoKcHJvZmlsZV9pZB'
    'gBIAEoCVIJcHJvZmlsZUlkEksKFHNvdXJjZV9zdGF0ZV92ZXJzaW9uGAIgASgLMhkubmV0cGls'
    'b3QudjEuU3RhdGVWZXJzaW9uUhJzb3VyY2VTdGF0ZVZlcnNpb24SNQoWY29uZmlndXJhdGlvbl'
    '9yZXZpc2lvbhgDIAEoCVIVY29uZmlndXJhdGlvblJldmlzaW9uEiMKDXNsb3RfcmV2aXNpb24Y'
    'BCABKAlSDHNsb3RSZXZpc2lvbhJICgdyZWNvcmRzGAUgAygLMi4ubmV0cGlsb3QudjEuUnVudG'
    'ltZVRlbXBvcmFyeVRhcmdldFJvdXRlUmVjb3JkUgdyZWNvcmRzEjQKFnRlbXBvcmFyeV9yb3V0'
    'ZXNfZXBvY2gYBiABKARSFHRlbXBvcmFyeVJvdXRlc0Vwb2NoEi0KE29ic2VydmVkX2F0X3VuaX'
    'hfbXMYByABKANSEG9ic2VydmVkQXRVbml4TXMSGgoIY29tcGxldGUYCCABKAhSCGNvbXBsZXRl'
    'EnYKG2VtcHR5X3Nsb3RfZXhlY3V0aW9uX3N0YXR1cxgJIAEoCzI3Lm5ldHBpbG90LnYxLlJ1bn'
    'RpbWVUZW1wb3JhcnlUYXJnZXRSb3V0ZUV4ZWN1dGlvblN0YXR1c1IYZW1wdHlTbG90RXhlY3V0'
    'aW9uU3RhdHVz');

@$core.Deprecated('Use runtimeTemporaryTargetRouteCandidateDescriptor instead')
const RuntimeTemporaryTargetRouteCandidate$json = {
  '1': 'RuntimeTemporaryTargetRouteCandidate',
  '2': [
    {
      '1': 'path',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetBoundPath',
      '10': 'path'
    },
    {'1': 'allowed', '3': 2, '4': 1, '5': 8, '10': 'allowed'},
    {'1': 'reason_code', '3': 3, '4': 1, '5': 9, '10': 'reasonCode'},
    {'1': 'verified_layer', '3': 4, '4': 1, '5': 9, '10': 'verifiedLayer'},
    {
      '1': 'verified_at_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'verifiedAtUnixMs'
    },
    {
      '1': 'verification_valid_until_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'verificationValidUntilUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetRouteCandidate`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetRouteCandidateDescriptor = $convert.base64Decode(
    'CiRSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVDYW5kaWRhdGUSQAoEcGF0aBgBIAEoCzIsLm'
    '5ldHBpbG90LnYxLlJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRCb3VuZFBhdGhSBHBhdGgSGAoHYWxs'
    'b3dlZBgCIAEoCFIHYWxsb3dlZBIfCgtyZWFzb25fY29kZRgDIAEoCVIKcmVhc29uQ29kZRIlCg'
    '52ZXJpZmllZF9sYXllchgEIAEoCVINdmVyaWZpZWRMYXllchItChN2ZXJpZmllZF9hdF91bml4'
    'X21zGAUgASgDUhB2ZXJpZmllZEF0VW5peE1zEkYKIHZlcmlmaWNhdGlvbl92YWxpZF91bnRpbF'
    '91bml4X21zGAYgASgDUhx2ZXJpZmljYXRpb25WYWxpZFVudGlsVW5peE1z');

@$core.Deprecated('Use runtimeTemporaryTargetScopedReferenceDescriptor instead')
const RuntimeTemporaryTargetScopedReference$json = {
  '1': 'RuntimeTemporaryTargetScopedReference',
  '2': [
    {
      '1': 'expected_state_version',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'expectedStateVersion'
    },
    {
      '1': 'catalog_identity_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'catalogIdentitySha256'
    },
    {
      '1': 'observation_reference',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'observationReference'
    },
    {
      '1': 'target',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'grant_record_id', '3': 5, '4': 1, '5': 9, '10': 'grantRecordId'},
    {
      '1': 'grant_record_revision',
      '3': 6,
      '4': 1,
      '5': 4,
      '10': 'grantRecordRevision'
    },
    {
      '1': 'grant_record_sha256',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'grantRecordSha256'
    },
    {
      '1': 'grant_slot_revision',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'grantSlotRevision'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetScopedReference`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetScopedReferenceDescriptor = $convert.base64Decode(
    'CiVSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0U2NvcGVkUmVmZXJlbmNlEk8KFmV4cGVjdGVkX3N0YX'
    'RlX3ZlcnNpb24YASABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcnNpb25SFGV4cGVjdGVkU3Rh'
    'dGVWZXJzaW9uEjYKF2NhdGFsb2dfaWRlbnRpdHlfc2hhMjU2GAIgASgJUhVjYXRhbG9nSWRlbn'
    'RpdHlTaGEyNTYSMwoVb2JzZXJ2YXRpb25fcmVmZXJlbmNlGAMgASgJUhRvYnNlcnZhdGlvblJl'
    'ZmVyZW5jZRI6CgZ0YXJnZXQYBCABKAsyIi5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0SWRlbn'
    'RpdHlSBnRhcmdldBImCg9ncmFudF9yZWNvcmRfaWQYBSABKAlSDWdyYW50UmVjb3JkSWQSMgoV'
    'Z3JhbnRfcmVjb3JkX3JldmlzaW9uGAYgASgEUhNncmFudFJlY29yZFJldmlzaW9uEi4KE2dyYW'
    '50X3JlY29yZF9zaGEyNTYYByABKAlSEWdyYW50UmVjb3JkU2hhMjU2Ei4KE2dyYW50X3Nsb3Rf'
    'cmV2aXNpb24YCCABKAlSEWdyYW50U2xvdFJldmlzaW9u');

@$core.Deprecated(
    'Use runtimeTemporaryTargetScopedChainGenerationDescriptor instead')
const RuntimeTemporaryTargetScopedChainGeneration$json = {
  '1': 'RuntimeTemporaryTargetScopedChainGeneration',
  '2': [
    {'1': 'object_identity', '3': 1, '4': 1, '5': 9, '10': 'objectIdentity'},
    {'1': 'child_identity', '3': 2, '4': 1, '5': 9, '10': 'childIdentity'},
    {'1': 'generation', '3': 3, '4': 1, '5': 4, '10': 'generation'},
  ],
};

/// Descriptor for `RuntimeTemporaryTargetScopedChainGeneration`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    runtimeTemporaryTargetScopedChainGenerationDescriptor =
    $convert.base64Decode(
        'CitSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0U2NvcGVkQ2hhaW5HZW5lcmF0aW9uEicKD29iamVjdF'
        '9pZGVudGl0eRgBIAEoCVIOb2JqZWN0SWRlbnRpdHkSJQoOY2hpbGRfaWRlbnRpdHkYAiABKAlS'
        'DWNoaWxkSWRlbnRpdHkSHgoKZ2VuZXJhdGlvbhgDIAEoBFIKZ2VuZXJhdGlvbg==');

@$core.Deprecated('Use runtimeTemporaryTargetScopedCandidateDescriptor instead')
const RuntimeTemporaryTargetScopedCandidate$json = {
  '1': 'RuntimeTemporaryTargetScopedCandidate',
  '2': [
    {
      '1': 'candidate_reference',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'candidateReference'
    },
    {'1': 'direction', '3': 2, '4': 1, '5': 9, '10': 'direction'},
    {'1': 'root_name', '3': 3, '4': 1, '5': 9, '10': 'rootName'},
    {
      '1': 'root_runtime_identity',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'rootRuntimeIdentity'
    },
    {'1': 'leaf_name', '3': 5, '4': 1, '5': 9, '10': 'leafName'},
    {'1': 'adapter_chain', '3': 6, '4': 3, '5': 9, '10': 'adapterChain'},
    {
      '1': 'generations',
      '3': 7,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedChainGeneration',
      '10': 'generations'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetScopedCandidate`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetScopedCandidateDescriptor = $convert.base64Decode(
    'CiVSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0U2NvcGVkQ2FuZGlkYXRlEi8KE2NhbmRpZGF0ZV9yZW'
    'ZlcmVuY2UYASABKAlSEmNhbmRpZGF0ZVJlZmVyZW5jZRIcCglkaXJlY3Rpb24YAiABKAlSCWRp'
    'cmVjdGlvbhIbCglyb290X25hbWUYAyABKAlSCHJvb3ROYW1lEjIKFXJvb3RfcnVudGltZV9pZG'
    'VudGl0eRgEIAEoCVITcm9vdFJ1bnRpbWVJZGVudGl0eRIbCglsZWFmX25hbWUYBSABKAlSCGxl'
    'YWZOYW1lEiMKDWFkYXB0ZXJfY2hhaW4YBiADKAlSDGFkYXB0ZXJDaGFpbhJaCgtnZW5lcmF0aW'
    '9ucxgHIAMoCzI4Lm5ldHBpbG90LnYxLlJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRTY29wZWRDaGFp'
    'bkdlbmVyYXRpb25SC2dlbmVyYXRpb25z');

@$core
    .Deprecated('Use runtimeTemporaryTargetScopedObservationDescriptor instead')
const RuntimeTemporaryTargetScopedObservation$json = {
  '1': 'RuntimeTemporaryTargetScopedObservation',
  '2': [
    {
      '1': 'attempt_reference',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'attemptReference'
    },
    {
      '1': 'started_at_unix_ms',
      '3': 2,
      '4': 1,
      '5': 3,
      '10': 'startedAtUnixMs'
    },
    {
      '1': 'settled_at_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '10': 'settledAtUnixMs'
    },
    {'1': 'dial_outcome', '3': 4, '4': 1, '5': 9, '10': 'dialOutcome'},
    {
      '1': 'original_destination_ip',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'originalDestinationIp'
    },
    {'1': 'destination_ip', '3': 6, '4': 1, '5': 9, '10': 'destinationIp'},
    {
      '1': 'destination_is_fake_ip',
      '3': 7,
      '4': 1,
      '5': 8,
      '10': 'destinationIsFakeIp'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetScopedObservation`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetScopedObservationDescriptor = $convert.base64Decode(
    'CidSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0U2NvcGVkT2JzZXJ2YXRpb24SKwoRYXR0ZW1wdF9yZW'
    'ZlcmVuY2UYASABKAlSEGF0dGVtcHRSZWZlcmVuY2USKwoSc3RhcnRlZF9hdF91bml4X21zGAIg'
    'ASgDUg9zdGFydGVkQXRVbml4TXMSKwoSc2V0dGxlZF9hdF91bml4X21zGAMgASgDUg9zZXR0bG'
    'VkQXRVbml4TXMSIQoMZGlhbF9vdXRjb21lGAQgASgJUgtkaWFsT3V0Y29tZRI2ChdvcmlnaW5h'
    'bF9kZXN0aW5hdGlvbl9pcBgFIAEoCVIVb3JpZ2luYWxEZXN0aW5hdGlvbklwEiUKDmRlc3Rpbm'
    'F0aW9uX2lwGAYgASgJUg1kZXN0aW5hdGlvbklwEjMKFmRlc3RpbmF0aW9uX2lzX2Zha2VfaXAY'
    'ByABKAhSE2Rlc3RpbmF0aW9uSXNGYWtlSXA=');

@$core.Deprecated('Use runtimeTemporaryTargetScopedGrantDescriptor instead')
const RuntimeTemporaryTargetScopedGrant$json = {
  '1': 'RuntimeTemporaryTargetScopedGrant',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'profile_content_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'profileContentSha256'
    },
    {
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {'1': 'record_id', '3': 4, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'record_revision', '3': 5, '4': 1, '5': 4, '10': 'recordRevision'},
    {'1': 'record_sha256', '3': 6, '4': 1, '5': 9, '10': 'recordSha256'},
    {
      '1': 'collection_revision',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'collectionRevision'
    },
    {'1': 'slot_revision', '3': 8, '4': 1, '5': 9, '10': 'slotRevision'},
    {'1': 'scope_sha256', '3': 9, '4': 1, '5': 9, '10': 'scopeSha256'},
    {
      '1': 'catalog_identity_sha256',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'catalogIdentitySha256'
    },
    {
      '1': 'publication',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCachePublication',
      '10': 'publication'
    },
    {'1': 'issued_at_unix_ms', '3': 12, '4': 1, '5': 3, '10': 'issuedAtUnixMs'},
    {
      '1': 'valid_until_unix_ms',
      '3': 13,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetScopedGrant`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetScopedGrantDescriptor = $convert.base64Decode(
    'CiFSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0U2NvcGVkR3JhbnQSHQoKcHJvZmlsZV9pZBgBIAEoCV'
    'IJcHJvZmlsZUlkEjQKFnByb2ZpbGVfY29udGVudF9zaGEyNTYYAiABKAlSFHByb2ZpbGVDb250'
    'ZW50U2hhMjU2EjUKFmNvbmZpZ3VyYXRpb25fcmV2aXNpb24YAyABKAlSFWNvbmZpZ3VyYXRpb2'
    '5SZXZpc2lvbhIbCglyZWNvcmRfaWQYBCABKAlSCHJlY29yZElkEicKD3JlY29yZF9yZXZpc2lv'
    'bhgFIAEoBFIOcmVjb3JkUmV2aXNpb24SIwoNcmVjb3JkX3NoYTI1NhgGIAEoCVIMcmVjb3JkU2'
    'hhMjU2Ei8KE2NvbGxlY3Rpb25fcmV2aXNpb24YByABKAlSEmNvbGxlY3Rpb25SZXZpc2lvbhIj'
    'Cg1zbG90X3JldmlzaW9uGAggASgJUgxzbG90UmV2aXNpb24SIQoMc2NvcGVfc2hhMjU2GAkgAS'
    'gJUgtzY29wZVNoYTI1NhI2ChdjYXRhbG9nX2lkZW50aXR5X3NoYTI1NhgKIAEoCVIVY2F0YWxv'
    'Z0lkZW50aXR5U2hhMjU2ElcKC3B1YmxpY2F0aW9uGAsgASgLMjUubmV0cGlsb3QudjEuUnVudG'
    'ltZUVuaGFuY2VtZW50VGFyZ2V0Q2FjaGVQdWJsaWNhdGlvblILcHVibGljYXRpb24SKQoRaXNz'
    'dWVkX2F0X3VuaXhfbXMYDCABKANSDmlzc3VlZEF0VW5peE1zEi0KE3ZhbGlkX3VudGlsX3VuaX'
    'hfbXMYDSABKANSEHZhbGlkVW50aWxVbml4TXM=');

@$core.Deprecated('Use runtimeTemporaryTargetScopedContextDescriptor instead')
const RuntimeTemporaryTargetScopedContext$json = {
  '1': 'RuntimeTemporaryTargetScopedContext',
  '2': [
    {
      '1': 'grant',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedGrant',
      '10': 'grant'
    },
    {
      '1': 'capture_reference',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'captureReference'
    },
    {
      '1': 'observation_reference',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'observationReference'
    },
    {
      '1': 'target',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'rule_space', '3': 5, '4': 1, '5': 9, '10': 'ruleSpace'},
    {'1': 'binding_ordinal', '3': 6, '4': 1, '5': 13, '10': 'bindingOrdinal'},
    {
      '1': 'actual_rule_index',
      '3': 7,
      '4': 1,
      '5': 13,
      '9': 0,
      '10': 'actualRuleIndex',
      '17': true
    },
    {'1': 'rule_fingerprint', '3': 8, '4': 1, '5': 9, '10': 'ruleFingerprint'},
    {'1': 'original_adapter', '3': 9, '4': 1, '5': 9, '10': 'originalAdapter'},
    {
      '1': 'network_context_id',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'networkContextId'
    },
    {'1': 'dns_context_id', '3': 11, '4': 1, '5': 9, '10': 'dnsContextId'},
    {
      '1': 'publication',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCachePublication',
      '10': 'publication'
    },
    {'1': 'issued_at_unix_ms', '3': 13, '4': 1, '5': 3, '10': 'issuedAtUnixMs'},
    {
      '1': 'valid_until_unix_ms',
      '3': 14,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {
      '1': 'candidates',
      '3': 15,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedCandidate',
      '10': 'candidates'
    },
    {
      '1': 'selected_candidate',
      '3': 16,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedCandidate',
      '10': 'selectedCandidate'
    },
    {
      '1': 'observation',
      '3': 17,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedObservation',
      '10': 'observation'
    },
    {
      '1': 'verified_addresses',
      '3': 18,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetVerifiedAddress',
      '10': 'verifiedAddresses'
    },
    {'1': 'host_source', '3': 19, '4': 1, '5': 9, '10': 'hostSource'},
    {'1': 'host_confidence', '3': 20, '4': 1, '5': 9, '10': 'hostConfidence'},
    {
      '1': 'dns_valid_until_unix_ms',
      '3': 21,
      '4': 1,
      '5': 3,
      '10': 'dnsValidUntilUnixMs'
    },
    {'1': 'schema_version', '3': 22, '4': 1, '5': 13, '10': 'schemaVersion'},
    {
      '1': 'original_candidate_reference',
      '3': 23,
      '4': 1,
      '5': 9,
      '10': 'originalCandidateReference'
    },
    {
      '1': 'original_direction',
      '3': 24,
      '4': 1,
      '5': 9,
      '10': 'originalDirection'
    },
    {
      '1': 'catalog_capture_id',
      '3': 25,
      '4': 1,
      '5': 9,
      '10': 'catalogCaptureId'
    },
    {
      '1': 'enhancement_capture_id',
      '3': 26,
      '4': 1,
      '5': 9,
      '10': 'enhancementCaptureId'
    },
    {
      '1': 'original_observed_at_unix_ms',
      '3': 27,
      '4': 1,
      '5': 3,
      '10': 'originalObservedAtUnixMs'
    },
    {
      '1': 'observation_valid_until_unix_ms',
      '3': 28,
      '4': 1,
      '5': 3,
      '10': 'observationValidUntilUnixMs'
    },
  ],
  '8': [
    {'1': '_actual_rule_index'},
  ],
};

/// Descriptor for `RuntimeTemporaryTargetScopedContext`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetScopedContextDescriptor = $convert.base64Decode(
    'CiNSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0U2NvcGVkQ29udGV4dBJECgVncmFudBgBIAEoCzIuLm'
    '5ldHBpbG90LnYxLlJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRTY29wZWRHcmFudFIFZ3JhbnQSKwoR'
    'Y2FwdHVyZV9yZWZlcmVuY2UYAiABKAlSEGNhcHR1cmVSZWZlcmVuY2USMwoVb2JzZXJ2YXRpb2'
    '5fcmVmZXJlbmNlGAMgASgJUhRvYnNlcnZhdGlvblJlZmVyZW5jZRI6CgZ0YXJnZXQYBCABKAsy'
    'Ii5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0SWRlbnRpdHlSBnRhcmdldBIdCgpydWxlX3NwYW'
    'NlGAUgASgJUglydWxlU3BhY2USJwoPYmluZGluZ19vcmRpbmFsGAYgASgNUg5iaW5kaW5nT3Jk'
    'aW5hbBIvChFhY3R1YWxfcnVsZV9pbmRleBgHIAEoDUgAUg9hY3R1YWxSdWxlSW5kZXiIAQESKQ'
    'oQcnVsZV9maW5nZXJwcmludBgIIAEoCVIPcnVsZUZpbmdlcnByaW50EikKEG9yaWdpbmFsX2Fk'
    'YXB0ZXIYCSABKAlSD29yaWdpbmFsQWRhcHRlchIsChJuZXR3b3JrX2NvbnRleHRfaWQYCiABKA'
    'lSEG5ldHdvcmtDb250ZXh0SWQSJAoOZG5zX2NvbnRleHRfaWQYCyABKAlSDGRuc0NvbnRleHRJ'
    'ZBJXCgtwdWJsaWNhdGlvbhgMIAEoCzI1Lm5ldHBpbG90LnYxLlJ1bnRpbWVFbmhhbmNlbWVudF'
    'RhcmdldENhY2hlUHVibGljYXRpb25SC3B1YmxpY2F0aW9uEikKEWlzc3VlZF9hdF91bml4X21z'
    'GA0gASgDUg5pc3N1ZWRBdFVuaXhNcxItChN2YWxpZF91bnRpbF91bml4X21zGA4gASgDUhB2YW'
    'xpZFVudGlsVW5peE1zElIKCmNhbmRpZGF0ZXMYDyADKAsyMi5uZXRwaWxvdC52MS5SdW50aW1l'
    'VGVtcG9yYXJ5VGFyZ2V0U2NvcGVkQ2FuZGlkYXRlUgpjYW5kaWRhdGVzEmEKEnNlbGVjdGVkX2'
    'NhbmRpZGF0ZRgQIAEoCzIyLm5ldHBpbG90LnYxLlJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRTY29w'
    'ZWRDYW5kaWRhdGVSEXNlbGVjdGVkQ2FuZGlkYXRlElYKC29ic2VydmF0aW9uGBEgASgLMjQubm'
    'V0cGlsb3QudjEuUnVudGltZVRlbXBvcmFyeVRhcmdldFNjb3BlZE9ic2VydmF0aW9uUgtvYnNl'
    'cnZhdGlvbhJhChJ2ZXJpZmllZF9hZGRyZXNzZXMYEiADKAsyMi5uZXRwaWxvdC52MS5SdW50aW'
    '1lVGVtcG9yYXJ5VGFyZ2V0VmVyaWZpZWRBZGRyZXNzUhF2ZXJpZmllZEFkZHJlc3NlcxIfCgto'
    'b3N0X3NvdXJjZRgTIAEoCVIKaG9zdFNvdXJjZRInCg9ob3N0X2NvbmZpZGVuY2UYFCABKAlSDm'
    'hvc3RDb25maWRlbmNlEjQKF2Ruc192YWxpZF91bnRpbF91bml4X21zGBUgASgDUhNkbnNWYWxp'
    'ZFVudGlsVW5peE1zEiUKDnNjaGVtYV92ZXJzaW9uGBYgASgNUg1zY2hlbWFWZXJzaW9uEkAKHG'
    '9yaWdpbmFsX2NhbmRpZGF0ZV9yZWZlcmVuY2UYFyABKAlSGm9yaWdpbmFsQ2FuZGlkYXRlUmVm'
    'ZXJlbmNlEi0KEm9yaWdpbmFsX2RpcmVjdGlvbhgYIAEoCVIRb3JpZ2luYWxEaXJlY3Rpb24SLA'
    'oSY2F0YWxvZ19jYXB0dXJlX2lkGBkgASgJUhBjYXRhbG9nQ2FwdHVyZUlkEjQKFmVuaGFuY2Vt'
    'ZW50X2NhcHR1cmVfaWQYGiABKAlSFGVuaGFuY2VtZW50Q2FwdHVyZUlkEj4KHG9yaWdpbmFsX2'
    '9ic2VydmVkX2F0X3VuaXhfbXMYGyABKANSGG9yaWdpbmFsT2JzZXJ2ZWRBdFVuaXhNcxJECh9v'
    'YnNlcnZhdGlvbl92YWxpZF91bnRpbF91bml4X21zGBwgASgDUhtvYnNlcnZhdGlvblZhbGlkVW'
    '50aWxVbml4TXNCFAoSX2FjdHVhbF9ydWxlX2luZGV4');

@$core.Deprecated('Use runtimeTemporaryTargetScopedUseDescriptor instead')
const RuntimeTemporaryTargetScopedUse$json = {
  '1': 'RuntimeTemporaryTargetScopedUse',
  '2': [
    {'1': 'schema_version', '3': 1, '4': 1, '5': 13, '10': 'schemaVersion'},
    {
      '1': 'attempt_reference',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'attemptReference'
    },
    {'1': 'record_id', '3': 3, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'record_revision', '3': 4, '4': 1, '5': 4, '10': 'recordRevision'},
    {'1': 'record_sha256', '3': 5, '4': 1, '5': 9, '10': 'recordSha256'},
    {
      '1': 'started_at_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'startedAtUnixMs'
    },
    {
      '1': 'settled_at_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'settledAtUnixMs'
    },
    {'1': 'dial_outcome', '3': 8, '4': 1, '5': 9, '10': 'dialOutcome'},
    {
      '1': 'candidate_reference',
      '3': 9,
      '4': 1,
      '5': 9,
      '10': 'candidateReference'
    },
    {'1': 'adapter_chain', '3': 10, '4': 3, '5': 9, '10': 'adapterChain'},
    {
      '1': 'original_destination_ip',
      '3': 11,
      '4': 1,
      '5': 9,
      '10': 'originalDestinationIp'
    },
    {'1': 'destination_ip', '3': 12, '4': 1, '5': 9, '10': 'destinationIp'},
    {
      '1': 'destination_is_fake_ip',
      '3': 13,
      '4': 1,
      '5': 8,
      '10': 'destinationIsFakeIp'
    },
    {'1': 'upload_bytes', '3': 14, '4': 1, '5': 4, '10': 'uploadBytes'},
    {'1': 'download_bytes', '3': 15, '4': 1, '5': 4, '10': 'downloadBytes'},
  ],
};

/// Descriptor for `RuntimeTemporaryTargetScopedUse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetScopedUseDescriptor = $convert.base64Decode(
    'Ch9SdW50aW1lVGVtcG9yYXJ5VGFyZ2V0U2NvcGVkVXNlEiUKDnNjaGVtYV92ZXJzaW9uGAEgAS'
    'gNUg1zY2hlbWFWZXJzaW9uEisKEWF0dGVtcHRfcmVmZXJlbmNlGAIgASgJUhBhdHRlbXB0UmVm'
    'ZXJlbmNlEhsKCXJlY29yZF9pZBgDIAEoCVIIcmVjb3JkSWQSJwoPcmVjb3JkX3JldmlzaW9uGA'
    'QgASgEUg5yZWNvcmRSZXZpc2lvbhIjCg1yZWNvcmRfc2hhMjU2GAUgASgJUgxyZWNvcmRTaGEy'
    'NTYSKwoSc3RhcnRlZF9hdF91bml4X21zGAYgASgDUg9zdGFydGVkQXRVbml4TXMSKwoSc2V0dG'
    'xlZF9hdF91bml4X21zGAcgASgDUg9zZXR0bGVkQXRVbml4TXMSIQoMZGlhbF9vdXRjb21lGAgg'
    'ASgJUgtkaWFsT3V0Y29tZRIvChNjYW5kaWRhdGVfcmVmZXJlbmNlGAkgASgJUhJjYW5kaWRhdG'
    'VSZWZlcmVuY2USIwoNYWRhcHRlcl9jaGFpbhgKIAMoCVIMYWRhcHRlckNoYWluEjYKF29yaWdp'
    'bmFsX2Rlc3RpbmF0aW9uX2lwGAsgASgJUhVvcmlnaW5hbERlc3RpbmF0aW9uSXASJQoOZGVzdG'
    'luYXRpb25faXAYDCABKAlSDWRlc3RpbmF0aW9uSXASMwoWZGVzdGluYXRpb25faXNfZmFrZV9p'
    'cBgNIAEoCFITZGVzdGluYXRpb25Jc0Zha2VJcBIhCgx1cGxvYWRfYnl0ZXMYDiABKARSC3VwbG'
    '9hZEJ5dGVzEiUKDmRvd25sb2FkX2J5dGVzGA8gASgEUg1kb3dubG9hZEJ5dGVz');

@$core.Deprecated('Use runtimeTemporaryTargetScopedRecordDescriptor instead')
const RuntimeTemporaryTargetScopedRecord$json = {
  '1': 'RuntimeTemporaryTargetScopedRecord',
  '2': [
    {'1': 'schema_version', '3': 1, '4': 1, '5': 13, '10': 'schemaVersion'},
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'revision', '3': 3, '4': 1, '5': 4, '10': 'revision'},
    {'1': 'identity_sha256', '3': 4, '4': 1, '5': 9, '10': 'identitySha256'},
    {'1': 'profile_id', '3': 5, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'created_at_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'createdAtUnixMs'
    },
    {
      '1': 'expires_at_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'expiresAtUnixMs'
    },
    {
      '1': 'source',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedContext',
      '10': 'source'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetScopedRecord`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetScopedRecordDescriptor = $convert.base64Decode(
    'CiJSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0U2NvcGVkUmVjb3JkEiUKDnNjaGVtYV92ZXJzaW9uGA'
    'EgASgNUg1zY2hlbWFWZXJzaW9uEhsKCXJlY29yZF9pZBgCIAEoCVIIcmVjb3JkSWQSGgoIcmV2'
    'aXNpb24YAyABKARSCHJldmlzaW9uEicKD2lkZW50aXR5X3NoYTI1NhgEIAEoCVIOaWRlbnRpdH'
    'lTaGEyNTYSHQoKcHJvZmlsZV9pZBgFIAEoCVIJcHJvZmlsZUlkEisKEmNyZWF0ZWRfYXRfdW5p'
    'eF9tcxgGIAEoA1IPY3JlYXRlZEF0VW5peE1zEisKEmV4cGlyZXNfYXRfdW5peF9tcxgHIAEoA1'
    'IPZXhwaXJlc0F0VW5peE1zEkgKBnNvdXJjZRgIIAEoCzIwLm5ldHBpbG90LnYxLlJ1bnRpbWVU'
    'ZW1wb3JhcnlUYXJnZXRTY29wZWRDb250ZXh0UgZzb3VyY2U=');

@$core.Deprecated(
    'Use previewRuntimeTemporaryTargetRouteRequestDescriptor instead')
const PreviewRuntimeTemporaryTargetRouteRequest$json = {
  '1': 'PreviewRuntimeTemporaryTargetRouteRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_configuration_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {
      '1': 'observation',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetObservationRef',
      '10': 'observation'
    },
    {
      '1': 'expected_slot_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedSlotRevision'
    },
    {
      '1': 'selected_path',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'selectedPath'
    },
    {'1': 'duration_seconds', '3': 6, '4': 1, '5': 13, '10': 'durationSeconds'},
    {
      '1': 'verified_comparison_identity_sha256',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'verifiedComparisonIdentitySha256'
    },
    {
      '1': 'scoped',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedReference',
      '10': 'scoped'
    },
    {
      '1': 'selected_candidate_reference',
      '3': 9,
      '4': 1,
      '5': 9,
      '10': 'selectedCandidateReference'
    },
    {
      '1': 'comparison_reference',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'comparisonReference'
    },
  ],
};

/// Descriptor for `PreviewRuntimeTemporaryTargetRouteRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewRuntimeTemporaryTargetRouteRequestDescriptor = $convert.base64Decode(
    'CilQcmV2aWV3UnVudGltZVRlbXBvcmFyeVRhcmdldFJvdXRlUmVxdWVzdBIdCgpwcm9maWxlX2'
    'lkGAEgASgJUglwcm9maWxlSWQSRgofZXhwZWN0ZWRfY29uZmlndXJhdGlvbl9yZXZpc2lvbhgC'
    'IAEoCVIdZXhwZWN0ZWRDb25maWd1cmF0aW9uUmV2aXNpb24SUwoLb2JzZXJ2YXRpb24YAyABKA'
    'syMS5uZXRwaWxvdC52MS5SdW50aW1lVGVtcG9yYXJ5VGFyZ2V0T2JzZXJ2YXRpb25SZWZSC29i'
    'c2VydmF0aW9uEjQKFmV4cGVjdGVkX3Nsb3RfcmV2aXNpb24YBCABKAlSFGV4cGVjdGVkU2xvdF'
    'JldmlzaW9uEjkKDXNlbGVjdGVkX3BhdGgYBSABKAsyFC5uZXRwaWxvdC52MS5QYXRoUmVmUgxz'
    'ZWxlY3RlZFBhdGgSKQoQZHVyYXRpb25fc2Vjb25kcxgGIAEoDVIPZHVyYXRpb25TZWNvbmRzEk'
    '0KI3ZlcmlmaWVkX2NvbXBhcmlzb25faWRlbnRpdHlfc2hhMjU2GAcgASgJUiB2ZXJpZmllZENv'
    'bXBhcmlzb25JZGVudGl0eVNoYTI1NhJKCgZzY29wZWQYCCABKAsyMi5uZXRwaWxvdC52MS5SdW'
    '50aW1lVGVtcG9yYXJ5VGFyZ2V0U2NvcGVkUmVmZXJlbmNlUgZzY29wZWQSQAocc2VsZWN0ZWRf'
    'Y2FuZGlkYXRlX3JlZmVyZW5jZRgJIAEoCVIac2VsZWN0ZWRDYW5kaWRhdGVSZWZlcmVuY2USMQ'
    'oUY29tcGFyaXNvbl9yZWZlcmVuY2UYCiABKAlSE2NvbXBhcmlzb25SZWZlcmVuY2U=');

@$core.Deprecated(
    'Use previewRuntimeTemporaryTargetRouteResponseDescriptor instead')
const PreviewRuntimeTemporaryTargetRouteResponse$json = {
  '1': 'PreviewRuntimeTemporaryTargetRouteResponse',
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
    {'1': 'slot_revision', '3': 3, '4': 1, '5': 9, '10': 'slotRevision'},
    {
      '1': 'authority',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteAuthority',
      '10': 'authority'
    },
    {
      '1': 'match_scope',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetMatchScope',
      '10': 'matchScope'
    },
    {
      '1': 'candidates',
      '3': 6,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteCandidate',
      '10': 'candidates'
    },
    {
      '1': 'selected_path',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetBoundPath',
      '10': 'selectedPath'
    },
    {'1': 'duration_seconds', '3': 8, '4': 1, '5': 13, '10': 'durationSeconds'},
    {'1': 'preview_id', '3': 9, '4': 1, '5': 9, '10': 'previewId'},
    {'1': 'preview_sha256', '3': 10, '4': 1, '5': 9, '10': 'previewSha256'},
    {
      '1': 'preview_valid_until_unix_ms',
      '3': 11,
      '4': 1,
      '5': 3,
      '10': 'previewValidUntilUnixMs'
    },
    {
      '1': 'replaces_record_id',
      '3': 12,
      '4': 1,
      '5': 9,
      '10': 'replacesRecordId'
    },
    {
      '1': 'replaces_record_revision',
      '3': 13,
      '4': 1,
      '5': 4,
      '10': 'replacesRecordRevision'
    },
    {
      '1': 'applies_to_new_connections',
      '3': 14,
      '4': 1,
      '5': 8,
      '10': 'appliesToNewConnections'
    },
    {
      '1': 'scoped',
      '3': 15,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedContext',
      '10': 'scoped'
    },
  ],
};

/// Descriptor for `PreviewRuntimeTemporaryTargetRouteResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewRuntimeTemporaryTargetRouteResponseDescriptor = $convert.base64Decode(
    'CipQcmV2aWV3UnVudGltZVRlbXBvcmFyeVRhcmdldFJvdXRlUmVzcG9uc2USHQoKcHJvZmlsZV'
    '9pZBgBIAEoCVIJcHJvZmlsZUlkEksKFHNvdXJjZV9zdGF0ZV92ZXJzaW9uGAIgASgLMhkubmV0'
    'cGlsb3QudjEuU3RhdGVWZXJzaW9uUhJzb3VyY2VTdGF0ZVZlcnNpb24SIwoNc2xvdF9yZXZpc2'
    'lvbhgDIAEoCVIMc2xvdFJldmlzaW9uEk8KCWF1dGhvcml0eRgEIAEoCzIxLm5ldHBpbG90LnYx'
    'LlJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRSb3V0ZUF1dGhvcml0eVIJYXV0aG9yaXR5Ek4KC21hdG'
    'NoX3Njb3BlGAUgASgLMi0ubmV0cGlsb3QudjEuUnVudGltZVRlbXBvcmFyeVRhcmdldE1hdGNo'
    'U2NvcGVSCm1hdGNoU2NvcGUSUQoKY2FuZGlkYXRlcxgGIAMoCzIxLm5ldHBpbG90LnYxLlJ1bn'
    'RpbWVUZW1wb3JhcnlUYXJnZXRSb3V0ZUNhbmRpZGF0ZVIKY2FuZGlkYXRlcxJRCg1zZWxlY3Rl'
    'ZF9wYXRoGAcgASgLMiwubmV0cGlsb3QudjEuUnVudGltZVRlbXBvcmFyeVRhcmdldEJvdW5kUG'
    'F0aFIMc2VsZWN0ZWRQYXRoEikKEGR1cmF0aW9uX3NlY29uZHMYCCABKA1SD2R1cmF0aW9uU2Vj'
    'b25kcxIdCgpwcmV2aWV3X2lkGAkgASgJUglwcmV2aWV3SWQSJQoOcHJldmlld19zaGEyNTYYCi'
    'ABKAlSDXByZXZpZXdTaGEyNTYSPAobcHJldmlld192YWxpZF91bnRpbF91bml4X21zGAsgASgD'
    'UhdwcmV2aWV3VmFsaWRVbnRpbFVuaXhNcxIsChJyZXBsYWNlc19yZWNvcmRfaWQYDCABKAlSEH'
    'JlcGxhY2VzUmVjb3JkSWQSOAoYcmVwbGFjZXNfcmVjb3JkX3JldmlzaW9uGA0gASgEUhZyZXBs'
    'YWNlc1JlY29yZFJldmlzaW9uEjsKGmFwcGxpZXNfdG9fbmV3X2Nvbm5lY3Rpb25zGA4gASgIUh'
    'dhcHBsaWVzVG9OZXdDb25uZWN0aW9ucxJICgZzY29wZWQYDyABKAsyMC5uZXRwaWxvdC52MS5S'
    'dW50aW1lVGVtcG9yYXJ5VGFyZ2V0U2NvcGVkQ29udGV4dFIGc2NvcGVk');

@$core
    .Deprecated('Use applyRuntimeTemporaryTargetRouteRequestDescriptor instead')
const ApplyRuntimeTemporaryTargetRouteRequest$json = {
  '1': 'ApplyRuntimeTemporaryTargetRouteRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'preview_id', '3': 2, '4': 1, '5': 9, '10': 'previewId'},
    {'1': 'preview_sha256', '3': 3, '4': 1, '5': 9, '10': 'previewSha256'},
    {
      '1': 'expected_slot_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedSlotRevision'
    },
  ],
};

/// Descriptor for `ApplyRuntimeTemporaryTargetRouteRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List applyRuntimeTemporaryTargetRouteRequestDescriptor =
    $convert.base64Decode(
        'CidBcHBseVJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRSb3V0ZVJlcXVlc3QSHQoKcHJvZmlsZV9pZB'
        'gBIAEoCVIJcHJvZmlsZUlkEh0KCnByZXZpZXdfaWQYAiABKAlSCXByZXZpZXdJZBIlCg5wcmV2'
        'aWV3X3NoYTI1NhgDIAEoCVINcHJldmlld1NoYTI1NhI0ChZleHBlY3RlZF9zbG90X3JldmlzaW'
        '9uGAQgASgJUhRleHBlY3RlZFNsb3RSZXZpc2lvbg==');

@$core.Deprecated(
    'Use revokeRuntimeTemporaryTargetRouteRequestDescriptor instead')
const RevokeRuntimeTemporaryTargetRouteRequest$json = {
  '1': 'RevokeRuntimeTemporaryTargetRouteRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
    {
      '1': 'expected_record_revision',
      '3': 3,
      '4': 1,
      '5': 4,
      '10': 'expectedRecordRevision'
    },
    {
      '1': 'expected_record_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedRecordSha256'
    },
    {
      '1': 'expected_slot_revision',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'expectedSlotRevision'
    },
  ],
};

/// Descriptor for `RevokeRuntimeTemporaryTargetRouteRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List revokeRuntimeTemporaryTargetRouteRequestDescriptor =
    $convert.base64Decode(
        'CihSZXZva2VSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVSZXF1ZXN0Eh0KCnByb2ZpbGVfaW'
        'QYASABKAlSCXByb2ZpbGVJZBIbCglyZWNvcmRfaWQYAiABKAlSCHJlY29yZElkEjgKGGV4cGVj'
        'dGVkX3JlY29yZF9yZXZpc2lvbhgDIAEoBFIWZXhwZWN0ZWRSZWNvcmRSZXZpc2lvbhI0ChZleH'
        'BlY3RlZF9yZWNvcmRfc2hhMjU2GAQgASgJUhRleHBlY3RlZFJlY29yZFNoYTI1NhI0ChZleHBl'
        'Y3RlZF9zbG90X3JldmlzaW9uGAUgASgJUhRleHBlY3RlZFNsb3RSZXZpc2lvbg==');

@$core.Deprecated(
    'Use runtimeTemporaryTargetRouteMutationResultDescriptor instead')
const RuntimeTemporaryTargetRouteMutationResult$json = {
  '1': 'RuntimeTemporaryTargetRouteMutationResult',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'record_revision', '3': 3, '4': 1, '5': 4, '10': 'recordRevision'},
    {'1': 'record_sha256', '3': 4, '4': 1, '5': 9, '10': 'recordSha256'},
    {'1': 'slot_revision', '3': 5, '4': 1, '5': 9, '10': 'slotRevision'},
    {
      '1': 'expires_at_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'expiresAtUnixMs'
    },
    {
      '1': 'temporary_routes_epoch',
      '3': 7,
      '4': 1,
      '5': 4,
      '10': 'temporaryRoutesEpoch'
    },
    {
      '1': 'state',
      '3': 8,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteState',
      '10': 'state'
    },
    {
      '1': 'applies_to_new_connections',
      '3': 9,
      '4': 1,
      '5': 8,
      '10': 'appliesToNewConnections'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetRouteMutationResult`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeTemporaryTargetRouteMutationResultDescriptor = $convert.base64Decode(
    'CilSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVNdXRhdGlvblJlc3VsdBIdCgpwcm9maWxlX2'
    'lkGAEgASgJUglwcm9maWxlSWQSGwoJcmVjb3JkX2lkGAIgASgJUghyZWNvcmRJZBInCg9yZWNv'
    'cmRfcmV2aXNpb24YAyABKARSDnJlY29yZFJldmlzaW9uEiMKDXJlY29yZF9zaGEyNTYYBCABKA'
    'lSDHJlY29yZFNoYTI1NhIjCg1zbG90X3JldmlzaW9uGAUgASgJUgxzbG90UmV2aXNpb24SKwoS'
    'ZXhwaXJlc19hdF91bml4X21zGAYgASgDUg9leHBpcmVzQXRVbml4TXMSNAoWdGVtcG9yYXJ5X3'
    'JvdXRlc19lcG9jaBgHIAEoBFIUdGVtcG9yYXJ5Um91dGVzRXBvY2gSQwoFc3RhdGUYCCABKA4y'
    'LS5uZXRwaWxvdC52MS5SdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVTdGF0ZVIFc3RhdGUSOw'
    'oaYXBwbGllc190b19uZXdfY29ubmVjdGlvbnMYCSABKAhSF2FwcGxpZXNUb05ld0Nvbm5lY3Rp'
    'b25z');

@$core.Deprecated(
    'Use runtimeTemporaryTargetRouteMutationResponseDescriptor instead')
const RuntimeTemporaryTargetRouteMutationResponse$json = {
  '1': 'RuntimeTemporaryTargetRouteMutationResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'mutation',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
    {
      '1': 'result',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteMutationResult',
      '10': 'result'
    },
  ],
};

/// Descriptor for `RuntimeTemporaryTargetRouteMutationResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    runtimeTemporaryTargetRouteMutationResponseDescriptor =
    $convert.base64Decode(
        'CitSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVNdXRhdGlvblJlc3BvbnNlEh0KCnByb2ZpbG'
        'VfaWQYASABKAlSCXByb2ZpbGVJZBI4CghtdXRhdGlvbhgCIAEoCzIcLm5ldHBpbG90LnYxLk11'
        'dGF0aW9uUmVjZWlwdFIIbXV0YXRpb24STgoGcmVzdWx0GAMgASgLMjYubmV0cGlsb3QudjEuUn'
        'VudGltZVRlbXBvcmFyeVRhcmdldFJvdXRlTXV0YXRpb25SZXN1bHRSBnJlc3VsdA==');

@$core.Deprecated('Use runtimePersistentRepairScopeDescriptor instead')
const RuntimePersistentRepairScope$json = {
  '1': 'RuntimePersistentRepairScope',
  '2': [
    {'1': 'domains', '3': 1, '4': 3, '5': 9, '10': 'domains'},
    {'1': 'domain_suffixes', '3': 2, '4': 3, '5': 9, '10': 'domainSuffixes'},
    {'1': 'address_prefixes', '3': 3, '4': 3, '5': 9, '10': 'addressPrefixes'},
    {
      '1': 'address_providers',
      '3': 4,
      '4': 3,
      '5': 9,
      '10': 'addressProviders'
    },
  ],
};

/// Descriptor for `RuntimePersistentRepairScope`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePersistentRepairScopeDescriptor = $convert.base64Decode(
    'ChxSdW50aW1lUGVyc2lzdGVudFJlcGFpclNjb3BlEhgKB2RvbWFpbnMYASADKAlSB2RvbWFpbn'
    'MSJwoPZG9tYWluX3N1ZmZpeGVzGAIgAygJUg5kb21haW5TdWZmaXhlcxIpChBhZGRyZXNzX3By'
    'ZWZpeGVzGAMgAygJUg9hZGRyZXNzUHJlZml4ZXMSKwoRYWRkcmVzc19wcm92aWRlcnMYBCADKA'
    'lSEGFkZHJlc3NQcm92aWRlcnM=');

@$core.Deprecated('Use profileRepairInputDescriptor instead')
const ProfileRepairInput$json = {
  '1': 'ProfileRepairInput',
  '2': [
    {
      '1': 'target',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'address', '3': 2, '4': 1, '5': 9, '10': 'address'},
    {
      '1': 'scope',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairScope',
      '10': 'scope'
    },
    {'1': 'selected_path', '3': 4, '4': 1, '5': 9, '10': 'selectedPath'},
    {'1': 'previous_state', '3': 5, '4': 1, '5': 9, '10': 'previousState'},
    {'1': 'identity_sha256', '3': 6, '4': 1, '5': 9, '10': 'identitySha256'},
    {
      '1': 'scoped_recipe',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentPathRecipe',
      '10': 'scopedRecipe'
    },
  ],
};

/// Descriptor for `ProfileRepairInput`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List profileRepairInputDescriptor = $convert.base64Decode(
    'ChJQcm9maWxlUmVwYWlySW5wdXQSOgoGdGFyZ2V0GAEgASgLMiIubmV0cGlsb3QudjEuUnVudG'
    'ltZVRhcmdldElkZW50aXR5UgZ0YXJnZXQSGAoHYWRkcmVzcxgCIAEoCVIHYWRkcmVzcxI/CgVz'
    'Y29wZRgDIAEoCzIpLm5ldHBpbG90LnYxLlJ1bnRpbWVQZXJzaXN0ZW50UmVwYWlyU2NvcGVSBX'
    'Njb3BlEiMKDXNlbGVjdGVkX3BhdGgYBCABKAlSDHNlbGVjdGVkUGF0aBIlCg5wcmV2aW91c19z'
    'dGF0ZRgFIAEoCVINcHJldmlvdXNTdGF0ZRInCg9pZGVudGl0eV9zaGEyNTYYBiABKAlSDmlkZW'
    '50aXR5U2hhMjU2ElMKDXNjb3BlZF9yZWNpcGUYByABKAsyLi5uZXRwaWxvdC52MS5SdW50aW1l'
    'U2NvcGVkUGVyc2lzdGVudFBhdGhSZWNpcGVSDHNjb3BlZFJlY2lwZQ==');

@$core.Deprecated('Use readProfileRepairInputsRequestDescriptor instead')
const ReadProfileRepairInputsRequest$json = {
  '1': 'ReadProfileRepairInputsRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'offset', '3': 2, '4': 1, '5': 13, '10': 'offset'},
    {'1': 'limit', '3': 3, '4': 1, '5': 13, '10': 'limit'},
    {
      '1': 'expected_inputs_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedInputsRevision'
    },
    {
      '1': 'expected_configuration_revision',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
  ],
};

/// Descriptor for `ReadProfileRepairInputsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readProfileRepairInputsRequestDescriptor = $convert.base64Decode(
    'Ch5SZWFkUHJvZmlsZVJlcGFpcklucHV0c1JlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcH'
    'JvZmlsZUlkEhYKBm9mZnNldBgCIAEoDVIGb2Zmc2V0EhQKBWxpbWl0GAMgASgNUgVsaW1pdBI4'
    'ChhleHBlY3RlZF9pbnB1dHNfcmV2aXNpb24YBCABKAlSFmV4cGVjdGVkSW5wdXRzUmV2aXNpb2'
    '4SRgofZXhwZWN0ZWRfY29uZmlndXJhdGlvbl9yZXZpc2lvbhgFIAEoCVIdZXhwZWN0ZWRDb25m'
    'aWd1cmF0aW9uUmV2aXNpb24=');

@$core.Deprecated('Use readProfileRepairInputsResponseDescriptor instead')
const ReadProfileRepairInputsResponse$json = {
  '1': 'ReadProfileRepairInputsResponse',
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
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {'1': 'inputs_revision', '3': 4, '4': 1, '5': 9, '10': 'inputsRevision'},
    {'1': 'offset', '3': 5, '4': 1, '5': 13, '10': 'offset'},
    {'1': 'total_count', '3': 6, '4': 1, '5': 13, '10': 'totalCount'},
    {'1': 'complete', '3': 7, '4': 1, '5': 8, '10': 'complete'},
    {
      '1': 'inputs',
      '3': 8,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.ProfileRepairInput',
      '10': 'inputs'
    },
  ],
};

/// Descriptor for `ReadProfileRepairInputsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readProfileRepairInputsResponseDescriptor = $convert.base64Decode(
    'Ch9SZWFkUHJvZmlsZVJlcGFpcklucHV0c1Jlc3BvbnNlEh0KCnByb2ZpbGVfaWQYASABKAlSCX'
    'Byb2ZpbGVJZBJLChRzb3VyY2Vfc3RhdGVfdmVyc2lvbhgCIAEoCzIZLm5ldHBpbG90LnYxLlN0'
    'YXRlVmVyc2lvblISc291cmNlU3RhdGVWZXJzaW9uEjUKFmNvbmZpZ3VyYXRpb25fcmV2aXNpb2'
    '4YAyABKAlSFWNvbmZpZ3VyYXRpb25SZXZpc2lvbhInCg9pbnB1dHNfcmV2aXNpb24YBCABKAlS'
    'DmlucHV0c1JldmlzaW9uEhYKBm9mZnNldBgFIAEoDVIGb2Zmc2V0Eh8KC3RvdGFsX2NvdW50GA'
    'YgASgNUgp0b3RhbENvdW50EhoKCGNvbXBsZXRlGAcgASgIUghjb21wbGV0ZRI3CgZpbnB1dHMY'
    'CCADKAsyHy5uZXRwaWxvdC52MS5Qcm9maWxlUmVwYWlySW5wdXRSBmlucHV0cw==');

@$core.Deprecated('Use deleteProfileRepairInputRequestDescriptor instead')
const DeleteProfileRepairInputRequest$json = {
  '1': 'DeleteProfileRepairInputRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_configuration_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {
      '1': 'expected_inputs_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'expectedInputsRevision'
    },
    {'1': 'input_sha256', '3': 4, '4': 1, '5': 9, '10': 'inputSha256'},
  ],
};

/// Descriptor for `DeleteProfileRepairInputRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteProfileRepairInputRequestDescriptor = $convert.base64Decode(
    'Ch9EZWxldGVQcm9maWxlUmVwYWlySW5wdXRSZXF1ZXN0Eh0KCnByb2ZpbGVfaWQYASABKAlSCX'
    'Byb2ZpbGVJZBJGCh9leHBlY3RlZF9jb25maWd1cmF0aW9uX3JldmlzaW9uGAIgASgJUh1leHBl'
    'Y3RlZENvbmZpZ3VyYXRpb25SZXZpc2lvbhI4ChhleHBlY3RlZF9pbnB1dHNfcmV2aXNpb24YAy'
    'ABKAlSFmV4cGVjdGVkSW5wdXRzUmV2aXNpb24SIQoMaW5wdXRfc2hhMjU2GAQgASgJUgtpbnB1'
    'dFNoYTI1Ng==');

@$core.Deprecated('Use pendingProfileRepairInputDeleteIntentDescriptor instead')
const PendingProfileRepairInputDeleteIntent$json = {
  '1': 'PendingProfileRepairInputDeleteIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DeleteProfileRepairInputRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
    {
      '1': 'input',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileRepairInput',
      '10': 'input'
    },
  ],
};

/// Descriptor for `PendingProfileRepairInputDeleteIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pendingProfileRepairInputDeleteIntentDescriptor =
    $convert.base64Decode(
        'CiVQZW5kaW5nUHJvZmlsZVJlcGFpcklucHV0RGVsZXRlSW50ZW50EkYKB2NvbW1hbmQYASABKA'
        'syLC5uZXRwaWxvdC52MS5EZWxldGVQcm9maWxlUmVwYWlySW5wdXRSZXF1ZXN0Ugdjb21tYW5k'
        'EjsKDG11dGF0aW9uX3JlZhgCIAEoCzIYLm5ldHBpbG90LnYxLk11dGF0aW9uUmVmUgttdXRhdG'
        'lvblJlZhI1CgVpbnB1dBgDIAEoCzIfLm5ldHBpbG90LnYxLlByb2ZpbGVSZXBhaXJJbnB1dFIF'
        'aW5wdXQ=');

@$core.Deprecated('Use runtimePersistentRepairReviewDescriptor instead')
const RuntimePersistentRepairReview$json = {
  '1': 'RuntimePersistentRepairReview',
  '2': [
    {
      '1': 'scope',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairScope',
      '10': 'scope'
    },
    {
      '1': 'verified_target',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'verifiedTarget'
    },
    {'1': 'verified_address', '3': 3, '4': 1, '5': 9, '10': 'verifiedAddress'},
    {'1': 'profile_id', '3': 4, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'configuration_revision',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {'1': 'selected_path', '3': 6, '4': 1, '5': 9, '10': 'selectedPath'},
    {
      '1': 'original_rule_index',
      '3': 7,
      '4': 1,
      '5': 13,
      '9': 0,
      '10': 'originalRuleIndex',
      '17': true
    },
    {
      '1': 'original_rule_fingerprint',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'originalRuleFingerprint'
    },
    {
      '1': 'source_binding_sha256',
      '3': 9,
      '4': 1,
      '5': 9,
      '10': 'sourceBindingSha256'
    },
    {
      '1': 'source_proposal_identity',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'sourceProposalIdentity'
    },
    {'1': 'failure_identity', '3': 11, '4': 1, '5': 9, '10': 'failureIdentity'},
    {
      '1': 'comparison_identity',
      '3': 12,
      '4': 1,
      '5': 9,
      '10': 'comparisonIdentity'
    },
    {'1': 'evidence_kind', '3': 13, '4': 1, '5': 9, '10': 'evidenceKind'},
    {'1': 'verified_layer', '3': 14, '4': 1, '5': 9, '10': 'verifiedLayer'},
    {
      '1': 'verified_at_unix_ms',
      '3': 15,
      '4': 1,
      '5': 3,
      '10': 'verifiedAtUnixMs'
    },
    {
      '1': 'created_at_unix_ms',
      '3': 16,
      '4': 1,
      '5': 3,
      '10': 'createdAtUnixMs'
    },
    {
      '1': 'review_until_unix_ms',
      '3': 17,
      '4': 1,
      '5': 3,
      '10': 'reviewUntilUnixMs'
    },
    {'1': 'scope_expanded', '3': 18, '4': 1, '5': 8, '10': 'scopeExpanded'},
    {
      '1': 'new_connections_only',
      '3': 19,
      '4': 1,
      '5': 8,
      '10': 'newConnectionsOnly'
    },
    {
      '1': 'business_completion',
      '3': 20,
      '4': 1,
      '5': 9,
      '10': 'businessCompletion'
    },
    {'1': 'identity_sha256', '3': 21, '4': 1, '5': 9, '10': 'identitySha256'},
  ],
  '8': [
    {'1': '_original_rule_index'},
  ],
};

/// Descriptor for `RuntimePersistentRepairReview`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePersistentRepairReviewDescriptor = $convert.base64Decode(
    'Ch1SdW50aW1lUGVyc2lzdGVudFJlcGFpclJldmlldxI/CgVzY29wZRgBIAEoCzIpLm5ldHBpbG'
    '90LnYxLlJ1bnRpbWVQZXJzaXN0ZW50UmVwYWlyU2NvcGVSBXNjb3BlEksKD3ZlcmlmaWVkX3Rh'
    'cmdldBgCIAEoCzIiLm5ldHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRJZGVudGl0eVIOdmVyaWZpZW'
    'RUYXJnZXQSKQoQdmVyaWZpZWRfYWRkcmVzcxgDIAEoCVIPdmVyaWZpZWRBZGRyZXNzEh0KCnBy'
    'b2ZpbGVfaWQYBCABKAlSCXByb2ZpbGVJZBI1ChZjb25maWd1cmF0aW9uX3JldmlzaW9uGAUgAS'
    'gJUhVjb25maWd1cmF0aW9uUmV2aXNpb24SIwoNc2VsZWN0ZWRfcGF0aBgGIAEoCVIMc2VsZWN0'
    'ZWRQYXRoEjMKE29yaWdpbmFsX3J1bGVfaW5kZXgYByABKA1IAFIRb3JpZ2luYWxSdWxlSW5kZX'
    'iIAQESOgoZb3JpZ2luYWxfcnVsZV9maW5nZXJwcmludBgIIAEoCVIXb3JpZ2luYWxSdWxlRmlu'
    'Z2VycHJpbnQSMgoVc291cmNlX2JpbmRpbmdfc2hhMjU2GAkgASgJUhNzb3VyY2VCaW5kaW5nU2'
    'hhMjU2EjgKGHNvdXJjZV9wcm9wb3NhbF9pZGVudGl0eRgKIAEoCVIWc291cmNlUHJvcG9zYWxJ'
    'ZGVudGl0eRIpChBmYWlsdXJlX2lkZW50aXR5GAsgASgJUg9mYWlsdXJlSWRlbnRpdHkSLwoTY2'
    '9tcGFyaXNvbl9pZGVudGl0eRgMIAEoCVISY29tcGFyaXNvbklkZW50aXR5EiMKDWV2aWRlbmNl'
    'X2tpbmQYDSABKAlSDGV2aWRlbmNlS2luZBIlCg52ZXJpZmllZF9sYXllchgOIAEoCVINdmVyaW'
    'ZpZWRMYXllchItChN2ZXJpZmllZF9hdF91bml4X21zGA8gASgDUhB2ZXJpZmllZEF0VW5peE1z'
    'EisKEmNyZWF0ZWRfYXRfdW5peF9tcxgQIAEoA1IPY3JlYXRlZEF0VW5peE1zEi8KFHJldmlld1'
    '91bnRpbF91bml4X21zGBEgASgDUhFyZXZpZXdVbnRpbFVuaXhNcxIlCg5zY29wZV9leHBhbmRl'
    'ZBgSIAEoCFINc2NvcGVFeHBhbmRlZBIwChRuZXdfY29ubmVjdGlvbnNfb25seRgTIAEoCFISbm'
    'V3Q29ubmVjdGlvbnNPbmx5Ei8KE2J1c2luZXNzX2NvbXBsZXRpb24YFCABKAlSEmJ1c2luZXNz'
    'Q29tcGxldGlvbhInCg9pZGVudGl0eV9zaGEyNTYYFSABKAlSDmlkZW50aXR5U2hhMjU2QhYKFF'
    '9vcmlnaW5hbF9ydWxlX2luZGV4');

@$core
    .Deprecated('Use runtimePersistentRepairExecutionStatusDescriptor instead')
const RuntimePersistentRepairExecutionStatus$json = {
  '1': 'RuntimePersistentRepairExecutionStatus',
  '2': [
    {'1': 'state', '3': 1, '4': 1, '5': 9, '10': 'state'},
    {'1': 'reason_code', '3': 2, '4': 1, '5': 9, '10': 'reasonCode'},
    {
      '1': 'observed_at_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
    {'1': 'snapshot_sha256', '3': 4, '4': 1, '5': 9, '10': 'snapshotSha256'},
    {
      '1': 'snapshot_generation',
      '3': 5,
      '4': 1,
      '5': 4,
      '10': 'snapshotGeneration'
    },
    {'1': 'collection_epoch', '3': 6, '4': 1, '5': 4, '10': 'collectionEpoch'},
    {
      '1': 'collection_sha256',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'collectionSha256'
    },
    {'1': 'owner_epoch', '3': 8, '4': 1, '5': 9, '10': 'ownerEpoch'},
    {'1': 'record_id', '3': 9, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'record_revision', '3': 10, '4': 1, '5': 4, '10': 'recordRevision'},
    {'1': 'record_sha256', '3': 11, '4': 1, '5': 9, '10': 'recordSha256'},
    {'1': 'execution_sha256', '3': 12, '4': 1, '5': 9, '10': 'executionSha256'},
  ],
};

/// Descriptor for `RuntimePersistentRepairExecutionStatus`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePersistentRepairExecutionStatusDescriptor = $convert.base64Decode(
    'CiZSdW50aW1lUGVyc2lzdGVudFJlcGFpckV4ZWN1dGlvblN0YXR1cxIUCgVzdGF0ZRgBIAEoCV'
    'IFc3RhdGUSHwoLcmVhc29uX2NvZGUYAiABKAlSCnJlYXNvbkNvZGUSLQoTb2JzZXJ2ZWRfYXRf'
    'dW5peF9tcxgDIAEoA1IQb2JzZXJ2ZWRBdFVuaXhNcxInCg9zbmFwc2hvdF9zaGEyNTYYBCABKA'
    'lSDnNuYXBzaG90U2hhMjU2Ei8KE3NuYXBzaG90X2dlbmVyYXRpb24YBSABKARSEnNuYXBzaG90'
    'R2VuZXJhdGlvbhIpChBjb2xsZWN0aW9uX2Vwb2NoGAYgASgEUg9jb2xsZWN0aW9uRXBvY2gSKw'
    'oRY29sbGVjdGlvbl9zaGEyNTYYByABKAlSEGNvbGxlY3Rpb25TaGEyNTYSHwoLb3duZXJfZXBv'
    'Y2gYCCABKAlSCm93bmVyRXBvY2gSGwoJcmVjb3JkX2lkGAkgASgJUghyZWNvcmRJZBInCg9yZW'
    'NvcmRfcmV2aXNpb24YCiABKARSDnJlY29yZFJldmlzaW9uEiMKDXJlY29yZF9zaGEyNTYYCyAB'
    'KAlSDHJlY29yZFNoYTI1NhIpChBleGVjdXRpb25fc2hhMjU2GAwgASgJUg9leGVjdXRpb25TaG'
    'EyNTY=');

@$core.Deprecated('Use runtimePersistentRepairRecordDescriptor instead')
const RuntimePersistentRepairRecord$json = {
  '1': 'RuntimePersistentRepairRecord',
  '2': [
    {'1': 'record_id', '3': 1, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'record_revision', '3': 2, '4': 1, '5': 4, '10': 'recordRevision'},
    {'1': 'record_sha256', '3': 3, '4': 1, '5': 9, '10': 'recordSha256'},
    {
      '1': 'saved_record_revision',
      '3': 4,
      '4': 1,
      '5': 4,
      '10': 'savedRecordRevision'
    },
    {'1': 'saved_at_unix_ms', '3': 5, '4': 1, '5': 3, '10': 'savedAtUnixMs'},
    {
      '1': 'changed_at_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'changedAtUnixMs'
    },
    {
      '1': 'state',
      '3': 7,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimePersistentRepairState',
      '10': 'state'
    },
    {
      '1': 'reviewed',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairReview',
      '10': 'reviewed'
    },
    {
      '1': 'execution_status',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairExecutionStatus',
      '10': 'executionStatus'
    },
    {
      '1': 'recent_uses',
      '3': 10,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetEvent',
      '10': 'recentUses'
    },
    {
      '1': 'scoped',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRepairRecord',
      '10': 'scoped'
    },
    {
      '1': 'scoped_recent_uses',
      '3': 12,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRepairUse',
      '10': 'scopedRecentUses'
    },
  ],
};

/// Descriptor for `RuntimePersistentRepairRecord`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePersistentRepairRecordDescriptor = $convert.base64Decode(
    'Ch1SdW50aW1lUGVyc2lzdGVudFJlcGFpclJlY29yZBIbCglyZWNvcmRfaWQYASABKAlSCHJlY2'
    '9yZElkEicKD3JlY29yZF9yZXZpc2lvbhgCIAEoBFIOcmVjb3JkUmV2aXNpb24SIwoNcmVjb3Jk'
    'X3NoYTI1NhgDIAEoCVIMcmVjb3JkU2hhMjU2EjIKFXNhdmVkX3JlY29yZF9yZXZpc2lvbhgEIA'
    'EoBFITc2F2ZWRSZWNvcmRSZXZpc2lvbhInChBzYXZlZF9hdF91bml4X21zGAUgASgDUg1zYXZl'
    'ZEF0VW5peE1zEisKEmNoYW5nZWRfYXRfdW5peF9tcxgGIAEoA1IPY2hhbmdlZEF0VW5peE1zEj'
    '8KBXN0YXRlGAcgASgOMikubmV0cGlsb3QudjEuUnVudGltZVBlcnNpc3RlbnRSZXBhaXJTdGF0'
    'ZVIFc3RhdGUSRgoIcmV2aWV3ZWQYCCABKAsyKi5uZXRwaWxvdC52MS5SdW50aW1lUGVyc2lzdG'
    'VudFJlcGFpclJldmlld1IIcmV2aWV3ZWQSXgoQZXhlY3V0aW9uX3N0YXR1cxgJIAEoCzIzLm5l'
    'dHBpbG90LnYxLlJ1bnRpbWVQZXJzaXN0ZW50UmVwYWlyRXhlY3V0aW9uU3RhdHVzUg9leGVjdX'
    'Rpb25TdGF0dXMSQAoLcmVjZW50X3VzZXMYCiADKAsyHy5uZXRwaWxvdC52MS5SdW50aW1lVGFy'
    'Z2V0RXZlbnRSCnJlY2VudFVzZXMSSAoGc2NvcGVkGAsgASgLMjAubmV0cGlsb3QudjEuUnVudG'
    'ltZVNjb3BlZFBlcnNpc3RlbnRSZXBhaXJSZWNvcmRSBnNjb3BlZBJbChJzY29wZWRfcmVjZW50'
    'X3VzZXMYDCADKAsyLS5uZXRwaWxvdC52MS5SdW50aW1lU2NvcGVkUGVyc2lzdGVudFJlcGFpcl'
    'VzZVIQc2NvcGVkUmVjZW50VXNlcw==');

@$core.Deprecated('Use runtimeScopedPersistentRouteRoleDescriptor instead')
const RuntimeScopedPersistentRouteRole$json = {
  '1': 'RuntimeScopedPersistentRouteRole',
  '2': [
    {'1': 'source_kind', '3': 1, '4': 1, '5': 9, '10': 'sourceKind'},
    {'1': 'name', '3': 2, '4': 1, '5': 9, '10': 'name'},
    {'1': 'kind', '3': 3, '4': 1, '5': 9, '10': 'kind'},
    {
      '1': 'configuration_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'configurationSha256'
    },
    {'1': 'semantic_sha256', '3': 5, '4': 1, '5': 9, '10': 'semanticSha256'},
    {'1': 'member_set_sha256', '3': 6, '4': 1, '5': 9, '10': 'memberSetSha256'},
    {'1': 'provider_name', '3': 7, '4': 1, '5': 9, '10': 'providerName'},
  ],
};

/// Descriptor for `RuntimeScopedPersistentRouteRole`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeScopedPersistentRouteRoleDescriptor = $convert.base64Decode(
    'CiBSdW50aW1lU2NvcGVkUGVyc2lzdGVudFJvdXRlUm9sZRIfCgtzb3VyY2Vfa2luZBgBIAEoCV'
    'IKc291cmNlS2luZBISCgRuYW1lGAIgASgJUgRuYW1lEhIKBGtpbmQYAyABKAlSBGtpbmQSMQoU'
    'Y29uZmlndXJhdGlvbl9zaGEyNTYYBCABKAlSE2NvbmZpZ3VyYXRpb25TaGEyNTYSJwoPc2VtYW'
    '50aWNfc2hhMjU2GAUgASgJUg5zZW1hbnRpY1NoYTI1NhIqChFtZW1iZXJfc2V0X3NoYTI1NhgG'
    'IAEoCVIPbWVtYmVyU2V0U2hhMjU2EiMKDXByb3ZpZGVyX25hbWUYByABKAlSDHByb3ZpZGVyTm'
    'FtZQ==');

@$core.Deprecated('Use runtimeScopedPersistentPathRecipeDescriptor instead')
const RuntimeScopedPersistentPathRecipe$json = {
  '1': 'RuntimeScopedPersistentPathRecipe',
  '2': [
    {'1': 'schema_version', '3': 1, '4': 1, '5': 13, '10': 'schemaVersion'},
    {'1': 'kind', '3': 2, '4': 1, '5': 9, '10': 'kind'},
    {
      '1': 'original_root',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRouteRole',
      '10': 'originalRoot'
    },
    {
      '1': 'selected_root',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRouteRole',
      '10': 'selectedRoot'
    },
    {
      '1': 'first_member',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRouteRole',
      '10': 'firstMember'
    },
    {'1': 'nested_behavior', '3': 6, '4': 1, '5': 9, '10': 'nestedBehavior'},
    {
      '1': 'original_direction',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'originalDirection'
    },
    {
      '1': 'selected_direction',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'selectedDirection'
    },
    {'1': 'identity_sha256', '3': 9, '4': 1, '5': 9, '10': 'identitySha256'},
  ],
};

/// Descriptor for `RuntimeScopedPersistentPathRecipe`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeScopedPersistentPathRecipeDescriptor = $convert.base64Decode(
    'CiFSdW50aW1lU2NvcGVkUGVyc2lzdGVudFBhdGhSZWNpcGUSJQoOc2NoZW1hX3ZlcnNpb24YAS'
    'ABKA1SDXNjaGVtYVZlcnNpb24SEgoEa2luZBgCIAEoCVIEa2luZBJSCg1vcmlnaW5hbF9yb290'
    'GAMgASgLMi0ubmV0cGlsb3QudjEuUnVudGltZVNjb3BlZFBlcnNpc3RlbnRSb3V0ZVJvbGVSDG'
    '9yaWdpbmFsUm9vdBJSCg1zZWxlY3RlZF9yb290GAQgASgLMi0ubmV0cGlsb3QudjEuUnVudGlt'
    'ZVNjb3BlZFBlcnNpc3RlbnRSb3V0ZVJvbGVSDHNlbGVjdGVkUm9vdBJQCgxmaXJzdF9tZW1iZX'
    'IYBSABKAsyLS5uZXRwaWxvdC52MS5SdW50aW1lU2NvcGVkUGVyc2lzdGVudFJvdXRlUm9sZVIL'
    'Zmlyc3RNZW1iZXISJwoPbmVzdGVkX2JlaGF2aW9yGAYgASgJUg5uZXN0ZWRCZWhhdmlvchItCh'
    'JvcmlnaW5hbF9kaXJlY3Rpb24YByABKAlSEW9yaWdpbmFsRGlyZWN0aW9uEi0KEnNlbGVjdGVk'
    'X2RpcmVjdGlvbhgIIAEoCVIRc2VsZWN0ZWREaXJlY3Rpb24SJwoPaWRlbnRpdHlfc2hhMjU2GA'
    'kgASgJUg5pZGVudGl0eVNoYTI1Ng==');

@$core.Deprecated('Use runtimeScopedPersistentRuleAnchorDescriptor instead')
const RuntimeScopedPersistentRuleAnchor$json = {
  '1': 'RuntimeScopedPersistentRuleAnchor',
  '2': [
    {'1': 'binding_ordinal', '3': 1, '4': 1, '5': 13, '10': 'bindingOrdinal'},
    {'1': 'rule_space', '3': 2, '4': 1, '5': 9, '10': 'ruleSpace'},
    {'1': 'rule_index', '3': 3, '4': 1, '5': 13, '10': 'ruleIndex'},
    {'1': 'rule_fingerprint', '3': 4, '4': 1, '5': 9, '10': 'ruleFingerprint'},
    {'1': 'resolution_kind', '3': 5, '4': 1, '5': 9, '10': 'resolutionKind'},
    {'1': 'original_adapter', '3': 6, '4': 1, '5': 9, '10': 'originalAdapter'},
    {'1': 'disposition', '3': 7, '4': 1, '5': 9, '10': 'disposition'},
  ],
};

/// Descriptor for `RuntimeScopedPersistentRuleAnchor`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeScopedPersistentRuleAnchorDescriptor = $convert.base64Decode(
    'CiFSdW50aW1lU2NvcGVkUGVyc2lzdGVudFJ1bGVBbmNob3ISJwoPYmluZGluZ19vcmRpbmFsGA'
    'EgASgNUg5iaW5kaW5nT3JkaW5hbBIdCgpydWxlX3NwYWNlGAIgASgJUglydWxlU3BhY2USHQoK'
    'cnVsZV9pbmRleBgDIAEoDVIJcnVsZUluZGV4EikKEHJ1bGVfZmluZ2VycHJpbnQYBCABKAlSD3'
    'J1bGVGaW5nZXJwcmludBInCg9yZXNvbHV0aW9uX2tpbmQYBSABKAlSDnJlc29sdXRpb25LaW5k'
    'EikKEG9yaWdpbmFsX2FkYXB0ZXIYBiABKAlSD29yaWdpbmFsQWRhcHRlchIgCgtkaXNwb3NpdG'
    'lvbhgHIAEoCVILZGlzcG9zaXRpb24=');

@$core
    .Deprecated('Use runtimeScopedPersistentProviderBindingDescriptor instead')
const RuntimeScopedPersistentProviderBinding$json = {
  '1': 'RuntimeScopedPersistentProviderBinding',
  '2': [
    {'1': 'name', '3': 1, '4': 1, '5': 9, '10': 'name'},
    {'1': 'content_revision', '3': 2, '4': 1, '5': 9, '10': 'contentRevision'},
  ],
};

/// Descriptor for `RuntimeScopedPersistentProviderBinding`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeScopedPersistentProviderBindingDescriptor =
    $convert.base64Decode(
        'CiZSdW50aW1lU2NvcGVkUGVyc2lzdGVudFByb3ZpZGVyQmluZGluZxISCgRuYW1lGAEgASgJUg'
        'RuYW1lEikKEGNvbnRlbnRfcmV2aXNpb24YAiABKAlSD2NvbnRlbnRSZXZpc2lvbg==');

@$core
    .Deprecated('Use runtimeScopedPersistentPermissionIntentDescriptor instead')
const RuntimeScopedPersistentPermissionIntent$json = {
  '1': 'RuntimeScopedPersistentPermissionIntent',
  '2': [
    {
      '1': 'within_original_group',
      '3': 1,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'withinOriginalGroup',
      '17': true
    },
    {
      '1': 'allow_selected_other_root',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'allowSelectedOtherRoot',
      '17': true
    },
    {
      '1': 'direct_to_proxy',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'directToProxy',
      '17': true
    },
    {
      '1': 'proxy_to_direct',
      '3': 4,
      '4': 1,
      '5': 8,
      '9': 3,
      '10': 'proxyToDirect',
      '17': true
    },
  ],
  '8': [
    {'1': '_within_original_group'},
    {'1': '_allow_selected_other_root'},
    {'1': '_direct_to_proxy'},
    {'1': '_proxy_to_direct'},
  ],
};

/// Descriptor for `RuntimeScopedPersistentPermissionIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeScopedPersistentPermissionIntentDescriptor = $convert.base64Decode(
    'CidSdW50aW1lU2NvcGVkUGVyc2lzdGVudFBlcm1pc3Npb25JbnRlbnQSNwoVd2l0aGluX29yaW'
    'dpbmFsX2dyb3VwGAEgASgISABSE3dpdGhpbk9yaWdpbmFsR3JvdXCIAQESPgoZYWxsb3dfc2Vs'
    'ZWN0ZWRfb3RoZXJfcm9vdBgCIAEoCEgBUhZhbGxvd1NlbGVjdGVkT3RoZXJSb290iAEBEisKD2'
    'RpcmVjdF90b19wcm94eRgDIAEoCEgCUg1kaXJlY3RUb1Byb3h5iAEBEisKD3Byb3h5X3RvX2Rp'
    'cmVjdBgEIAEoCEgDUg1wcm94eVRvRGlyZWN0iAEBQhgKFl93aXRoaW5fb3JpZ2luYWxfZ3JvdX'
    'BCHAoaX2FsbG93X3NlbGVjdGVkX290aGVyX3Jvb3RCEgoQX2RpcmVjdF90b19wcm94eUISChBf'
    'cHJveHlfdG9fZGlyZWN0');

@$core.Deprecated('Use runtimeScopedPersistentPermissionsDescriptor instead')
const RuntimeScopedPersistentPermissions$json = {
  '1': 'RuntimeScopedPersistentPermissions',
  '2': [
    {
      '1': 'within_original_group',
      '3': 1,
      '4': 1,
      '5': 8,
      '10': 'withinOriginalGroup'
    },
    {
      '1': 'allow_selected_other_root',
      '3': 2,
      '4': 1,
      '5': 8,
      '10': 'allowSelectedOtherRoot'
    },
    {'1': 'direct_to_proxy', '3': 3, '4': 1, '5': 8, '10': 'directToProxy'},
    {'1': 'proxy_to_direct', '3': 4, '4': 1, '5': 8, '10': 'proxyToDirect'},
  ],
};

/// Descriptor for `RuntimeScopedPersistentPermissions`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeScopedPersistentPermissionsDescriptor =
    $convert.base64Decode(
        'CiJSdW50aW1lU2NvcGVkUGVyc2lzdGVudFBlcm1pc3Npb25zEjIKFXdpdGhpbl9vcmlnaW5hbF'
        '9ncm91cBgBIAEoCFITd2l0aGluT3JpZ2luYWxHcm91cBI5ChlhbGxvd19zZWxlY3RlZF9vdGhl'
        'cl9yb290GAIgASgIUhZhbGxvd1NlbGVjdGVkT3RoZXJSb290EiYKD2RpcmVjdF90b19wcm94eR'
        'gDIAEoCFINZGlyZWN0VG9Qcm94eRImCg9wcm94eV90b19kaXJlY3QYBCABKAhSDXByb3h5VG9E'
        'aXJlY3Q=');

@$core.Deprecated('Use runtimeScopedPersistentEvidenceDescriptor instead')
const RuntimeScopedPersistentEvidence$json = {
  '1': 'RuntimeScopedPersistentEvidence',
  '2': [
    {'1': 'identity_sha256', '3': 1, '4': 1, '5': 9, '10': 'identitySha256'},
    {
      '1': 'comparison_reference',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'comparisonReference'
    },
    {
      '1': 'manual_authorization_reference',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'manualAuthorizationReference'
    },
    {
      '1': 'observation_reference',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'observationReference'
    },
    {
      '1': 'attempt_reference',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'attemptReference'
    },
    {
      '1': 'original_candidate_reference',
      '3': 6,
      '4': 1,
      '5': 9,
      '10': 'originalCandidateReference'
    },
    {
      '1': 'selected_candidate_reference',
      '3': 7,
      '4': 1,
      '5': 9,
      '10': 'selectedCandidateReference'
    },
    {
      '1': 'target',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'destination_ip', '3': 9, '4': 1, '5': 9, '10': 'destinationIp'},
    {
      '1': 'original',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationResult',
      '10': 'original'
    },
    {
      '1': 'selected',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationResult',
      '10': 'selected'
    },
    {
      '1': 'http_contract',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationHTTPContract',
      '10': 'httpContract'
    },
    {
      '1': 'verified_at_unix_ms',
      '3': 13,
      '4': 1,
      '5': 3,
      '10': 'verifiedAtUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 14,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeScopedPersistentEvidence`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeScopedPersistentEvidenceDescriptor = $convert.base64Decode(
    'Ch9SdW50aW1lU2NvcGVkUGVyc2lzdGVudEV2aWRlbmNlEicKD2lkZW50aXR5X3NoYTI1NhgBIA'
    'EoCVIOaWRlbnRpdHlTaGEyNTYSMQoUY29tcGFyaXNvbl9yZWZlcmVuY2UYAiABKAlSE2NvbXBh'
    'cmlzb25SZWZlcmVuY2USRAoebWFudWFsX2F1dGhvcml6YXRpb25fcmVmZXJlbmNlGAMgASgJUh'
    'xtYW51YWxBdXRob3JpemF0aW9uUmVmZXJlbmNlEjMKFW9ic2VydmF0aW9uX3JlZmVyZW5jZRgE'
    'IAEoCVIUb2JzZXJ2YXRpb25SZWZlcmVuY2USKwoRYXR0ZW1wdF9yZWZlcmVuY2UYBSABKAlSEG'
    'F0dGVtcHRSZWZlcmVuY2USQAocb3JpZ2luYWxfY2FuZGlkYXRlX3JlZmVyZW5jZRgGIAEoCVIa'
    'b3JpZ2luYWxDYW5kaWRhdGVSZWZlcmVuY2USQAocc2VsZWN0ZWRfY2FuZGlkYXRlX3JlZmVyZW'
    '5jZRgHIAEoCVIac2VsZWN0ZWRDYW5kaWRhdGVSZWZlcmVuY2USOgoGdGFyZ2V0GAggASgLMiIu'
    'bmV0cGlsb3QudjEuUnVudGltZVRhcmdldElkZW50aXR5UgZ0YXJnZXQSJQoOZGVzdGluYXRpb2'
    '5faXAYCSABKAlSDWRlc3RpbmF0aW9uSXASSAoIb3JpZ2luYWwYCiABKAsyLC5uZXRwaWxvdC52'
    'MS5SdW50aW1lVGFyZ2V0VmVyaWZpY2F0aW9uUmVzdWx0UghvcmlnaW5hbBJICghzZWxlY3RlZB'
    'gLIAEoCzIsLm5ldHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRWZXJpZmljYXRpb25SZXN1bHRSCHNl'
    'bGVjdGVkElcKDWh0dHBfY29udHJhY3QYDCABKAsyMi5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2'
    'V0VmVyaWZpY2F0aW9uSFRUUENvbnRyYWN0UgxodHRwQ29udHJhY3QSLQoTdmVyaWZpZWRfYXRf'
    'dW5peF9tcxgNIAEoA1IQdmVyaWZpZWRBdFVuaXhNcxItChN2YWxpZF91bnRpbF91bml4X21zGA'
    '4gASgDUhB2YWxpZFVudGlsVW5peE1z');

@$core.Deprecated('Use runtimeScopedPersistentRepairReviewDescriptor instead')
const RuntimeScopedPersistentRepairReview$json = {
  '1': 'RuntimeScopedPersistentRepairReview',
  '2': [
    {'1': 'schema_version', '3': 1, '4': 1, '5': 13, '10': 'schemaVersion'},
    {'1': 'profile_id', '3': 2, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'profile_content_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'profileContentSha256'
    },
    {
      '1': 'configuration_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'source_binding_sha256',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'sourceBindingSha256'
    },
    {
      '1': 'rule',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRuleAnchor',
      '10': 'rule'
    },
    {
      '1': 'recipe',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentPathRecipe',
      '10': 'recipe'
    },
    {
      '1': 'scope',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairScope',
      '10': 'scope'
    },
    {
      '1': 'provider_bindings',
      '3': 9,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentProviderBinding',
      '10': 'providerBindings'
    },
    {
      '1': 'permissions',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentPermissions',
      '10': 'permissions'
    },
    {
      '1': 'evidence',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentEvidence',
      '10': 'evidence'
    },
    {'1': 'scope_expanded', '3': 12, '4': 1, '5': 8, '10': 'scopeExpanded'},
    {
      '1': 'new_connections_only',
      '3': 13,
      '4': 1,
      '5': 8,
      '10': 'newConnectionsOnly'
    },
    {
      '1': 'business_completion',
      '3': 14,
      '4': 1,
      '5': 9,
      '10': 'businessCompletion'
    },
    {
      '1': 'created_at_unix_ms',
      '3': 15,
      '4': 1,
      '5': 3,
      '10': 'createdAtUnixMs'
    },
    {
      '1': 'review_until_unix_ms',
      '3': 16,
      '4': 1,
      '5': 3,
      '10': 'reviewUntilUnixMs'
    },
    {'1': 'identity_sha256', '3': 17, '4': 1, '5': 9, '10': 'identitySha256'},
  ],
};

/// Descriptor for `RuntimeScopedPersistentRepairReview`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeScopedPersistentRepairReviewDescriptor = $convert.base64Decode(
    'CiNSdW50aW1lU2NvcGVkUGVyc2lzdGVudFJlcGFpclJldmlldxIlCg5zY2hlbWFfdmVyc2lvbh'
    'gBIAEoDVINc2NoZW1hVmVyc2lvbhIdCgpwcm9maWxlX2lkGAIgASgJUglwcm9maWxlSWQSNAoW'
    'cHJvZmlsZV9jb250ZW50X3NoYTI1NhgDIAEoCVIUcHJvZmlsZUNvbnRlbnRTaGEyNTYSNQoWY2'
    '9uZmlndXJhdGlvbl9yZXZpc2lvbhgEIAEoCVIVY29uZmlndXJhdGlvblJldmlzaW9uEjIKFXNv'
    'dXJjZV9iaW5kaW5nX3NoYTI1NhgFIAEoCVITc291cmNlQmluZGluZ1NoYTI1NhJCCgRydWxlGA'
    'YgASgLMi4ubmV0cGlsb3QudjEuUnVudGltZVNjb3BlZFBlcnNpc3RlbnRSdWxlQW5jaG9yUgRy'
    'dWxlEkYKBnJlY2lwZRgHIAEoCzIuLm5ldHBpbG90LnYxLlJ1bnRpbWVTY29wZWRQZXJzaXN0ZW'
    '50UGF0aFJlY2lwZVIGcmVjaXBlEj8KBXNjb3BlGAggASgLMikubmV0cGlsb3QudjEuUnVudGlt'
    'ZVBlcnNpc3RlbnRSZXBhaXJTY29wZVIFc2NvcGUSYAoRcHJvdmlkZXJfYmluZGluZ3MYCSADKA'
    'syMy5uZXRwaWxvdC52MS5SdW50aW1lU2NvcGVkUGVyc2lzdGVudFByb3ZpZGVyQmluZGluZ1IQ'
    'cHJvdmlkZXJCaW5kaW5ncxJRCgtwZXJtaXNzaW9ucxgKIAEoCzIvLm5ldHBpbG90LnYxLlJ1bn'
    'RpbWVTY29wZWRQZXJzaXN0ZW50UGVybWlzc2lvbnNSC3Blcm1pc3Npb25zEkgKCGV2aWRlbmNl'
    'GAsgASgLMiwubmV0cGlsb3QudjEuUnVudGltZVNjb3BlZFBlcnNpc3RlbnRFdmlkZW5jZVIIZX'
    'ZpZGVuY2USJQoOc2NvcGVfZXhwYW5kZWQYDCABKAhSDXNjb3BlRXhwYW5kZWQSMAoUbmV3X2Nv'
    'bm5lY3Rpb25zX29ubHkYDSABKAhSEm5ld0Nvbm5lY3Rpb25zT25seRIvChNidXNpbmVzc19jb2'
    '1wbGV0aW9uGA4gASgJUhJidXNpbmVzc0NvbXBsZXRpb24SKwoSY3JlYXRlZF9hdF91bml4X21z'
    'GA8gASgDUg9jcmVhdGVkQXRVbml4TXMSLwoUcmV2aWV3X3VudGlsX3VuaXhfbXMYECABKANSEX'
    'Jldmlld1VudGlsVW5peE1zEicKD2lkZW50aXR5X3NoYTI1NhgRIAEoCVIOaWRlbnRpdHlTaGEy'
    'NTY=');

@$core.Deprecated('Use runtimeScopedPersistentRepairRecordDescriptor instead')
const RuntimeScopedPersistentRepairRecord$json = {
  '1': 'RuntimeScopedPersistentRepairRecord',
  '2': [
    {'1': 'schema_version', '3': 1, '4': 1, '5': 13, '10': 'schemaVersion'},
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'saved_revision', '3': 3, '4': 1, '5': 4, '10': 'savedRevision'},
    {'1': 'saved_at_unix_ms', '3': 4, '4': 1, '5': 3, '10': 'savedAtUnixMs'},
    {'1': 'origin', '3': 5, '4': 1, '5': 9, '10': 'origin'},
    {
      '1': 'reviewed',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRepairReview',
      '10': 'reviewed'
    },
    {'1': 'identity_sha256', '3': 7, '4': 1, '5': 9, '10': 'identitySha256'},
  ],
};

/// Descriptor for `RuntimeScopedPersistentRepairRecord`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeScopedPersistentRepairRecordDescriptor = $convert.base64Decode(
    'CiNSdW50aW1lU2NvcGVkUGVyc2lzdGVudFJlcGFpclJlY29yZBIlCg5zY2hlbWFfdmVyc2lvbh'
    'gBIAEoDVINc2NoZW1hVmVyc2lvbhIbCglyZWNvcmRfaWQYAiABKAlSCHJlY29yZElkEiUKDnNh'
    'dmVkX3JldmlzaW9uGAMgASgEUg1zYXZlZFJldmlzaW9uEicKEHNhdmVkX2F0X3VuaXhfbXMYBC'
    'ABKANSDXNhdmVkQXRVbml4TXMSFgoGb3JpZ2luGAUgASgJUgZvcmlnaW4STAoIcmV2aWV3ZWQY'
    'BiABKAsyMC5uZXRwaWxvdC52MS5SdW50aW1lU2NvcGVkUGVyc2lzdGVudFJlcGFpclJldmlld1'
    'IIcmV2aWV3ZWQSJwoPaWRlbnRpdHlfc2hhMjU2GAcgASgJUg5pZGVudGl0eVNoYTI1Ng==');

@$core.Deprecated('Use runtimeScopedPersistentRepairUseDescriptor instead')
const RuntimeScopedPersistentRepairUse$json = {
  '1': 'RuntimeScopedPersistentRepairUse',
  '2': [
    {
      '1': 'attempt_reference',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'attemptReference'
    },
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
    {
      '1': 'saved_record_revision',
      '3': 3,
      '4': 1,
      '5': 4,
      '10': 'savedRecordRevision'
    },
    {
      '1': 'activation_revision',
      '3': 4,
      '4': 1,
      '5': 4,
      '10': 'activationRevision'
    },
    {'1': 'collection_epoch', '3': 5, '4': 1, '5': 4, '10': 'collectionEpoch'},
    {'1': 'record_sha256', '3': 6, '4': 1, '5': 9, '10': 'recordSha256'},
    {
      '1': 'rule',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRuleAnchor',
      '10': 'rule'
    },
    {
      '1': 'target',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'destination_ip', '3': 9, '4': 1, '5': 9, '10': 'destinationIp'},
    {
      '1': 'destination_is_fake_ip',
      '3': 10,
      '4': 1,
      '5': 8,
      '10': 'destinationIsFakeIp'
    },
    {'1': 'adapter_chain', '3': 11, '4': 3, '5': 9, '10': 'adapterChain'},
    {
      '1': 'started_at_unix_ms',
      '3': 12,
      '4': 1,
      '5': 3,
      '10': 'startedAtUnixMs'
    },
    {'1': 'ended_at_unix_ms', '3': 13, '4': 1, '5': 3, '10': 'endedAtUnixMs'},
    {'1': 'upload_bytes', '3': 14, '4': 1, '5': 4, '10': 'uploadBytes'},
    {'1': 'download_bytes', '3': 15, '4': 1, '5': 4, '10': 'downloadBytes'},
    {'1': 'outcome', '3': 16, '4': 1, '5': 9, '10': 'outcome'},
  ],
};

/// Descriptor for `RuntimeScopedPersistentRepairUse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeScopedPersistentRepairUseDescriptor = $convert.base64Decode(
    'CiBSdW50aW1lU2NvcGVkUGVyc2lzdGVudFJlcGFpclVzZRIrChFhdHRlbXB0X3JlZmVyZW5jZR'
    'gBIAEoCVIQYXR0ZW1wdFJlZmVyZW5jZRIbCglyZWNvcmRfaWQYAiABKAlSCHJlY29yZElkEjIK'
    'FXNhdmVkX3JlY29yZF9yZXZpc2lvbhgDIAEoBFITc2F2ZWRSZWNvcmRSZXZpc2lvbhIvChNhY3'
    'RpdmF0aW9uX3JldmlzaW9uGAQgASgEUhJhY3RpdmF0aW9uUmV2aXNpb24SKQoQY29sbGVjdGlv'
    'bl9lcG9jaBgFIAEoBFIPY29sbGVjdGlvbkVwb2NoEiMKDXJlY29yZF9zaGEyNTYYBiABKAlSDH'
    'JlY29yZFNoYTI1NhJCCgRydWxlGAcgASgLMi4ubmV0cGlsb3QudjEuUnVudGltZVNjb3BlZFBl'
    'cnNpc3RlbnRSdWxlQW5jaG9yUgRydWxlEjoKBnRhcmdldBgIIAEoCzIiLm5ldHBpbG90LnYxLl'
    'J1bnRpbWVUYXJnZXRJZGVudGl0eVIGdGFyZ2V0EiUKDmRlc3RpbmF0aW9uX2lwGAkgASgJUg1k'
    'ZXN0aW5hdGlvbklwEjMKFmRlc3RpbmF0aW9uX2lzX2Zha2VfaXAYCiABKAhSE2Rlc3RpbmF0aW'
    '9uSXNGYWtlSXASIwoNYWRhcHRlcl9jaGFpbhgLIAMoCVIMYWRhcHRlckNoYWluEisKEnN0YXJ0'
    'ZWRfYXRfdW5peF9tcxgMIAEoA1IPc3RhcnRlZEF0VW5peE1zEicKEGVuZGVkX2F0X3VuaXhfbX'
    'MYDSABKANSDWVuZGVkQXRVbml4TXMSIQoMdXBsb2FkX2J5dGVzGA4gASgEUgt1cGxvYWRCeXRl'
    'cxIlCg5kb3dubG9hZF9ieXRlcxgPIAEoBFINZG93bmxvYWRCeXRlcxIYCgdvdXRjb21lGBAgAS'
    'gJUgdvdXRjb21l');

@$core.Deprecated('Use readRuntimePersistentRepairsRequestDescriptor instead')
const ReadRuntimePersistentRepairsRequest$json = {
  '1': 'ReadRuntimePersistentRepairsRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
  ],
};

/// Descriptor for `ReadRuntimePersistentRepairsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuntimePersistentRepairsRequestDescriptor =
    $convert.base64Decode(
        'CiNSZWFkUnVudGltZVBlcnNpc3RlbnRSZXBhaXJzUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgAS'
        'gJUglwcm9maWxlSWQ=');

@$core.Deprecated('Use readRuntimePersistentRepairsResponseDescriptor instead')
const ReadRuntimePersistentRepairsResponse$json = {
  '1': 'ReadRuntimePersistentRepairsResponse',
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
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'collection_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'collectionRevision'
    },
    {'1': 'collection_epoch', '3': 5, '4': 1, '5': 4, '10': 'collectionEpoch'},
    {
      '1': 'observed_at_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
    {
      '1': 'records',
      '3': 7,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairRecord',
      '10': 'records'
    },
    {'1': 'complete', '3': 8, '4': 1, '5': 8, '10': 'complete'},
  ],
};

/// Descriptor for `ReadRuntimePersistentRepairsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuntimePersistentRepairsResponseDescriptor = $convert.base64Decode(
    'CiRSZWFkUnVudGltZVBlcnNpc3RlbnRSZXBhaXJzUmVzcG9uc2USHQoKcHJvZmlsZV9pZBgBIA'
    'EoCVIJcHJvZmlsZUlkEksKFHNvdXJjZV9zdGF0ZV92ZXJzaW9uGAIgASgLMhkubmV0cGlsb3Qu'
    'djEuU3RhdGVWZXJzaW9uUhJzb3VyY2VTdGF0ZVZlcnNpb24SNQoWY29uZmlndXJhdGlvbl9yZX'
    'Zpc2lvbhgDIAEoCVIVY29uZmlndXJhdGlvblJldmlzaW9uEi8KE2NvbGxlY3Rpb25fcmV2aXNp'
    'b24YBCABKAlSEmNvbGxlY3Rpb25SZXZpc2lvbhIpChBjb2xsZWN0aW9uX2Vwb2NoGAUgASgEUg'
    '9jb2xsZWN0aW9uRXBvY2gSLQoTb2JzZXJ2ZWRfYXRfdW5peF9tcxgGIAEoA1IQb2JzZXJ2ZWRB'
    'dFVuaXhNcxJECgdyZWNvcmRzGAcgAygLMioubmV0cGlsb3QudjEuUnVudGltZVBlcnNpc3Rlbn'
    'RSZXBhaXJSZWNvcmRSB3JlY29yZHMSGgoIY29tcGxldGUYCCABKAhSCGNvbXBsZXRl');

@$core.Deprecated('Use previewRuntimePersistentRepairRequestDescriptor instead')
const PreviewRuntimePersistentRepairRequest$json = {
  '1': 'PreviewRuntimePersistentRepairRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_configuration_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {
      '1': 'observation',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetObservationRef',
      '10': 'observation'
    },
    {
      '1': 'expected_collection_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedCollectionRevision'
    },
    {
      '1': 'comparison_identity_sha256',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'comparisonIdentitySha256'
    },
    {
      '1': 'selected_path',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'selectedPath'
    },
    {
      '1': 'scope',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairScope',
      '10': 'scope'
    },
    {
      '1': 'scoped',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedReference',
      '10': 'scoped'
    },
    {
      '1': 'comparison_reference',
      '3': 9,
      '4': 1,
      '5': 9,
      '10': 'comparisonReference'
    },
    {
      '1': 'selected_candidate_reference',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'selectedCandidateReference'
    },
    {
      '1': 'persistent_permissions',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentPermissionIntent',
      '10': 'persistentPermissions'
    },
  ],
};

/// Descriptor for `PreviewRuntimePersistentRepairRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewRuntimePersistentRepairRequestDescriptor = $convert.base64Decode(
    'CiVQcmV2aWV3UnVudGltZVBlcnNpc3RlbnRSZXBhaXJSZXF1ZXN0Eh0KCnByb2ZpbGVfaWQYAS'
    'ABKAlSCXByb2ZpbGVJZBJGCh9leHBlY3RlZF9jb25maWd1cmF0aW9uX3JldmlzaW9uGAIgASgJ'
    'Uh1leHBlY3RlZENvbmZpZ3VyYXRpb25SZXZpc2lvbhJTCgtvYnNlcnZhdGlvbhgDIAEoCzIxLm'
    '5ldHBpbG90LnYxLlJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRPYnNlcnZhdGlvblJlZlILb2JzZXJ2'
    'YXRpb24SQAocZXhwZWN0ZWRfY29sbGVjdGlvbl9yZXZpc2lvbhgEIAEoCVIaZXhwZWN0ZWRDb2'
    'xsZWN0aW9uUmV2aXNpb24SPAoaY29tcGFyaXNvbl9pZGVudGl0eV9zaGEyNTYYBSABKAlSGGNv'
    'bXBhcmlzb25JZGVudGl0eVNoYTI1NhI5Cg1zZWxlY3RlZF9wYXRoGAYgASgLMhQubmV0cGlsb3'
    'QudjEuUGF0aFJlZlIMc2VsZWN0ZWRQYXRoEj8KBXNjb3BlGAcgASgLMikubmV0cGlsb3QudjEu'
    'UnVudGltZVBlcnNpc3RlbnRSZXBhaXJTY29wZVIFc2NvcGUSSgoGc2NvcGVkGAggASgLMjIubm'
    'V0cGlsb3QudjEuUnVudGltZVRlbXBvcmFyeVRhcmdldFNjb3BlZFJlZmVyZW5jZVIGc2NvcGVk'
    'EjEKFGNvbXBhcmlzb25fcmVmZXJlbmNlGAkgASgJUhNjb21wYXJpc29uUmVmZXJlbmNlEkAKHH'
    'NlbGVjdGVkX2NhbmRpZGF0ZV9yZWZlcmVuY2UYCiABKAlSGnNlbGVjdGVkQ2FuZGlkYXRlUmVm'
    'ZXJlbmNlEmsKFnBlcnNpc3RlbnRfcGVybWlzc2lvbnMYCyABKAsyNC5uZXRwaWxvdC52MS5SdW'
    '50aW1lU2NvcGVkUGVyc2lzdGVudFBlcm1pc3Npb25JbnRlbnRSFXBlcnNpc3RlbnRQZXJtaXNz'
    'aW9ucw==');

@$core.Deprecated('Use runtimePersistentRepairPriorityChangeDescriptor instead')
const RuntimePersistentRepairPriorityChange$json = {
  '1': 'RuntimePersistentRepairPriorityChange',
  '2': [
    {'1': 'record_id', '3': 1, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'record_revision', '3': 2, '4': 1, '5': 4, '10': 'recordRevision'},
    {'1': 'record_sha256', '3': 3, '4': 1, '5': 9, '10': 'recordSha256'},
    {
      '1': 'scope',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairScope',
      '10': 'scope'
    },
    {'1': 'selected_path', '3': 5, '4': 1, '5': 9, '10': 'selectedPath'},
    {
      '1': 'scoped',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRepairReview',
      '10': 'scoped'
    },
  ],
};

/// Descriptor for `RuntimePersistentRepairPriorityChange`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePersistentRepairPriorityChangeDescriptor = $convert.base64Decode(
    'CiVSdW50aW1lUGVyc2lzdGVudFJlcGFpclByaW9yaXR5Q2hhbmdlEhsKCXJlY29yZF9pZBgBIA'
    'EoCVIIcmVjb3JkSWQSJwoPcmVjb3JkX3JldmlzaW9uGAIgASgEUg5yZWNvcmRSZXZpc2lvbhIj'
    'Cg1yZWNvcmRfc2hhMjU2GAMgASgJUgxyZWNvcmRTaGEyNTYSPwoFc2NvcGUYBCABKAsyKS5uZX'
    'RwaWxvdC52MS5SdW50aW1lUGVyc2lzdGVudFJlcGFpclNjb3BlUgVzY29wZRIjCg1zZWxlY3Rl'
    'ZF9wYXRoGAUgASgJUgxzZWxlY3RlZFBhdGgSSAoGc2NvcGVkGAYgASgLMjAubmV0cGlsb3Qudj'
    'EuUnVudGltZVNjb3BlZFBlcnNpc3RlbnRSZXBhaXJSZXZpZXdSBnNjb3BlZA==');

@$core
    .Deprecated('Use previewRuntimePersistentRepairResponseDescriptor instead')
const PreviewRuntimePersistentRepairResponse$json = {
  '1': 'PreviewRuntimePersistentRepairResponse',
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
      '1': 'collection_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'collectionRevision'
    },
    {'1': 'preview_id', '3': 4, '4': 1, '5': 9, '10': 'previewId'},
    {'1': 'preview_sha256', '3': 5, '4': 1, '5': 9, '10': 'previewSha256'},
    {
      '1': 'valid_until_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {
      '1': 'reviewed',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairReview',
      '10': 'reviewed'
    },
    {
      '1': 'scoped',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRepairReview',
      '10': 'scoped'
    },
    {
      '1': 'potential_priority_changes',
      '3': 8,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairPriorityChange',
      '10': 'potentialPriorityChanges'
    },
  ],
};

/// Descriptor for `PreviewRuntimePersistentRepairResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewRuntimePersistentRepairResponseDescriptor = $convert.base64Decode(
    'CiZQcmV2aWV3UnVudGltZVBlcnNpc3RlbnRSZXBhaXJSZXNwb25zZRIdCgpwcm9maWxlX2lkGA'
    'EgASgJUglwcm9maWxlSWQSSwoUc291cmNlX3N0YXRlX3ZlcnNpb24YAiABKAsyGS5uZXRwaWxv'
    'dC52MS5TdGF0ZVZlcnNpb25SEnNvdXJjZVN0YXRlVmVyc2lvbhIvChNjb2xsZWN0aW9uX3Jldm'
    'lzaW9uGAMgASgJUhJjb2xsZWN0aW9uUmV2aXNpb24SHQoKcHJldmlld19pZBgEIAEoCVIJcHJl'
    'dmlld0lkEiUKDnByZXZpZXdfc2hhMjU2GAUgASgJUg1wcmV2aWV3U2hhMjU2Ei0KE3ZhbGlkX3'
    'VudGlsX3VuaXhfbXMYBiABKANSEHZhbGlkVW50aWxVbml4TXMSRgoIcmV2aWV3ZWQYByABKAsy'
    'Ki5uZXRwaWxvdC52MS5SdW50aW1lUGVyc2lzdGVudFJlcGFpclJldmlld1IIcmV2aWV3ZWQSSA'
    'oGc2NvcGVkGAkgASgLMjAubmV0cGlsb3QudjEuUnVudGltZVNjb3BlZFBlcnNpc3RlbnRSZXBh'
    'aXJSZXZpZXdSBnNjb3BlZBJwChpwb3RlbnRpYWxfcHJpb3JpdHlfY2hhbmdlcxgIIAMoCzIyLm'
    '5ldHBpbG90LnYxLlJ1bnRpbWVQZXJzaXN0ZW50UmVwYWlyUHJpb3JpdHlDaGFuZ2VSGHBvdGVu'
    'dGlhbFByaW9yaXR5Q2hhbmdlcw==');

@$core.Deprecated('Use applyRuntimePersistentRepairRequestDescriptor instead')
const ApplyRuntimePersistentRepairRequest$json = {
  '1': 'ApplyRuntimePersistentRepairRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'preview_id', '3': 2, '4': 1, '5': 9, '10': 'previewId'},
    {'1': 'preview_sha256', '3': 3, '4': 1, '5': 9, '10': 'previewSha256'},
    {
      '1': 'expected_collection_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedCollectionRevision'
    },
    {
      '1': 'acknowledge_expanded_scope',
      '3': 5,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'acknowledgeExpandedScope',
      '17': true
    },
    {
      '1': 'acknowledge_priority',
      '3': 6,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'acknowledgePriority',
      '17': true
    },
    {
      '1': 'acknowledge_persistent',
      '3': 7,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'acknowledgePersistent',
      '17': true
    },
  ],
  '8': [
    {'1': '_acknowledge_expanded_scope'},
    {'1': '_acknowledge_priority'},
    {'1': '_acknowledge_persistent'},
  ],
};

/// Descriptor for `ApplyRuntimePersistentRepairRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List applyRuntimePersistentRepairRequestDescriptor = $convert.base64Decode(
    'CiNBcHBseVJ1bnRpbWVQZXJzaXN0ZW50UmVwYWlyUmVxdWVzdBIdCgpwcm9maWxlX2lkGAEgAS'
    'gJUglwcm9maWxlSWQSHQoKcHJldmlld19pZBgCIAEoCVIJcHJldmlld0lkEiUKDnByZXZpZXdf'
    'c2hhMjU2GAMgASgJUg1wcmV2aWV3U2hhMjU2EkAKHGV4cGVjdGVkX2NvbGxlY3Rpb25fcmV2aX'
    'Npb24YBCABKAlSGmV4cGVjdGVkQ29sbGVjdGlvblJldmlzaW9uEkEKGmFja25vd2xlZGdlX2V4'
    'cGFuZGVkX3Njb3BlGAUgASgISABSGGFja25vd2xlZGdlRXhwYW5kZWRTY29wZYgBARI2ChRhY2'
    'tub3dsZWRnZV9wcmlvcml0eRgGIAEoCEgBUhNhY2tub3dsZWRnZVByaW9yaXR5iAEBEjoKFmFj'
    'a25vd2xlZGdlX3BlcnNpc3RlbnQYByABKAhIAlIVYWNrbm93bGVkZ2VQZXJzaXN0ZW50iAEBQh'
    '0KG19hY2tub3dsZWRnZV9leHBhbmRlZF9zY29wZUIXChVfYWNrbm93bGVkZ2VfcHJpb3JpdHlC'
    'GQoXX2Fja25vd2xlZGdlX3BlcnNpc3RlbnQ=');

@$core.Deprecated('Use revokeRuntimePersistentRepairRequestDescriptor instead')
const RevokeRuntimePersistentRepairRequest$json = {
  '1': 'RevokeRuntimePersistentRepairRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
    {
      '1': 'expected_record_revision',
      '3': 3,
      '4': 1,
      '5': 4,
      '10': 'expectedRecordRevision'
    },
    {
      '1': 'expected_record_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedRecordSha256'
    },
    {
      '1': 'expected_collection_revision',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'expectedCollectionRevision'
    },
  ],
};

/// Descriptor for `RevokeRuntimePersistentRepairRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List revokeRuntimePersistentRepairRequestDescriptor = $convert.base64Decode(
    'CiRSZXZva2VSdW50aW1lUGVyc2lzdGVudFJlcGFpclJlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIA'
    'EoCVIJcHJvZmlsZUlkEhsKCXJlY29yZF9pZBgCIAEoCVIIcmVjb3JkSWQSOAoYZXhwZWN0ZWRf'
    'cmVjb3JkX3JldmlzaW9uGAMgASgEUhZleHBlY3RlZFJlY29yZFJldmlzaW9uEjQKFmV4cGVjdG'
    'VkX3JlY29yZF9zaGEyNTYYBCABKAlSFGV4cGVjdGVkUmVjb3JkU2hhMjU2EkAKHGV4cGVjdGVk'
    'X2NvbGxlY3Rpb25fcmV2aXNpb24YBSABKAlSGmV4cGVjdGVkQ29sbGVjdGlvblJldmlzaW9u');

@$core.Deprecated('Use runtimePersistentRepairMutationResultDescriptor instead')
const RuntimePersistentRepairMutationResult$json = {
  '1': 'RuntimePersistentRepairMutationResult',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'record_revision', '3': 3, '4': 1, '5': 4, '10': 'recordRevision'},
    {'1': 'record_sha256', '3': 4, '4': 1, '5': 9, '10': 'recordSha256'},
    {
      '1': 'collection_revision',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'collectionRevision'
    },
    {'1': 'collection_epoch', '3': 6, '4': 1, '5': 4, '10': 'collectionEpoch'},
    {
      '1': 'state',
      '3': 7,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.RuntimePersistentRepairState',
      '10': 'state'
    },
  ],
};

/// Descriptor for `RuntimePersistentRepairMutationResult`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePersistentRepairMutationResultDescriptor = $convert.base64Decode(
    'CiVSdW50aW1lUGVyc2lzdGVudFJlcGFpck11dGF0aW9uUmVzdWx0Eh0KCnByb2ZpbGVfaWQYAS'
    'ABKAlSCXByb2ZpbGVJZBIbCglyZWNvcmRfaWQYAiABKAlSCHJlY29yZElkEicKD3JlY29yZF9y'
    'ZXZpc2lvbhgDIAEoBFIOcmVjb3JkUmV2aXNpb24SIwoNcmVjb3JkX3NoYTI1NhgEIAEoCVIMcm'
    'Vjb3JkU2hhMjU2Ei8KE2NvbGxlY3Rpb25fcmV2aXNpb24YBSABKAlSEmNvbGxlY3Rpb25SZXZp'
    'c2lvbhIpChBjb2xsZWN0aW9uX2Vwb2NoGAYgASgEUg9jb2xsZWN0aW9uRXBvY2gSPwoFc3RhdG'
    'UYByABKA4yKS5uZXRwaWxvdC52MS5SdW50aW1lUGVyc2lzdGVudFJlcGFpclN0YXRlUgVzdGF0'
    'ZQ==');

@$core.Deprecated(
    'Use setRuntimePersistentRepairEnabledRequestDescriptor instead')
const SetRuntimePersistentRepairEnabledRequest$json = {
  '1': 'SetRuntimePersistentRepairEnabledRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
    {
      '1': 'expected_record_revision',
      '3': 3,
      '4': 1,
      '5': 4,
      '10': 'expectedRecordRevision'
    },
    {
      '1': 'expected_record_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedRecordSha256'
    },
    {
      '1': 'expected_collection_revision',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'expectedCollectionRevision'
    },
    {
      '1': 'expected_configuration_revision',
      '3': 6,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {
      '1': 'enabled',
      '3': 7,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'enabled',
      '17': true
    },
  ],
  '8': [
    {'1': '_enabled'},
  ],
};

/// Descriptor for `SetRuntimePersistentRepairEnabledRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List setRuntimePersistentRepairEnabledRequestDescriptor = $convert.base64Decode(
    'CihTZXRSdW50aW1lUGVyc2lzdGVudFJlcGFpckVuYWJsZWRSZXF1ZXN0Eh0KCnByb2ZpbGVfaW'
    'QYASABKAlSCXByb2ZpbGVJZBIbCglyZWNvcmRfaWQYAiABKAlSCHJlY29yZElkEjgKGGV4cGVj'
    'dGVkX3JlY29yZF9yZXZpc2lvbhgDIAEoBFIWZXhwZWN0ZWRSZWNvcmRSZXZpc2lvbhI0ChZleH'
    'BlY3RlZF9yZWNvcmRfc2hhMjU2GAQgASgJUhRleHBlY3RlZFJlY29yZFNoYTI1NhJAChxleHBl'
    'Y3RlZF9jb2xsZWN0aW9uX3JldmlzaW9uGAUgASgJUhpleHBlY3RlZENvbGxlY3Rpb25SZXZpc2'
    'lvbhJGCh9leHBlY3RlZF9jb25maWd1cmF0aW9uX3JldmlzaW9uGAYgASgJUh1leHBlY3RlZENv'
    'bmZpZ3VyYXRpb25SZXZpc2lvbhIdCgdlbmFibGVkGAcgASgISABSB2VuYWJsZWSIAQFCCgoIX2'
    'VuYWJsZWQ=');

@$core
    .Deprecated('Use runtimePersistentRepairMutationResponseDescriptor instead')
const RuntimePersistentRepairMutationResponse$json = {
  '1': 'RuntimePersistentRepairMutationResponse',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'mutation',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
    {
      '1': 'result',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairMutationResult',
      '10': 'result'
    },
  ],
};

/// Descriptor for `RuntimePersistentRepairMutationResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimePersistentRepairMutationResponseDescriptor =
    $convert.base64Decode(
        'CidSdW50aW1lUGVyc2lzdGVudFJlcGFpck11dGF0aW9uUmVzcG9uc2USHQoKcHJvZmlsZV9pZB'
        'gBIAEoCVIJcHJvZmlsZUlkEjgKCG11dGF0aW9uGAIgASgLMhwubmV0cGlsb3QudjEuTXV0YXRp'
        'b25SZWNlaXB0UghtdXRhdGlvbhJKCgZyZXN1bHQYAyABKAsyMi5uZXRwaWxvdC52MS5SdW50aW'
        '1lUGVyc2lzdGVudFJlcGFpck11dGF0aW9uUmVzdWx0UgZyZXN1bHQ=');

@$core.Deprecated('Use pendingPersistentRepairApplyIntentDescriptor instead')
const PendingPersistentRepairApplyIntent$json = {
  '1': 'PendingPersistentRepairApplyIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ApplyRuntimePersistentRepairRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
    {
      '1': 'reviewed',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairReview',
      '10': 'reviewed'
    },
    {
      '1': 'potential_priority_changes',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairPriorityChange',
      '10': 'potentialPriorityChanges'
    },
    {
      '1': 'scoped',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRepairReview',
      '10': 'scoped'
    },
  ],
};

/// Descriptor for `PendingPersistentRepairApplyIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pendingPersistentRepairApplyIntentDescriptor = $convert.base64Decode(
    'CiJQZW5kaW5nUGVyc2lzdGVudFJlcGFpckFwcGx5SW50ZW50EkoKB2NvbW1hbmQYASABKAsyMC'
    '5uZXRwaWxvdC52MS5BcHBseVJ1bnRpbWVQZXJzaXN0ZW50UmVwYWlyUmVxdWVzdFIHY29tbWFu'
    'ZBI7CgxtdXRhdGlvbl9yZWYYAiABKAsyGC5uZXRwaWxvdC52MS5NdXRhdGlvblJlZlILbXV0YX'
    'Rpb25SZWYSRgoIcmV2aWV3ZWQYAyABKAsyKi5uZXRwaWxvdC52MS5SdW50aW1lUGVyc2lzdGVu'
    'dFJlcGFpclJldmlld1IIcmV2aWV3ZWQScAoacG90ZW50aWFsX3ByaW9yaXR5X2NoYW5nZXMYBC'
    'ADKAsyMi5uZXRwaWxvdC52MS5SdW50aW1lUGVyc2lzdGVudFJlcGFpclByaW9yaXR5Q2hhbmdl'
    'Uhhwb3RlbnRpYWxQcmlvcml0eUNoYW5nZXMSSAoGc2NvcGVkGAUgASgLMjAubmV0cGlsb3Qudj'
    'EuUnVudGltZVNjb3BlZFBlcnNpc3RlbnRSZXBhaXJSZXZpZXdSBnNjb3BlZA==');

@$core.Deprecated('Use pendingPersistentRepairRevokeIntentDescriptor instead')
const PendingPersistentRepairRevokeIntent$json = {
  '1': 'PendingPersistentRepairRevokeIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RevokeRuntimePersistentRepairRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
    {
      '1': 'reviewed',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairReview',
      '10': 'reviewed'
    },
    {
      '1': 'scoped',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRepairReview',
      '10': 'scoped'
    },
  ],
};

/// Descriptor for `PendingPersistentRepairRevokeIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pendingPersistentRepairRevokeIntentDescriptor = $convert.base64Decode(
    'CiNQZW5kaW5nUGVyc2lzdGVudFJlcGFpclJldm9rZUludGVudBJLCgdjb21tYW5kGAEgASgLMj'
    'EubmV0cGlsb3QudjEuUmV2b2tlUnVudGltZVBlcnNpc3RlbnRSZXBhaXJSZXF1ZXN0Ugdjb21t'
    'YW5kEjsKDG11dGF0aW9uX3JlZhgCIAEoCzIYLm5ldHBpbG90LnYxLk11dGF0aW9uUmVmUgttdX'
    'RhdGlvblJlZhJGCghyZXZpZXdlZBgDIAEoCzIqLm5ldHBpbG90LnYxLlJ1bnRpbWVQZXJzaXN0'
    'ZW50UmVwYWlyUmV2aWV3UghyZXZpZXdlZBJICgZzY29wZWQYBCABKAsyMC5uZXRwaWxvdC52MS'
    '5SdW50aW1lU2NvcGVkUGVyc2lzdGVudFJlcGFpclJldmlld1IGc2NvcGVk');

@$core.Deprecated('Use pendingPersistentRepairEnabledIntentDescriptor instead')
const PendingPersistentRepairEnabledIntent$json = {
  '1': 'PendingPersistentRepairEnabledIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SetRuntimePersistentRepairEnabledRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
    {
      '1': 'reviewed',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairReview',
      '10': 'reviewed'
    },
    {
      '1': 'scoped',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeScopedPersistentRepairReview',
      '10': 'scoped'
    },
  ],
};

/// Descriptor for `PendingPersistentRepairEnabledIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pendingPersistentRepairEnabledIntentDescriptor = $convert.base64Decode(
    'CiRQZW5kaW5nUGVyc2lzdGVudFJlcGFpckVuYWJsZWRJbnRlbnQSTwoHY29tbWFuZBgBIAEoCz'
    'I1Lm5ldHBpbG90LnYxLlNldFJ1bnRpbWVQZXJzaXN0ZW50UmVwYWlyRW5hYmxlZFJlcXVlc3RS'
    'B2NvbW1hbmQSOwoMbXV0YXRpb25fcmVmGAIgASgLMhgubmV0cGlsb3QudjEuTXV0YXRpb25SZW'
    'ZSC211dGF0aW9uUmVmEkYKCHJldmlld2VkGAMgASgLMioubmV0cGlsb3QudjEuUnVudGltZVBl'
    'cnNpc3RlbnRSZXBhaXJSZXZpZXdSCHJldmlld2VkEkgKBnNjb3BlZBgEIAEoCzIwLm5ldHBpbG'
    '90LnYxLlJ1bnRpbWVTY29wZWRQZXJzaXN0ZW50UmVwYWlyUmV2aWV3UgZzY29wZWQ=');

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
    {
      '1': 'configuration_revision',
      '3': 16,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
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
    'cmF0aW9uGA8gASgEUhFuZXR3b3JrR2VuZXJhdGlvbhI1ChZjb25maWd1cmF0aW9uX3JldmlzaW'
    '9uGBAgASgJUhVjb25maWd1cmF0aW9uUmV2aXNpb24=');

@$core.Deprecated('Use pendingTargetClearIntentDescriptor instead')
const PendingTargetClearIntent$json = {
  '1': 'PendingTargetClearIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ClearRuntimeTargetEvidenceRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
  ],
};

/// Descriptor for `PendingTargetClearIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pendingTargetClearIntentDescriptor = $convert.base64Decode(
    'ChhQZW5kaW5nVGFyZ2V0Q2xlYXJJbnRlbnQSSAoHY29tbWFuZBgBIAEoCzIuLm5ldHBpbG90Ln'
    'YxLkNsZWFyUnVudGltZVRhcmdldEV2aWRlbmNlUmVxdWVzdFIHY29tbWFuZBI7CgxtdXRhdGlv'
    'bl9yZWYYAiABKAsyGC5uZXRwaWxvdC52MS5NdXRhdGlvblJlZlILbXV0YXRpb25SZWY=');

@$core
    .Deprecated('Use pendingTemporaryTargetRouteApplyIntentDescriptor instead')
const PendingTemporaryTargetRouteApplyIntent$json = {
  '1': 'PendingTemporaryTargetRouteApplyIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ApplyRuntimeTemporaryTargetRouteRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
    {
      '1': 'reviewed_scope',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetMatchScope',
      '10': 'reviewedScope'
    },
    {
      '1': 'reviewed_path',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'reviewedPath'
    },
    {
      '1': 'reviewed_duration_seconds',
      '3': 5,
      '4': 1,
      '5': 13,
      '10': 'reviewedDurationSeconds'
    },
    {
      '1': 'reviewed_scoped_context',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedContext',
      '10': 'reviewedScopedContext'
    },
  ],
};

/// Descriptor for `PendingTemporaryTargetRouteApplyIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pendingTemporaryTargetRouteApplyIntentDescriptor = $convert.base64Decode(
    'CiZQZW5kaW5nVGVtcG9yYXJ5VGFyZ2V0Um91dGVBcHBseUludGVudBJOCgdjb21tYW5kGAEgAS'
    'gLMjQubmV0cGlsb3QudjEuQXBwbHlSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVSZXF1ZXN0'
    'Ugdjb21tYW5kEjsKDG11dGF0aW9uX3JlZhgCIAEoCzIYLm5ldHBpbG90LnYxLk11dGF0aW9uUm'
    'VmUgttdXRhdGlvblJlZhJUCg5yZXZpZXdlZF9zY29wZRgDIAEoCzItLm5ldHBpbG90LnYxLlJ1'
    'bnRpbWVUZW1wb3JhcnlUYXJnZXRNYXRjaFNjb3BlUg1yZXZpZXdlZFNjb3BlEjkKDXJldmlld2'
    'VkX3BhdGgYBCABKAsyFC5uZXRwaWxvdC52MS5QYXRoUmVmUgxyZXZpZXdlZFBhdGgSOgoZcmV2'
    'aWV3ZWRfZHVyYXRpb25fc2Vjb25kcxgFIAEoDVIXcmV2aWV3ZWREdXJhdGlvblNlY29uZHMSaA'
    'oXcmV2aWV3ZWRfc2NvcGVkX2NvbnRleHQYBiABKAsyMC5uZXRwaWxvdC52MS5SdW50aW1lVGVt'
    'cG9yYXJ5VGFyZ2V0U2NvcGVkQ29udGV4dFIVcmV2aWV3ZWRTY29wZWRDb250ZXh0');

@$core
    .Deprecated('Use pendingTemporaryTargetRouteRevokeIntentDescriptor instead')
const PendingTemporaryTargetRouteRevokeIntent$json = {
  '1': 'PendingTemporaryTargetRouteRevokeIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RevokeRuntimeTemporaryTargetRouteRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
    {
      '1': 'reviewed_scope',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetMatchScope',
      '10': 'reviewedScope'
    },
    {
      '1': 'reviewed_path',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PathRef',
      '10': 'reviewedPath'
    },
    {
      '1': 'reviewed_scoped_context',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetScopedContext',
      '10': 'reviewedScopedContext'
    },
  ],
};

/// Descriptor for `PendingTemporaryTargetRouteRevokeIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pendingTemporaryTargetRouteRevokeIntentDescriptor = $convert.base64Decode(
    'CidQZW5kaW5nVGVtcG9yYXJ5VGFyZ2V0Um91dGVSZXZva2VJbnRlbnQSTwoHY29tbWFuZBgBIA'
    'EoCzI1Lm5ldHBpbG90LnYxLlJldm9rZVJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRSb3V0ZVJlcXVl'
    'c3RSB2NvbW1hbmQSOwoMbXV0YXRpb25fcmVmGAIgASgLMhgubmV0cGlsb3QudjEuTXV0YXRpb2'
    '5SZWZSC211dGF0aW9uUmVmElQKDnJldmlld2VkX3Njb3BlGAMgASgLMi0ubmV0cGlsb3QudjEu'
    'UnVudGltZVRlbXBvcmFyeVRhcmdldE1hdGNoU2NvcGVSDXJldmlld2VkU2NvcGUSOQoNcmV2aW'
    'V3ZWRfcGF0aBgEIAEoCzIULm5ldHBpbG90LnYxLlBhdGhSZWZSDHJldmlld2VkUGF0aBJoChdy'
    'ZXZpZXdlZF9zY29wZWRfY29udGV4dBgFIAEoCzIwLm5ldHBpbG90LnYxLlJ1bnRpbWVUZW1wb3'
    'JhcnlUYXJnZXRTY29wZWRDb250ZXh0UhVyZXZpZXdlZFNjb3BlZENvbnRleHQ=');

@$core.Deprecated(
    'Use pendingEnhancementTargetCacheClearIntentDescriptor instead')
const PendingEnhancementTargetCacheClearIntent$json = {
  '1': 'PendingEnhancementTargetCacheClearIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ClearRuntimeEnhancementTargetCacheRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
  ],
};

/// Descriptor for `PendingEnhancementTargetCacheClearIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pendingEnhancementTargetCacheClearIntentDescriptor =
    $convert.base64Decode(
        'CihQZW5kaW5nRW5oYW5jZW1lbnRUYXJnZXRDYWNoZUNsZWFySW50ZW50ElAKB2NvbW1hbmQYAS'
        'ABKAsyNi5uZXRwaWxvdC52MS5DbGVhclJ1bnRpbWVFbmhhbmNlbWVudFRhcmdldENhY2hlUmVx'
        'dWVzdFIHY29tbWFuZBI7CgxtdXRhdGlvbl9yZWYYAiABKAsyGC5uZXRwaWxvdC52MS5NdXRhdG'
        'lvblJlZlILbXV0YXRpb25SZWY=');

@$core.Deprecated(
    'Use pendingEnhancementTargetCacheRestoreIntentDescriptor instead')
const PendingEnhancementTargetCacheRestoreIntent$json = {
  '1': 'PendingEnhancementTargetCacheRestoreIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RestoreRuntimeEnhancementTargetCacheRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
  ],
};

/// Descriptor for `PendingEnhancementTargetCacheRestoreIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    pendingEnhancementTargetCacheRestoreIntentDescriptor =
    $convert.base64Decode(
        'CipQZW5kaW5nRW5oYW5jZW1lbnRUYXJnZXRDYWNoZVJlc3RvcmVJbnRlbnQSUgoHY29tbWFuZB'
        'gBIAEoCzI4Lm5ldHBpbG90LnYxLlJlc3RvcmVSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNo'
        'ZVJlcXVlc3RSB2NvbW1hbmQSOwoMbXV0YXRpb25fcmVmGAIgASgLMhgubmV0cGlsb3QudjEuTX'
        'V0YXRpb25SZWZSC211dGF0aW9uUmVm');

@$core.Deprecated('Use pendingTargetTransferControlIntentDescriptor instead')
const PendingTargetTransferControlIntent$json = {
  '1': 'PendingTargetTransferControlIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SetRuntimeTargetTransferPausedRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
  ],
};

/// Descriptor for `PendingTargetTransferControlIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pendingTargetTransferControlIntentDescriptor =
    $convert.base64Decode(
        'CiJQZW5kaW5nVGFyZ2V0VHJhbnNmZXJDb250cm9sSW50ZW50EkwKB2NvbW1hbmQYASABKAsyMi'
        '5uZXRwaWxvdC52MS5TZXRSdW50aW1lVGFyZ2V0VHJhbnNmZXJQYXVzZWRSZXF1ZXN0Ugdjb21t'
        'YW5kEjsKDG11dGF0aW9uX3JlZhgCIAEoCzIYLm5ldHBpbG90LnYxLk11dGF0aW9uUmVmUgttdX'
        'RhdGlvblJlZg==');

@$core.Deprecated('Use pendingEnhancementGrantConfirmIntentDescriptor instead')
const PendingEnhancementGrantConfirmIntent$json = {
  '1': 'PendingEnhancementGrantConfirmIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ConfirmEnhancementGrantRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
    {
      '1': 'reviewed',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantReview',
      '10': 'reviewed'
    },
  ],
};

/// Descriptor for `PendingEnhancementGrantConfirmIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pendingEnhancementGrantConfirmIntentDescriptor =
    $convert.base64Decode(
        'CiRQZW5kaW5nRW5oYW5jZW1lbnRHcmFudENvbmZpcm1JbnRlbnQSRQoHY29tbWFuZBgBIAEoCz'
        'IrLm5ldHBpbG90LnYxLkNvbmZpcm1FbmhhbmNlbWVudEdyYW50UmVxdWVzdFIHY29tbWFuZBI7'
        'CgxtdXRhdGlvbl9yZWYYAiABKAsyGC5uZXRwaWxvdC52MS5NdXRhdGlvblJlZlILbXV0YXRpb2'
        '5SZWYSPwoIcmV2aWV3ZWQYAyABKAsyIy5uZXRwaWxvdC52MS5FbmhhbmNlbWVudEdyYW50UmV2'
        'aWV3UghyZXZpZXdlZA==');

@$core.Deprecated('Use pendingEnhancementGrantRevokeIntentDescriptor instead')
const PendingEnhancementGrantRevokeIntent$json = {
  '1': 'PendingEnhancementGrantRevokeIntent',
  '2': [
    {
      '1': 'command',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RevokeEnhancementGrantRequest',
      '10': 'command'
    },
    {
      '1': 'mutation_ref',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationRef',
      '10': 'mutationRef'
    },
    {
      '1': 'reviewed_record',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantRecord',
      '10': 'reviewedRecord'
    },
  ],
};

/// Descriptor for `PendingEnhancementGrantRevokeIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List pendingEnhancementGrantRevokeIntentDescriptor =
    $convert.base64Decode(
        'CiNQZW5kaW5nRW5oYW5jZW1lbnRHcmFudFJldm9rZUludGVudBJECgdjb21tYW5kGAEgASgLMi'
        'oubmV0cGlsb3QudjEuUmV2b2tlRW5oYW5jZW1lbnRHcmFudFJlcXVlc3RSB2NvbW1hbmQSOwoM'
        'bXV0YXRpb25fcmVmGAIgASgLMhgubmV0cGlsb3QudjEuTXV0YXRpb25SZWZSC211dGF0aW9uUm'
        'VmEkwKD3Jldmlld2VkX3JlY29yZBgDIAEoCzIjLm5ldHBpbG90LnYxLkVuaGFuY2VtZW50R3Jh'
        'bnRSZWNvcmRSDnJldmlld2VkUmVjb3Jk');

@$core.Deprecated('Use targetOperationIntentDescriptor instead')
const TargetOperationIntent$json = {
  '1': 'TargetOperationIntent',
  '2': [
    {'1': 'intent_id', '3': 1, '4': 1, '5': 9, '10': 'intentId'},
    {'1': 'created_unix_ms', '3': 2, '4': 1, '5': 3, '10': 'createdUnixMs'},
    {
      '1': 'profile_display_name',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'profileDisplayName'
    },
    {
      '1': 'clear',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingTargetClearIntent',
      '9': 0,
      '10': 'clear'
    },
    {
      '1': 'verification',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetVerificationBegin',
      '9': 0,
      '10': 'verification'
    },
    {
      '1': 'temporary_route_apply',
      '3': 12,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingTemporaryTargetRouteApplyIntent',
      '9': 0,
      '10': 'temporaryRouteApply'
    },
    {
      '1': 'temporary_route_revoke',
      '3': 13,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingTemporaryTargetRouteRevokeIntent',
      '9': 0,
      '10': 'temporaryRouteRevoke'
    },
    {
      '1': 'persistent_repair_apply',
      '3': 14,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingPersistentRepairApplyIntent',
      '9': 0,
      '10': 'persistentRepairApply'
    },
    {
      '1': 'persistent_repair_revoke',
      '3': 15,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingPersistentRepairRevokeIntent',
      '9': 0,
      '10': 'persistentRepairRevoke'
    },
    {
      '1': 'persistent_repair_enabled',
      '3': 16,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingPersistentRepairEnabledIntent',
      '9': 0,
      '10': 'persistentRepairEnabled'
    },
    {
      '1': 'profile_repair_input_delete',
      '3': 17,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingProfileRepairInputDeleteIntent',
      '9': 0,
      '10': 'profileRepairInputDelete'
    },
    {
      '1': 'enhancement_cache_clear',
      '3': 18,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingEnhancementTargetCacheClearIntent',
      '9': 0,
      '10': 'enhancementCacheClear'
    },
    {
      '1': 'enhancement_cache_restore',
      '3': 19,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingEnhancementTargetCacheRestoreIntent',
      '9': 0,
      '10': 'enhancementCacheRestore'
    },
    {
      '1': 'enhancement_grant_confirm',
      '3': 20,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingEnhancementGrantConfirmIntent',
      '9': 0,
      '10': 'enhancementGrantConfirm'
    },
    {
      '1': 'enhancement_grant_revoke',
      '3': 21,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingEnhancementGrantRevokeIntent',
      '9': 0,
      '10': 'enhancementGrantRevoke'
    },
    {
      '1': 'target_transfer_control',
      '3': 22,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PendingTargetTransferControlIntent',
      '9': 0,
      '10': 'targetTransferControl'
    },
  ],
  '8': [
    {'1': 'command'},
  ],
};

/// Descriptor for `TargetOperationIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List targetOperationIntentDescriptor = $convert.base64Decode(
    'ChVUYXJnZXRPcGVyYXRpb25JbnRlbnQSGwoJaW50ZW50X2lkGAEgASgJUghpbnRlbnRJZBImCg'
    '9jcmVhdGVkX3VuaXhfbXMYAiABKANSDWNyZWF0ZWRVbml4TXMSMAoUcHJvZmlsZV9kaXNwbGF5'
    'X25hbWUYAyABKAlSEnByb2ZpbGVEaXNwbGF5TmFtZRI9CgVjbGVhchgKIAEoCzIlLm5ldHBpbG'
    '90LnYxLlBlbmRpbmdUYXJnZXRDbGVhckludGVudEgAUgVjbGVhchJRCgx2ZXJpZmljYXRpb24Y'
    'CyABKAsyKy5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0VmVyaWZpY2F0aW9uQmVnaW5IAFIMdm'
    'VyaWZpY2F0aW9uEmkKFXRlbXBvcmFyeV9yb3V0ZV9hcHBseRgMIAEoCzIzLm5ldHBpbG90LnYx'
    'LlBlbmRpbmdUZW1wb3JhcnlUYXJnZXRSb3V0ZUFwcGx5SW50ZW50SABSE3RlbXBvcmFyeVJvdX'
    'RlQXBwbHkSbAoWdGVtcG9yYXJ5X3JvdXRlX3Jldm9rZRgNIAEoCzI0Lm5ldHBpbG90LnYxLlBl'
    'bmRpbmdUZW1wb3JhcnlUYXJnZXRSb3V0ZVJldm9rZUludGVudEgAUhR0ZW1wb3JhcnlSb3V0ZV'
    'Jldm9rZRJpChdwZXJzaXN0ZW50X3JlcGFpcl9hcHBseRgOIAEoCzIvLm5ldHBpbG90LnYxLlBl'
    'bmRpbmdQZXJzaXN0ZW50UmVwYWlyQXBwbHlJbnRlbnRIAFIVcGVyc2lzdGVudFJlcGFpckFwcG'
    'x5EmwKGHBlcnNpc3RlbnRfcmVwYWlyX3Jldm9rZRgPIAEoCzIwLm5ldHBpbG90LnYxLlBlbmRp'
    'bmdQZXJzaXN0ZW50UmVwYWlyUmV2b2tlSW50ZW50SABSFnBlcnNpc3RlbnRSZXBhaXJSZXZva2'
    'USbwoZcGVyc2lzdGVudF9yZXBhaXJfZW5hYmxlZBgQIAEoCzIxLm5ldHBpbG90LnYxLlBlbmRp'
    'bmdQZXJzaXN0ZW50UmVwYWlyRW5hYmxlZEludGVudEgAUhdwZXJzaXN0ZW50UmVwYWlyRW5hYm'
    'xlZBJzChtwcm9maWxlX3JlcGFpcl9pbnB1dF9kZWxldGUYESABKAsyMi5uZXRwaWxvdC52MS5Q'
    'ZW5kaW5nUHJvZmlsZVJlcGFpcklucHV0RGVsZXRlSW50ZW50SABSGHByb2ZpbGVSZXBhaXJJbn'
    'B1dERlbGV0ZRJvChdlbmhhbmNlbWVudF9jYWNoZV9jbGVhchgSIAEoCzI1Lm5ldHBpbG90LnYx'
    'LlBlbmRpbmdFbmhhbmNlbWVudFRhcmdldENhY2hlQ2xlYXJJbnRlbnRIAFIVZW5oYW5jZW1lbn'
    'RDYWNoZUNsZWFyEnUKGWVuaGFuY2VtZW50X2NhY2hlX3Jlc3RvcmUYEyABKAsyNy5uZXRwaWxv'
    'dC52MS5QZW5kaW5nRW5oYW5jZW1lbnRUYXJnZXRDYWNoZVJlc3RvcmVJbnRlbnRIAFIXZW5oYW'
    '5jZW1lbnRDYWNoZVJlc3RvcmUSbwoZZW5oYW5jZW1lbnRfZ3JhbnRfY29uZmlybRgUIAEoCzIx'
    'Lm5ldHBpbG90LnYxLlBlbmRpbmdFbmhhbmNlbWVudEdyYW50Q29uZmlybUludGVudEgAUhdlbm'
    'hhbmNlbWVudEdyYW50Q29uZmlybRJsChhlbmhhbmNlbWVudF9ncmFudF9yZXZva2UYFSABKAsy'
    'MC5uZXRwaWxvdC52MS5QZW5kaW5nRW5oYW5jZW1lbnRHcmFudFJldm9rZUludGVudEgAUhZlbm'
    'hhbmNlbWVudEdyYW50UmV2b2tlEmkKF3RhcmdldF90cmFuc2Zlcl9jb250cm9sGBYgASgLMi8u'
    'bmV0cGlsb3QudjEuUGVuZGluZ1RhcmdldFRyYW5zZmVyQ29udHJvbEludGVudEgAUhV0YXJnZX'
    'RUcmFuc2ZlckNvbnRyb2xCCQoHY29tbWFuZA==');

@$core.Deprecated('Use targetOperationIntentSnapshotDescriptor instead')
const TargetOperationIntentSnapshot$json = {
  '1': 'TargetOperationIntentSnapshot',
  '2': [
    {'1': 'revision', '3': 1, '4': 1, '5': 9, '10': 'revision'},
    {
      '1': 'intent',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TargetOperationIntent',
      '10': 'intent'
    },
  ],
};

/// Descriptor for `TargetOperationIntentSnapshot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List targetOperationIntentSnapshotDescriptor =
    $convert.base64Decode(
        'Ch1UYXJnZXRPcGVyYXRpb25JbnRlbnRTbmFwc2hvdBIaCghyZXZpc2lvbhgBIAEoCVIIcmV2aX'
        'Npb24SOgoGaW50ZW50GAIgASgLMiIubmV0cGlsb3QudjEuVGFyZ2V0T3BlcmF0aW9uSW50ZW50'
        'UgZpbnRlbnQ=');

@$core.Deprecated('Use createTargetOperationIntentDescriptor instead')
const CreateTargetOperationIntent$json = {
  '1': 'CreateTargetOperationIntent',
  '2': [
    {
      '1': 'expected_revision',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'expectedRevision'
    },
    {
      '1': 'intent',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TargetOperationIntent',
      '10': 'intent'
    },
  ],
};

/// Descriptor for `CreateTargetOperationIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List createTargetOperationIntentDescriptor =
    $convert.base64Decode(
        'ChtDcmVhdGVUYXJnZXRPcGVyYXRpb25JbnRlbnQSKwoRZXhwZWN0ZWRfcmV2aXNpb24YASABKA'
        'lSEGV4cGVjdGVkUmV2aXNpb24SOgoGaW50ZW50GAIgASgLMiIubmV0cGlsb3QudjEuVGFyZ2V0'
        'T3BlcmF0aW9uSW50ZW50UgZpbnRlbnQ=');

@$core.Deprecated('Use deleteTargetOperationIntentDescriptor instead')
const DeleteTargetOperationIntent$json = {
  '1': 'DeleteTargetOperationIntent',
  '2': [
    {
      '1': 'expected_revision',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'expectedRevision'
    },
    {
      '1': 'expected_intent_id',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedIntentId'
    },
    {
      '1': 'expected_intent_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'expectedIntentSha256'
    },
  ],
};

/// Descriptor for `DeleteTargetOperationIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List deleteTargetOperationIntentDescriptor = $convert.base64Decode(
    'ChtEZWxldGVUYXJnZXRPcGVyYXRpb25JbnRlbnQSKwoRZXhwZWN0ZWRfcmV2aXNpb24YASABKA'
    'lSEGV4cGVjdGVkUmV2aXNpb24SLAoSZXhwZWN0ZWRfaW50ZW50X2lkGAIgASgJUhBleHBlY3Rl'
    'ZEludGVudElkEjQKFmV4cGVjdGVkX2ludGVudF9zaGEyNTYYAyABKAlSFGV4cGVjdGVkSW50ZW'
    '50U2hhMjU2');

@$core.Deprecated('Use targetOperationIntentRequestDescriptor instead')
const TargetOperationIntentRequest$json = {
  '1': 'TargetOperationIntentRequest',
  '2': [
    {'1': 'read', '3': 1, '4': 1, '5': 8, '9': 0, '10': 'read'},
    {
      '1': 'create',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.CreateTargetOperationIntent',
      '9': 0,
      '10': 'create'
    },
    {
      '1': 'delete',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DeleteTargetOperationIntent',
      '9': 0,
      '10': 'delete'
    },
  ],
  '8': [
    {'1': 'action'},
  ],
};

/// Descriptor for `TargetOperationIntentRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List targetOperationIntentRequestDescriptor = $convert.base64Decode(
    'ChxUYXJnZXRPcGVyYXRpb25JbnRlbnRSZXF1ZXN0EhQKBHJlYWQYASABKAhIAFIEcmVhZBJCCg'
    'ZjcmVhdGUYAiABKAsyKC5uZXRwaWxvdC52MS5DcmVhdGVUYXJnZXRPcGVyYXRpb25JbnRlbnRI'
    'AFIGY3JlYXRlEkIKBmRlbGV0ZRgDIAEoCzIoLm5ldHBpbG90LnYxLkRlbGV0ZVRhcmdldE9wZX'
    'JhdGlvbkludGVudEgAUgZkZWxldGVCCAoGYWN0aW9u');

@$core.Deprecated('Use targetOperationIntentResponseDescriptor instead')
const TargetOperationIntentResponse$json = {
  '1': 'TargetOperationIntentResponse',
  '2': [
    {
      '1': 'snapshot',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TargetOperationIntentSnapshot',
      '10': 'snapshot'
    },
  ],
};

/// Descriptor for `TargetOperationIntentResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List targetOperationIntentResponseDescriptor =
    $convert.base64Decode(
        'Ch1UYXJnZXRPcGVyYXRpb25JbnRlbnRSZXNwb25zZRJGCghzbmFwc2hvdBgBIAEoCzIqLm5ldH'
        'BpbG90LnYxLlRhcmdldE9wZXJhdGlvbkludGVudFNuYXBzaG90UghzbmFwc2hvdA==');

@$core.Deprecated('Use targetOperationIntentDiskRecordDescriptor instead')
const TargetOperationIntentDiskRecord$json = {
  '1': 'TargetOperationIntentDiskRecord',
  '2': [
    {'1': 'schema_version', '3': 1, '4': 1, '5': 13, '10': 'schemaVersion'},
    {
      '1': 'snapshot',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TargetOperationIntentSnapshot',
      '10': 'snapshot'
    },
    {
      '1': 'previous_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'previousRevision'
    },
    {'1': 'deleted_intent_id', '3': 4, '4': 1, '5': 9, '10': 'deletedIntentId'},
    {
      '1': 'deleted_intent_sha256',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'deletedIntentSha256'
    },
  ],
};

/// Descriptor for `TargetOperationIntentDiskRecord`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List targetOperationIntentDiskRecordDescriptor = $convert.base64Decode(
    'Ch9UYXJnZXRPcGVyYXRpb25JbnRlbnREaXNrUmVjb3JkEiUKDnNjaGVtYV92ZXJzaW9uGAEgAS'
    'gNUg1zY2hlbWFWZXJzaW9uEkYKCHNuYXBzaG90GAIgASgLMioubmV0cGlsb3QudjEuVGFyZ2V0'
    'T3BlcmF0aW9uSW50ZW50U25hcHNob3RSCHNuYXBzaG90EisKEXByZXZpb3VzX3JldmlzaW9uGA'
    'MgASgJUhBwcmV2aW91c1JldmlzaW9uEioKEWRlbGV0ZWRfaW50ZW50X2lkGAQgASgJUg9kZWxl'
    'dGVkSW50ZW50SWQSMgoVZGVsZXRlZF9pbnRlbnRfc2hhMjU2GAUgASgJUhNkZWxldGVkSW50ZW'
    '50U2hhMjU2');

@$core.Deprecated('Use enhancementGrantPermissionIntentDescriptor instead')
const EnhancementGrantPermissionIntent$json = {
  '1': 'EnhancementGrantPermissionIntent',
  '2': [
    {
      '1': 'within_original_group',
      '3': 1,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'withinOriginalGroup',
      '17': true
    },
    {'1': 'other_group_names', '3': 2, '4': 3, '5': 9, '10': 'otherGroupNames'},
    {
      '1': 'direct_to_proxy',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'directToProxy',
      '17': true
    },
    {
      '1': 'proxy_to_direct',
      '3': 4,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'proxyToDirect',
      '17': true
    },
    {
      '1': 'active_probe',
      '3': 5,
      '4': 1,
      '5': 8,
      '9': 3,
      '10': 'activeProbe',
      '17': true
    },
    {'1': 'hedge', '3': 6, '4': 1, '5': 8, '9': 4, '10': 'hedge', '17': true},
    {
      '1': 'background_handshake',
      '3': 7,
      '4': 1,
      '5': 8,
      '10': 'backgroundHandshake'
    },
  ],
  '8': [
    {'1': '_within_original_group'},
    {'1': '_direct_to_proxy'},
    {'1': '_proxy_to_direct'},
    {'1': '_active_probe'},
    {'1': '_hedge'},
  ],
};

/// Descriptor for `EnhancementGrantPermissionIntent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantPermissionIntentDescriptor = $convert.base64Decode(
    'CiBFbmhhbmNlbWVudEdyYW50UGVybWlzc2lvbkludGVudBI3ChV3aXRoaW5fb3JpZ2luYWxfZ3'
    'JvdXAYASABKAhIAFITd2l0aGluT3JpZ2luYWxHcm91cIgBARIqChFvdGhlcl9ncm91cF9uYW1l'
    'cxgCIAMoCVIPb3RoZXJHcm91cE5hbWVzEisKD2RpcmVjdF90b19wcm94eRgDIAEoCEgBUg1kaX'
    'JlY3RUb1Byb3h5iAEBEisKD3Byb3h5X3RvX2RpcmVjdBgEIAEoCEgCUg1wcm94eVRvRGlyZWN0'
    'iAEBEiYKDGFjdGl2ZV9wcm9iZRgFIAEoCEgDUgthY3RpdmVQcm9iZYgBARIZCgVoZWRnZRgGIA'
    'EoCEgEUgVoZWRnZYgBARIxChRiYWNrZ3JvdW5kX2hhbmRzaGFrZRgHIAEoCFITYmFja2dyb3Vu'
    'ZEhhbmRzaGFrZUIYChZfd2l0aGluX29yaWdpbmFsX2dyb3VwQhIKEF9kaXJlY3RfdG9fcHJveH'
    'lCEgoQX3Byb3h5X3RvX2RpcmVjdEIPCg1fYWN0aXZlX3Byb2JlQggKBl9oZWRnZQ==');

@$core.Deprecated('Use enhancementGrantGroupBindingDescriptor instead')
const EnhancementGrantGroupBinding$json = {
  '1': 'EnhancementGrantGroupBinding',
  '2': [
    {'1': 'name', '3': 1, '4': 1, '5': 9, '10': 'name'},
    {'1': 'semantic_sha256', '3': 2, '4': 1, '5': 9, '10': 'semanticSha256'},
    {'1': 'member_set_sha256', '3': 3, '4': 1, '5': 9, '10': 'memberSetSha256'},
  ],
};

/// Descriptor for `EnhancementGrantGroupBinding`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantGroupBindingDescriptor =
    $convert.base64Decode(
        'ChxFbmhhbmNlbWVudEdyYW50R3JvdXBCaW5kaW5nEhIKBG5hbWUYASABKAlSBG5hbWUSJwoPc2'
        'VtYW50aWNfc2hhMjU2GAIgASgJUg5zZW1hbnRpY1NoYTI1NhIqChFtZW1iZXJfc2V0X3NoYTI1'
        'NhgDIAEoCVIPbWVtYmVyU2V0U2hhMjU2');

@$core.Deprecated('Use enhancementGrantRuleBindingDescriptor instead')
const EnhancementGrantRuleBinding$json = {
  '1': 'EnhancementGrantRuleBinding',
  '2': [
    {'1': 'rule_space', '3': 1, '4': 1, '5': 9, '10': 'ruleSpace'},
    {'1': 'binding_ordinal', '3': 2, '4': 1, '5': 13, '10': 'bindingOrdinal'},
    {'1': 'rule_fingerprint', '3': 3, '4': 1, '5': 9, '10': 'ruleFingerprint'},
    {'1': 'kind', '3': 4, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'value', '3': 5, '4': 1, '5': 9, '10': 'value'},
    {
      '1': 'original_adapter_type',
      '3': 6,
      '4': 1,
      '5': 9,
      '10': 'originalAdapterType'
    },
    {'1': 'original_adapter', '3': 7, '4': 1, '5': 9, '10': 'originalAdapter'},
    {
      '1': 'original_adapter_sha256',
      '3': 8,
      '4': 1,
      '5': 9,
      '10': 'originalAdapterSha256'
    },
    {
      '1': 'original_group',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantGroupBinding',
      '10': 'originalGroup'
    },
    {
      '1': 'rule_provider_semantic_sha256',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'ruleProviderSemanticSha256'
    },
  ],
};

/// Descriptor for `EnhancementGrantRuleBinding`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantRuleBindingDescriptor = $convert.base64Decode(
    'ChtFbmhhbmNlbWVudEdyYW50UnVsZUJpbmRpbmcSHQoKcnVsZV9zcGFjZRgBIAEoCVIJcnVsZV'
    'NwYWNlEicKD2JpbmRpbmdfb3JkaW5hbBgCIAEoDVIOYmluZGluZ09yZGluYWwSKQoQcnVsZV9m'
    'aW5nZXJwcmludBgDIAEoCVIPcnVsZUZpbmdlcnByaW50EhIKBGtpbmQYBCABKAlSBGtpbmQSFA'
    'oFdmFsdWUYBSABKAlSBXZhbHVlEjIKFW9yaWdpbmFsX2FkYXB0ZXJfdHlwZRgGIAEoCVITb3Jp'
    'Z2luYWxBZGFwdGVyVHlwZRIpChBvcmlnaW5hbF9hZGFwdGVyGAcgASgJUg9vcmlnaW5hbEFkYX'
    'B0ZXISNgoXb3JpZ2luYWxfYWRhcHRlcl9zaGEyNTYYCCABKAlSFW9yaWdpbmFsQWRhcHRlclNo'
    'YTI1NhJQCg5vcmlnaW5hbF9ncm91cBgJIAEoCzIpLm5ldHBpbG90LnYxLkVuaGFuY2VtZW50R3'
    'JhbnRHcm91cEJpbmRpbmdSDW9yaWdpbmFsR3JvdXASQQodcnVsZV9wcm92aWRlcl9zZW1hbnRp'
    'Y19zaGEyNTYYCiABKAlSGnJ1bGVQcm92aWRlclNlbWFudGljU2hhMjU2');

@$core.Deprecated('Use enhancementGrantTargetBindingDescriptor instead')
const EnhancementGrantTargetBinding$json = {
  '1': 'EnhancementGrantTargetBinding',
  '2': [
    {'1': 'kind', '3': 1, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'value', '3': 2, '4': 1, '5': 9, '10': 'value'},
    {'1': 'port', '3': 3, '4': 1, '5': 13, '10': 'port'},
    {'1': 'protocol', '3': 4, '4': 1, '5': 9, '10': 'protocol'},
    {'1': 'family', '3': 5, '4': 1, '5': 9, '10': 'family'},
    {
      '1': 'rule',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantRuleBinding',
      '10': 'rule'
    },
  ],
};

/// Descriptor for `EnhancementGrantTargetBinding`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantTargetBindingDescriptor = $convert.base64Decode(
    'Ch1FbmhhbmNlbWVudEdyYW50VGFyZ2V0QmluZGluZxISCgRraW5kGAEgASgJUgRraW5kEhQKBX'
    'ZhbHVlGAIgASgJUgV2YWx1ZRISCgRwb3J0GAMgASgNUgRwb3J0EhoKCHByb3RvY29sGAQgASgJ'
    'Ughwcm90b2NvbBIWCgZmYW1pbHkYBSABKAlSBmZhbWlseRI8CgRydWxlGAYgASgLMigubmV0cG'
    'lsb3QudjEuRW5oYW5jZW1lbnRHcmFudFJ1bGVCaW5kaW5nUgRydWxl');

@$core.Deprecated('Use enhancementGrantScopeDescriptor instead')
const EnhancementGrantScope$json = {
  '1': 'EnhancementGrantScope',
  '2': [
    {
      '1': 'group',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantGroupBinding',
      '9': 0,
      '10': 'group'
    },
    {
      '1': 'rule',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantRuleBinding',
      '9': 0,
      '10': 'rule'
    },
    {
      '1': 'target',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantTargetBinding',
      '9': 0,
      '10': 'target'
    },
  ],
  '8': [
    {'1': 'scope'},
  ],
};

/// Descriptor for `EnhancementGrantScope`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantScopeDescriptor = $convert.base64Decode(
    'ChVFbmhhbmNlbWVudEdyYW50U2NvcGUSQQoFZ3JvdXAYASABKAsyKS5uZXRwaWxvdC52MS5Fbm'
    'hhbmNlbWVudEdyYW50R3JvdXBCaW5kaW5nSABSBWdyb3VwEj4KBHJ1bGUYAiABKAsyKC5uZXRw'
    'aWxvdC52MS5FbmhhbmNlbWVudEdyYW50UnVsZUJpbmRpbmdIAFIEcnVsZRJECgZ0YXJnZXQYAy'
    'ABKAsyKi5uZXRwaWxvdC52MS5FbmhhbmNlbWVudEdyYW50VGFyZ2V0QmluZGluZ0gAUgZ0YXJn'
    'ZXRCBwoFc2NvcGU=');

@$core.Deprecated('Use enhancementGrantPermissionsDescriptor instead')
const EnhancementGrantPermissions$json = {
  '1': 'EnhancementGrantPermissions',
  '2': [
    {
      '1': 'within_original_group',
      '3': 1,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'withinOriginalGroup',
      '17': true
    },
    {
      '1': 'other_groups',
      '3': 2,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantGroupBinding',
      '10': 'otherGroups'
    },
    {
      '1': 'direct_to_proxy',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'directToProxy',
      '17': true
    },
    {
      '1': 'proxy_to_direct',
      '3': 4,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'proxyToDirect',
      '17': true
    },
    {
      '1': 'active_probe',
      '3': 5,
      '4': 1,
      '5': 8,
      '9': 3,
      '10': 'activeProbe',
      '17': true
    },
    {'1': 'hedge', '3': 6, '4': 1, '5': 8, '9': 4, '10': 'hedge', '17': true},
    {
      '1': 'background_handshake',
      '3': 7,
      '4': 1,
      '5': 8,
      '10': 'backgroundHandshake'
    },
  ],
  '8': [
    {'1': '_within_original_group'},
    {'1': '_direct_to_proxy'},
    {'1': '_proxy_to_direct'},
    {'1': '_active_probe'},
    {'1': '_hedge'},
  ],
};

/// Descriptor for `EnhancementGrantPermissions`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantPermissionsDescriptor = $convert.base64Decode(
    'ChtFbmhhbmNlbWVudEdyYW50UGVybWlzc2lvbnMSNwoVd2l0aGluX29yaWdpbmFsX2dyb3VwGA'
    'EgASgISABSE3dpdGhpbk9yaWdpbmFsR3JvdXCIAQESTAoMb3RoZXJfZ3JvdXBzGAIgAygLMiku'
    'bmV0cGlsb3QudjEuRW5oYW5jZW1lbnRHcmFudEdyb3VwQmluZGluZ1ILb3RoZXJHcm91cHMSKw'
    'oPZGlyZWN0X3RvX3Byb3h5GAMgASgISAFSDWRpcmVjdFRvUHJveHmIAQESKwoPcHJveHlfdG9f'
    'ZGlyZWN0GAQgASgISAJSDXByb3h5VG9EaXJlY3SIAQESJgoMYWN0aXZlX3Byb2JlGAUgASgISA'
    'NSC2FjdGl2ZVByb2JliAEBEhkKBWhlZGdlGAYgASgISARSBWhlZGdliAEBEjEKFGJhY2tncm91'
    'bmRfaGFuZHNoYWtlGAcgASgIUhNiYWNrZ3JvdW5kSGFuZHNoYWtlQhgKFl93aXRoaW5fb3JpZ2'
    'luYWxfZ3JvdXBCEgoQX2RpcmVjdF90b19wcm94eUISChBfcHJveHlfdG9fZGlyZWN0Qg8KDV9h'
    'Y3RpdmVfcHJvYmVCCAoGX2hlZGdl');

@$core.Deprecated('Use enhancementGrantGroupChoiceDescriptor instead')
const EnhancementGrantGroupChoice$json = {
  '1': 'EnhancementGrantGroupChoice',
  '2': [
    {'1': 'name', '3': 1, '4': 1, '5': 9, '10': 'name'},
    {'1': 'kind', '3': 2, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'strategy', '3': 3, '4': 1, '5': 9, '10': 'strategy'},
    {'1': 'selection_mode', '3': 4, '4': 1, '5': 9, '10': 'selectionMode'},
    {'1': 'raw_selected', '3': 5, '4': 1, '5': 9, '10': 'rawSelected'},
    {
      '1': 'effective_member_count',
      '3': 6,
      '4': 1,
      '5': 13,
      '10': 'effectiveMemberCount'
    },
  ],
};

/// Descriptor for `EnhancementGrantGroupChoice`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantGroupChoiceDescriptor = $convert.base64Decode(
    'ChtFbmhhbmNlbWVudEdyYW50R3JvdXBDaG9pY2USEgoEbmFtZRgBIAEoCVIEbmFtZRISCgRraW'
    '5kGAIgASgJUgRraW5kEhoKCHN0cmF0ZWd5GAMgASgJUghzdHJhdGVneRIlCg5zZWxlY3Rpb25f'
    'bW9kZRgEIAEoCVINc2VsZWN0aW9uTW9kZRIhCgxyYXdfc2VsZWN0ZWQYBSABKAlSC3Jhd1NlbG'
    'VjdGVkEjQKFmVmZmVjdGl2ZV9tZW1iZXJfY291bnQYBiABKA1SFGVmZmVjdGl2ZU1lbWJlckNv'
    'dW50');

@$core.Deprecated('Use enhancementGrantRuleChoiceDescriptor instead')
const EnhancementGrantRuleChoice$json = {
  '1': 'EnhancementGrantRuleChoice',
  '2': [
    {'1': 'binding_ordinal', '3': 1, '4': 1, '5': 13, '10': 'bindingOrdinal'},
    {'1': 'rule_space', '3': 2, '4': 1, '5': 9, '10': 'ruleSpace'},
    {'1': 'rule_index', '3': 3, '4': 1, '5': 13, '10': 'ruleIndex'},
    {'1': 'rule_fingerprint', '3': 4, '4': 1, '5': 9, '10': 'ruleFingerprint'},
    {'1': 'kind', '3': 5, '4': 1, '5': 9, '10': 'kind'},
    {'1': 'value', '3': 6, '4': 1, '5': 9, '10': 'value'},
    {'1': 'descriptor_known', '3': 7, '4': 1, '5': 8, '10': 'descriptorKnown'},
    {'1': 'original_adapter', '3': 8, '4': 1, '5': 9, '10': 'originalAdapter'},
    {'1': 'adapter_kind', '3': 9, '4': 1, '5': 9, '10': 'adapterKind'},
    {'1': 'adapter_is_group', '3': 10, '4': 1, '5': 8, '10': 'adapterIsGroup'},
    {'1': 'disposition', '3': 11, '4': 1, '5': 9, '10': 'disposition'},
    {'1': 'disabled', '3': 12, '4': 1, '5': 8, '10': 'disabled'},
  ],
};

/// Descriptor for `EnhancementGrantRuleChoice`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantRuleChoiceDescriptor = $convert.base64Decode(
    'ChpFbmhhbmNlbWVudEdyYW50UnVsZUNob2ljZRInCg9iaW5kaW5nX29yZGluYWwYASABKA1SDm'
    'JpbmRpbmdPcmRpbmFsEh0KCnJ1bGVfc3BhY2UYAiABKAlSCXJ1bGVTcGFjZRIdCgpydWxlX2lu'
    'ZGV4GAMgASgNUglydWxlSW5kZXgSKQoQcnVsZV9maW5nZXJwcmludBgEIAEoCVIPcnVsZUZpbm'
    'dlcnByaW50EhIKBGtpbmQYBSABKAlSBGtpbmQSFAoFdmFsdWUYBiABKAlSBXZhbHVlEikKEGRl'
    'c2NyaXB0b3Jfa25vd24YByABKAhSD2Rlc2NyaXB0b3JLbm93bhIpChBvcmlnaW5hbF9hZGFwdG'
    'VyGAggASgJUg9vcmlnaW5hbEFkYXB0ZXISIQoMYWRhcHRlcl9raW5kGAkgASgJUgthZGFwdGVy'
    'S2luZBIoChBhZGFwdGVyX2lzX2dyb3VwGAogASgIUg5hZGFwdGVySXNHcm91cBIgCgtkaXNwb3'
    'NpdGlvbhgLIAEoCVILZGlzcG9zaXRpb24SGgoIZGlzYWJsZWQYDCABKAhSCGRpc2FibGVk');

@$core.Deprecated('Use enhancementGrantTargetChoiceDescriptor instead')
const EnhancementGrantTargetChoice$json = {
  '1': 'EnhancementGrantTargetChoice',
  '2': [
    {'1': 'observation_ref', '3': 1, '4': 1, '5': 9, '10': 'observationRef'},
    {
      '1': 'target',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {
      '1': 'rule',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantRuleChoice',
      '10': 'rule'
    },
    {'1': 'issued_at_unix_ms', '3': 4, '4': 1, '5': 3, '10': 'issuedAtUnixMs'},
    {
      '1': 'valid_until_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
  ],
};

/// Descriptor for `EnhancementGrantTargetChoice`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantTargetChoiceDescriptor = $convert.base64Decode(
    'ChxFbmhhbmNlbWVudEdyYW50VGFyZ2V0Q2hvaWNlEicKD29ic2VydmF0aW9uX3JlZhgBIAEoCV'
    'IOb2JzZXJ2YXRpb25SZWYSOgoGdGFyZ2V0GAIgASgLMiIubmV0cGlsb3QudjEuUnVudGltZVRh'
    'cmdldElkZW50aXR5UgZ0YXJnZXQSOwoEcnVsZRgDIAEoCzInLm5ldHBpbG90LnYxLkVuaGFuY2'
    'VtZW50R3JhbnRSdWxlQ2hvaWNlUgRydWxlEikKEWlzc3VlZF9hdF91bml4X21zGAQgASgDUg5p'
    'c3N1ZWRBdFVuaXhNcxItChN2YWxpZF91bnRpbF91bml4X21zGAUgASgDUhB2YWxpZFVudGlsVW'
    '5peE1z');

@$core.Deprecated('Use readEnhancementGrantChoicesRequestDescriptor instead')
const ReadEnhancementGrantChoicesRequest$json = {
  '1': 'ReadEnhancementGrantChoicesRequest',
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
      '1': 'expected_configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {
      '1': 'expected_artifact_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedArtifactSha256'
    },
    {
      '1': 'expected_owner_epoch',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'expectedOwnerEpoch'
    },
    {
      '1': 'kind',
      '3': 6,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.EnhancementGrantChoiceKind',
      '10': 'kind'
    },
    {'1': 'offset', '3': 7, '4': 1, '5': 13, '10': 'offset'},
    {'1': 'limit', '3': 8, '4': 1, '5': 13, '10': 'limit'},
    {
      '1': 'target',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {
      '1': 'expected_choices_revision',
      '3': 10,
      '4': 1,
      '5': 9,
      '9': 0,
      '10': 'expectedChoicesRevision',
      '17': true
    },
  ],
  '8': [
    {'1': '_expected_choices_revision'},
  ],
};

/// Descriptor for `ReadEnhancementGrantChoicesRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readEnhancementGrantChoicesRequestDescriptor = $convert.base64Decode(
    'CiJSZWFkRW5oYW5jZW1lbnRHcmFudENob2ljZXNSZXF1ZXN0Eh0KCnByb2ZpbGVfaWQYASABKA'
    'lSCXByb2ZpbGVJZBJPChZleHBlY3RlZF9zdGF0ZV92ZXJzaW9uGAIgASgLMhkubmV0cGlsb3Qu'
    'djEuU3RhdGVWZXJzaW9uUhRleHBlY3RlZFN0YXRlVmVyc2lvbhJGCh9leHBlY3RlZF9jb25maW'
    'd1cmF0aW9uX3JldmlzaW9uGAMgASgJUh1leHBlY3RlZENvbmZpZ3VyYXRpb25SZXZpc2lvbhI4'
    'ChhleHBlY3RlZF9hcnRpZmFjdF9zaGEyNTYYBCABKAlSFmV4cGVjdGVkQXJ0aWZhY3RTaGEyNT'
    'YSMAoUZXhwZWN0ZWRfb3duZXJfZXBvY2gYBSABKAlSEmV4cGVjdGVkT3duZXJFcG9jaBI7CgRr'
    'aW5kGAYgASgOMicubmV0cGlsb3QudjEuRW5oYW5jZW1lbnRHcmFudENob2ljZUtpbmRSBGtpbm'
    'QSFgoGb2Zmc2V0GAcgASgNUgZvZmZzZXQSFAoFbGltaXQYCCABKA1SBWxpbWl0EjoKBnRhcmdl'
    'dBgJIAEoCzIiLm5ldHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRJZGVudGl0eVIGdGFyZ2V0Ej8KGW'
    'V4cGVjdGVkX2Nob2ljZXNfcmV2aXNpb24YCiABKAlIAFIXZXhwZWN0ZWRDaG9pY2VzUmV2aXNp'
    'b26IAQFCHAoaX2V4cGVjdGVkX2Nob2ljZXNfcmV2aXNpb24=');

@$core.Deprecated('Use readEnhancementGrantChoicesResponseDescriptor instead')
const ReadEnhancementGrantChoicesResponse$json = {
  '1': 'ReadEnhancementGrantChoicesResponse',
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
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'catalog_identity_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'catalogIdentitySha256'
    },
    {
      '1': 'kind',
      '3': 5,
      '4': 1,
      '5': 14,
      '6': '.netpilot.v1.EnhancementGrantChoiceKind',
      '10': 'kind'
    },
    {'1': 'total_choices', '3': 6, '4': 1, '5': 13, '10': 'totalChoices'},
    {'1': 'next_offset', '3': 7, '4': 1, '5': 13, '10': 'nextOffset'},
    {
      '1': 'groups',
      '3': 8,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantGroupChoice',
      '10': 'groups'
    },
    {
      '1': 'rules',
      '3': 9,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantRuleChoice',
      '10': 'rules'
    },
    {
      '1': 'target_review_supported',
      '3': 10,
      '4': 1,
      '5': 8,
      '10': 'targetReviewSupported'
    },
    {
      '1': 'targets',
      '3': 11,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantTargetChoice',
      '10': 'targets'
    },
    {'1': 'choices_revision', '3': 12, '4': 1, '5': 9, '10': 'choicesRevision'},
  ],
};

/// Descriptor for `ReadEnhancementGrantChoicesResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readEnhancementGrantChoicesResponseDescriptor = $convert.base64Decode(
    'CiNSZWFkRW5oYW5jZW1lbnRHcmFudENob2ljZXNSZXNwb25zZRIdCgpwcm9maWxlX2lkGAEgAS'
    'gJUglwcm9maWxlSWQSSwoUc291cmNlX3N0YXRlX3ZlcnNpb24YAiABKAsyGS5uZXRwaWxvdC52'
    'MS5TdGF0ZVZlcnNpb25SEnNvdXJjZVN0YXRlVmVyc2lvbhI1ChZjb25maWd1cmF0aW9uX3Jldm'
    'lzaW9uGAMgASgJUhVjb25maWd1cmF0aW9uUmV2aXNpb24SNgoXY2F0YWxvZ19pZGVudGl0eV9z'
    'aGEyNTYYBCABKAlSFWNhdGFsb2dJZGVudGl0eVNoYTI1NhI7CgRraW5kGAUgASgOMicubmV0cG'
    'lsb3QudjEuRW5oYW5jZW1lbnRHcmFudENob2ljZUtpbmRSBGtpbmQSIwoNdG90YWxfY2hvaWNl'
    'cxgGIAEoDVIMdG90YWxDaG9pY2VzEh8KC25leHRfb2Zmc2V0GAcgASgNUgpuZXh0T2Zmc2V0Ek'
    'AKBmdyb3VwcxgIIAMoCzIoLm5ldHBpbG90LnYxLkVuaGFuY2VtZW50R3JhbnRHcm91cENob2lj'
    'ZVIGZ3JvdXBzEj0KBXJ1bGVzGAkgAygLMicubmV0cGlsb3QudjEuRW5oYW5jZW1lbnRHcmFudF'
    'J1bGVDaG9pY2VSBXJ1bGVzEjYKF3RhcmdldF9yZXZpZXdfc3VwcG9ydGVkGAogASgIUhV0YXJn'
    'ZXRSZXZpZXdTdXBwb3J0ZWQSQwoHdGFyZ2V0cxgLIAMoCzIpLm5ldHBpbG90LnYxLkVuaGFuY2'
    'VtZW50R3JhbnRUYXJnZXRDaG9pY2VSB3RhcmdldHMSKQoQY2hvaWNlc19yZXZpc2lvbhgMIAEo'
    'CVIPY2hvaWNlc1JldmlzaW9u');

@$core.Deprecated('Use enhancementGrantGroupReferenceDescriptor instead')
const EnhancementGrantGroupReference$json = {
  '1': 'EnhancementGrantGroupReference',
  '2': [
    {'1': 'group_name', '3': 1, '4': 1, '5': 9, '10': 'groupName'},
  ],
};

/// Descriptor for `EnhancementGrantGroupReference`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantGroupReferenceDescriptor =
    $convert.base64Decode(
        'Ch5FbmhhbmNlbWVudEdyYW50R3JvdXBSZWZlcmVuY2USHQoKZ3JvdXBfbmFtZRgBIAEoCVIJZ3'
        'JvdXBOYW1l');

@$core.Deprecated('Use enhancementGrantRuleReferenceDescriptor instead')
const EnhancementGrantRuleReference$json = {
  '1': 'EnhancementGrantRuleReference',
  '2': [
    {
      '1': 'binding_ordinal',
      '3': 1,
      '4': 1,
      '5': 13,
      '9': 0,
      '10': 'bindingOrdinal',
      '17': true
    },
  ],
  '8': [
    {'1': '_binding_ordinal'},
  ],
};

/// Descriptor for `EnhancementGrantRuleReference`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantRuleReferenceDescriptor =
    $convert.base64Decode(
        'Ch1FbmhhbmNlbWVudEdyYW50UnVsZVJlZmVyZW5jZRIsCg9iaW5kaW5nX29yZGluYWwYASABKA'
        '1IAFIOYmluZGluZ09yZGluYWyIAQFCEgoQX2JpbmRpbmdfb3JkaW5hbA==');

@$core.Deprecated('Use enhancementGrantTargetReferenceDescriptor instead')
const EnhancementGrantTargetReference$json = {
  '1': 'EnhancementGrantTargetReference',
  '2': [
    {'1': 'observation_ref', '3': 1, '4': 1, '5': 9, '10': 'observationRef'},
    {
      '1': 'target',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
  ],
};

/// Descriptor for `EnhancementGrantTargetReference`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantTargetReferenceDescriptor =
    $convert.base64Decode(
        'Ch9FbmhhbmNlbWVudEdyYW50VGFyZ2V0UmVmZXJlbmNlEicKD29ic2VydmF0aW9uX3JlZhgBIA'
        'EoCVIOb2JzZXJ2YXRpb25SZWYSOgoGdGFyZ2V0GAIgASgLMiIubmV0cGlsb3QudjEuUnVudGlt'
        'ZVRhcmdldElkZW50aXR5UgZ0YXJnZXQ=');

@$core.Deprecated('Use previewEnhancementGrantRequestDescriptor instead')
const PreviewEnhancementGrantRequest$json = {
  '1': 'PreviewEnhancementGrantRequest',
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
      '1': 'expected_configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'expectedConfigurationRevision'
    },
    {
      '1': 'catalog_identity_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'catalogIdentitySha256'
    },
    {
      '1': 'permissions',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantPermissionIntent',
      '10': 'permissions'
    },
    {
      '1': 'group',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantGroupReference',
      '9': 0,
      '10': 'group'
    },
    {
      '1': 'rule',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantRuleReference',
      '9': 0,
      '10': 'rule'
    },
    {
      '1': 'target',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantTargetReference',
      '9': 0,
      '10': 'target'
    },
  ],
  '8': [
    {'1': 'scope'},
  ],
};

/// Descriptor for `PreviewEnhancementGrantRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewEnhancementGrantRequestDescriptor = $convert.base64Decode(
    'Ch5QcmV2aWV3RW5oYW5jZW1lbnRHcmFudFJlcXVlc3QSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcH'
    'JvZmlsZUlkEk8KFmV4cGVjdGVkX3N0YXRlX3ZlcnNpb24YAiABKAsyGS5uZXRwaWxvdC52MS5T'
    'dGF0ZVZlcnNpb25SFGV4cGVjdGVkU3RhdGVWZXJzaW9uEkYKH2V4cGVjdGVkX2NvbmZpZ3VyYX'
    'Rpb25fcmV2aXNpb24YAyABKAlSHWV4cGVjdGVkQ29uZmlndXJhdGlvblJldmlzaW9uEjYKF2Nh'
    'dGFsb2dfaWRlbnRpdHlfc2hhMjU2GAQgASgJUhVjYXRhbG9nSWRlbnRpdHlTaGEyNTYSTwoLcG'
    'VybWlzc2lvbnMYBSABKAsyLS5uZXRwaWxvdC52MS5FbmhhbmNlbWVudEdyYW50UGVybWlzc2lv'
    'bkludGVudFILcGVybWlzc2lvbnMSQwoFZ3JvdXAYBiABKAsyKy5uZXRwaWxvdC52MS5Fbmhhbm'
    'NlbWVudEdyYW50R3JvdXBSZWZlcmVuY2VIAFIFZ3JvdXASQAoEcnVsZRgHIAEoCzIqLm5ldHBp'
    'bG90LnYxLkVuaGFuY2VtZW50R3JhbnRSdWxlUmVmZXJlbmNlSABSBHJ1bGUSRgoGdGFyZ2V0GA'
    'ggASgLMiwubmV0cGlsb3QudjEuRW5oYW5jZW1lbnRHcmFudFRhcmdldFJlZmVyZW5jZUgAUgZ0'
    'YXJnZXRCBwoFc2NvcGU=');

@$core.Deprecated('Use enhancementGrantReviewDescriptor instead')
const EnhancementGrantReview$json = {
  '1': 'EnhancementGrantReview',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'review_id', '3': 2, '4': 1, '5': 9, '10': 'reviewId'},
    {'1': 'review_sha256', '3': 3, '4': 1, '5': 9, '10': 'reviewSha256'},
    {
      '1': 'configuration_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'collection_revision',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'collectionRevision'
    },
    {'1': 'slot_revision', '3': 6, '4': 1, '5': 9, '10': 'slotRevision'},
    {'1': 'scope_sha256', '3': 7, '4': 1, '5': 9, '10': 'scopeSha256'},
    {
      '1': 'valid_until_unix_ms',
      '3': 8,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {
      '1': 'scope',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantScope',
      '10': 'scope'
    },
    {
      '1': 'permissions',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantPermissions',
      '10': 'permissions'
    },
    {
      '1': 'original_group',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantGroupChoice',
      '10': 'originalGroup'
    },
    {
      '1': 'replaces_record_id',
      '3': 12,
      '4': 1,
      '5': 9,
      '10': 'replacesRecordId'
    },
    {
      '1': 'replaces_record_revision',
      '3': 13,
      '4': 1,
      '5': 4,
      '10': 'replacesRecordRevision'
    },
    {'1': 'replaces_state', '3': 14, '4': 1, '5': 9, '10': 'replacesState'},
  ],
};

/// Descriptor for `EnhancementGrantReview`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantReviewDescriptor = $convert.base64Decode(
    'ChZFbmhhbmNlbWVudEdyYW50UmV2aWV3Eh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2ZpbGVJZB'
    'IbCglyZXZpZXdfaWQYAiABKAlSCHJldmlld0lkEiMKDXJldmlld19zaGEyNTYYAyABKAlSDHJl'
    'dmlld1NoYTI1NhI1ChZjb25maWd1cmF0aW9uX3JldmlzaW9uGAQgASgJUhVjb25maWd1cmF0aW'
    '9uUmV2aXNpb24SLwoTY29sbGVjdGlvbl9yZXZpc2lvbhgFIAEoCVISY29sbGVjdGlvblJldmlz'
    'aW9uEiMKDXNsb3RfcmV2aXNpb24YBiABKAlSDHNsb3RSZXZpc2lvbhIhCgxzY29wZV9zaGEyNT'
    'YYByABKAlSC3Njb3BlU2hhMjU2Ei0KE3ZhbGlkX3VudGlsX3VuaXhfbXMYCCABKANSEHZhbGlk'
    'VW50aWxVbml4TXMSOAoFc2NvcGUYCSABKAsyIi5uZXRwaWxvdC52MS5FbmhhbmNlbWVudEdyYW'
    '50U2NvcGVSBXNjb3BlEkoKC3Blcm1pc3Npb25zGAogASgLMigubmV0cGlsb3QudjEuRW5oYW5j'
    'ZW1lbnRHcmFudFBlcm1pc3Npb25zUgtwZXJtaXNzaW9ucxJPCg5vcmlnaW5hbF9ncm91cBgLIA'
    'EoCzIoLm5ldHBpbG90LnYxLkVuaGFuY2VtZW50R3JhbnRHcm91cENob2ljZVINb3JpZ2luYWxH'
    'cm91cBIsChJyZXBsYWNlc19yZWNvcmRfaWQYDCABKAlSEHJlcGxhY2VzUmVjb3JkSWQSOAoYcm'
    'VwbGFjZXNfcmVjb3JkX3JldmlzaW9uGA0gASgEUhZyZXBsYWNlc1JlY29yZFJldmlzaW9uEiUK'
    'DnJlcGxhY2VzX3N0YXRlGA4gASgJUg1yZXBsYWNlc1N0YXRl');

@$core.Deprecated('Use previewEnhancementGrantResponseDescriptor instead')
const PreviewEnhancementGrantResponse$json = {
  '1': 'PreviewEnhancementGrantResponse',
  '2': [
    {
      '1': 'review',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantReview',
      '10': 'review'
    },
  ],
};

/// Descriptor for `PreviewEnhancementGrantResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List previewEnhancementGrantResponseDescriptor =
    $convert.base64Decode(
        'Ch9QcmV2aWV3RW5oYW5jZW1lbnRHcmFudFJlc3BvbnNlEjsKBnJldmlldxgBIAEoCzIjLm5ldH'
        'BpbG90LnYxLkVuaGFuY2VtZW50R3JhbnRSZXZpZXdSBnJldmlldw==');

@$core.Deprecated('Use confirmEnhancementGrantRequestDescriptor instead')
const ConfirmEnhancementGrantRequest$json = {
  '1': 'ConfirmEnhancementGrantRequest',
  '2': [
    {
      '1': 'expected_collection_revision',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'expectedCollectionRevision'
    },
    {
      '1': 'expected_slot_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedSlotRevision'
    },
    {'1': 'profile_id', '3': 3, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'review_id', '3': 4, '4': 1, '5': 9, '10': 'reviewId'},
    {'1': 'review_sha256', '3': 5, '4': 1, '5': 9, '10': 'reviewSha256'},
  ],
};

/// Descriptor for `ConfirmEnhancementGrantRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List confirmEnhancementGrantRequestDescriptor = $convert.base64Decode(
    'Ch5Db25maXJtRW5oYW5jZW1lbnRHcmFudFJlcXVlc3QSQAocZXhwZWN0ZWRfY29sbGVjdGlvbl'
    '9yZXZpc2lvbhgBIAEoCVIaZXhwZWN0ZWRDb2xsZWN0aW9uUmV2aXNpb24SNAoWZXhwZWN0ZWRf'
    'c2xvdF9yZXZpc2lvbhgCIAEoCVIUZXhwZWN0ZWRTbG90UmV2aXNpb24SHQoKcHJvZmlsZV9pZB'
    'gDIAEoCVIJcHJvZmlsZUlkEhsKCXJldmlld19pZBgEIAEoCVIIcmV2aWV3SWQSIwoNcmV2aWV3'
    'X3NoYTI1NhgFIAEoCVIMcmV2aWV3U2hhMjU2');

@$core.Deprecated('Use revokeEnhancementGrantRequestDescriptor instead')
const RevokeEnhancementGrantRequest$json = {
  '1': 'RevokeEnhancementGrantRequest',
  '2': [
    {
      '1': 'expected_collection_revision',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'expectedCollectionRevision'
    },
    {
      '1': 'expected_record_revision',
      '3': 2,
      '4': 1,
      '5': 4,
      '10': 'expectedRecordRevision'
    },
    {
      '1': 'expected_record_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'expectedRecordSha256'
    },
    {
      '1': 'expected_slot_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'expectedSlotRevision'
    },
    {'1': 'profile_id', '3': 5, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'record_id', '3': 6, '4': 1, '5': 9, '10': 'recordId'},
  ],
};

/// Descriptor for `RevokeEnhancementGrantRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List revokeEnhancementGrantRequestDescriptor = $convert.base64Decode(
    'Ch1SZXZva2VFbmhhbmNlbWVudEdyYW50UmVxdWVzdBJAChxleHBlY3RlZF9jb2xsZWN0aW9uX3'
    'JldmlzaW9uGAEgASgJUhpleHBlY3RlZENvbGxlY3Rpb25SZXZpc2lvbhI4ChhleHBlY3RlZF9y'
    'ZWNvcmRfcmV2aXNpb24YAiABKARSFmV4cGVjdGVkUmVjb3JkUmV2aXNpb24SNAoWZXhwZWN0ZW'
    'RfcmVjb3JkX3NoYTI1NhgDIAEoCVIUZXhwZWN0ZWRSZWNvcmRTaGEyNTYSNAoWZXhwZWN0ZWRf'
    'c2xvdF9yZXZpc2lvbhgEIAEoCVIUZXhwZWN0ZWRTbG90UmV2aXNpb24SHQoKcHJvZmlsZV9pZB'
    'gFIAEoCVIJcHJvZmlsZUlkEhsKCXJlY29yZF9pZBgGIAEoCVIIcmVjb3JkSWQ=');

@$core.Deprecated('Use enhancementGrantMutationResultDescriptor instead')
const EnhancementGrantMutationResult$json = {
  '1': 'EnhancementGrantMutationResult',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'revision', '3': 3, '4': 1, '5': 4, '10': 'revision'},
    {'1': 'record_sha256', '3': 4, '4': 1, '5': 9, '10': 'recordSha256'},
    {'1': 'slot_revision', '3': 5, '4': 1, '5': 9, '10': 'slotRevision'},
    {'1': 'collection_epoch', '3': 6, '4': 1, '5': 4, '10': 'collectionEpoch'},
    {'1': 'desired_state', '3': 7, '4': 1, '5': 9, '10': 'desiredState'},
  ],
};

/// Descriptor for `EnhancementGrantMutationResult`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantMutationResultDescriptor = $convert.base64Decode(
    'Ch5FbmhhbmNlbWVudEdyYW50TXV0YXRpb25SZXN1bHQSHQoKcHJvZmlsZV9pZBgBIAEoCVIJcH'
    'JvZmlsZUlkEhsKCXJlY29yZF9pZBgCIAEoCVIIcmVjb3JkSWQSGgoIcmV2aXNpb24YAyABKARS'
    'CHJldmlzaW9uEiMKDXJlY29yZF9zaGEyNTYYBCABKAlSDHJlY29yZFNoYTI1NhIjCg1zbG90X3'
    'JldmlzaW9uGAUgASgJUgxzbG90UmV2aXNpb24SKQoQY29sbGVjdGlvbl9lcG9jaBgGIAEoBFIP'
    'Y29sbGVjdGlvbkVwb2NoEiMKDWRlc2lyZWRfc3RhdGUYByABKAlSDGRlc2lyZWRTdGF0ZQ==');

@$core.Deprecated('Use enhancementGrantMutationResponseDescriptor instead')
const EnhancementGrantMutationResponse$json = {
  '1': 'EnhancementGrantMutationResponse',
  '2': [
    {
      '1': 'mutation',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
    {
      '1': 'result',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantMutationResult',
      '10': 'result'
    },
  ],
};

/// Descriptor for `EnhancementGrantMutationResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantMutationResponseDescriptor =
    $convert.base64Decode(
        'CiBFbmhhbmNlbWVudEdyYW50TXV0YXRpb25SZXNwb25zZRI4CghtdXRhdGlvbhgBIAEoCzIcLm'
        '5ldHBpbG90LnYxLk11dGF0aW9uUmVjZWlwdFIIbXV0YXRpb24SQwoGcmVzdWx0GAIgASgLMisu'
        'bmV0cGlsb3QudjEuRW5oYW5jZW1lbnRHcmFudE11dGF0aW9uUmVzdWx0UgZyZXN1bHQ=');

@$core.Deprecated('Use enhancementGrantSourceDescriptor instead')
const EnhancementGrantSource$json = {
  '1': 'EnhancementGrantSource',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'content_sha256', '3': 2, '4': 1, '5': 9, '10': 'contentSha256'},
    {
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
  ],
};

/// Descriptor for `EnhancementGrantSource`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantSourceDescriptor = $convert.base64Decode(
    'ChZFbmhhbmNlbWVudEdyYW50U291cmNlEh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2ZpbGVJZB'
    'IlCg5jb250ZW50X3NoYTI1NhgCIAEoCVINY29udGVudFNoYTI1NhI1ChZjb25maWd1cmF0aW9u'
    'X3JldmlzaW9uGAMgASgJUhVjb25maWd1cmF0aW9uUmV2aXNpb24=');

@$core.Deprecated('Use enhancementGrantRecordDescriptor instead')
const EnhancementGrantRecord$json = {
  '1': 'EnhancementGrantRecord',
  '2': [
    {'1': 'schema_version', '3': 1, '4': 1, '5': 13, '10': 'schemaVersion'},
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
    {'1': 'revision', '3': 3, '4': 1, '5': 4, '10': 'revision'},
    {'1': 'identity_sha256', '3': 4, '4': 1, '5': 9, '10': 'identitySha256'},
    {
      '1': 'source',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantSource',
      '10': 'source'
    },
    {
      '1': 'scope',
      '3': 6,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantScope',
      '10': 'scope'
    },
    {
      '1': 'permissions',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantPermissions',
      '10': 'permissions'
    },
    {'1': 'origin', '3': 8, '4': 1, '5': 9, '10': 'origin'},
    {'1': 'review_sha256', '3': 9, '4': 1, '5': 9, '10': 'reviewSha256'},
    {
      '1': 'created_at_unix_ms',
      '3': 10,
      '4': 1,
      '5': 3,
      '10': 'createdAtUnixMs'
    },
    {
      '1': 'expires_at_unix_ms',
      '3': 11,
      '4': 1,
      '5': 3,
      '10': 'expiresAtUnixMs'
    },
  ],
};

/// Descriptor for `EnhancementGrantRecord`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantRecordDescriptor = $convert.base64Decode(
    'ChZFbmhhbmNlbWVudEdyYW50UmVjb3JkEiUKDnNjaGVtYV92ZXJzaW9uGAEgASgNUg1zY2hlbW'
    'FWZXJzaW9uEhsKCXJlY29yZF9pZBgCIAEoCVIIcmVjb3JkSWQSGgoIcmV2aXNpb24YAyABKARS'
    'CHJldmlzaW9uEicKD2lkZW50aXR5X3NoYTI1NhgEIAEoCVIOaWRlbnRpdHlTaGEyNTYSOwoGc2'
    '91cmNlGAUgASgLMiMubmV0cGlsb3QudjEuRW5oYW5jZW1lbnRHcmFudFNvdXJjZVIGc291cmNl'
    'EjgKBXNjb3BlGAYgASgLMiIubmV0cGlsb3QudjEuRW5oYW5jZW1lbnRHcmFudFNjb3BlUgVzY2'
    '9wZRJKCgtwZXJtaXNzaW9ucxgHIAEoCzIoLm5ldHBpbG90LnYxLkVuaGFuY2VtZW50R3JhbnRQ'
    'ZXJtaXNzaW9uc1ILcGVybWlzc2lvbnMSFgoGb3JpZ2luGAggASgJUgZvcmlnaW4SIwoNcmV2aW'
    'V3X3NoYTI1NhgJIAEoCVIMcmV2aWV3U2hhMjU2EisKEmNyZWF0ZWRfYXRfdW5peF9tcxgKIAEo'
    'A1IPY3JlYXRlZEF0VW5peE1zEisKEmV4cGlyZXNfYXRfdW5peF9tcxgLIAEoA1IPZXhwaXJlc0'
    'F0VW5peE1z');

@$core.Deprecated('Use enhancementGrantSlotDescriptor instead')
const EnhancementGrantSlot$json = {
  '1': 'EnhancementGrantSlot',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'scope_sha256', '3': 2, '4': 1, '5': 9, '10': 'scopeSha256'},
    {'1': 'revision', '3': 3, '4': 1, '5': 4, '10': 'revision'},
    {'1': 'desired_state', '3': 4, '4': 1, '5': 9, '10': 'desiredState'},
    {'1': 'reason', '3': 5, '4': 1, '5': 9, '10': 'reason'},
    {
      '1': 'changed_at_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'changedAtUnixMs'
    },
    {
      '1': 'record',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantRecord',
      '10': 'record'
    },
    {'1': 'slot_revision', '3': 8, '4': 1, '5': 9, '10': 'slotRevision'},
  ],
};

/// Descriptor for `EnhancementGrantSlot`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List enhancementGrantSlotDescriptor = $convert.base64Decode(
    'ChRFbmhhbmNlbWVudEdyYW50U2xvdBIdCgpwcm9maWxlX2lkGAEgASgJUglwcm9maWxlSWQSIQ'
    'oMc2NvcGVfc2hhMjU2GAIgASgJUgtzY29wZVNoYTI1NhIaCghyZXZpc2lvbhgDIAEoBFIIcmV2'
    'aXNpb24SIwoNZGVzaXJlZF9zdGF0ZRgEIAEoCVIMZGVzaXJlZFN0YXRlEhYKBnJlYXNvbhgFIA'
    'EoCVIGcmVhc29uEisKEmNoYW5nZWRfYXRfdW5peF9tcxgGIAEoA1IPY2hhbmdlZEF0VW5peE1z'
    'EjsKBnJlY29yZBgHIAEoCzIjLm5ldHBpbG90LnYxLkVuaGFuY2VtZW50R3JhbnRSZWNvcmRSBn'
    'JlY29yZBIjCg1zbG90X3JldmlzaW9uGAggASgJUgxzbG90UmV2aXNpb24=');

@$core.Deprecated('Use readEnhancementGrantsRequestDescriptor instead')
const ReadEnhancementGrantsRequest$json = {
  '1': 'ReadEnhancementGrantsRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
  ],
};

/// Descriptor for `ReadEnhancementGrantsRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readEnhancementGrantsRequestDescriptor =
    $convert.base64Decode(
        'ChxSZWFkRW5oYW5jZW1lbnRHcmFudHNSZXF1ZXN0Eh0KCnByb2ZpbGVfaWQYASABKAlSCXByb2'
        'ZpbGVJZA==');

@$core.Deprecated('Use readEnhancementGrantsResponseDescriptor instead')
const ReadEnhancementGrantsResponse$json = {
  '1': 'ReadEnhancementGrantsResponse',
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
      '1': 'configuration_revision',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'collection_revision',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'collectionRevision'
    },
    {
      '1': 'slots',
      '3': 5,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantSlot',
      '10': 'slots'
    },
  ],
};

/// Descriptor for `ReadEnhancementGrantsResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readEnhancementGrantsResponseDescriptor = $convert.base64Decode(
    'Ch1SZWFkRW5oYW5jZW1lbnRHcmFudHNSZXNwb25zZRIdCgpwcm9maWxlX2lkGAEgASgJUglwcm'
    '9maWxlSWQSSwoUc291cmNlX3N0YXRlX3ZlcnNpb24YAiABKAsyGS5uZXRwaWxvdC52MS5TdGF0'
    'ZVZlcnNpb25SEnNvdXJjZVN0YXRlVmVyc2lvbhI1ChZjb25maWd1cmF0aW9uX3JldmlzaW9uGA'
    'MgASgJUhVjb25maWd1cmF0aW9uUmV2aXNpb24SLwoTY29sbGVjdGlvbl9yZXZpc2lvbhgEIAEo'
    'CVISY29sbGVjdGlvblJldmlzaW9uEjcKBXNsb3RzGAUgAygLMiEubmV0cGlsb3QudjEuRW5oYW'
    '5jZW1lbnRHcmFudFNsb3RSBXNsb3Rz');

@$core
    .Deprecated('Use runtimeEnhancementTargetCachePageFirstDescriptor instead')
const RuntimeEnhancementTargetCachePageFirst$json = {
  '1': 'RuntimeEnhancementTargetCachePageFirst',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'target',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {'1': 'page_size', '3': 3, '4': 1, '5': 13, '10': 'pageSize'},
    {
      '1': 'minimum_state_version',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.StateVersion',
      '10': 'minimumStateVersion'
    },
    {
      '1': 'address',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetAddressFilter',
      '10': 'address'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTargetCachePageFirst`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetCachePageFirstDescriptor =
    $convert.base64Decode(
        'CiZSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNoZVBhZ2VGaXJzdBIdCgpwcm9maWxlX2lkGA'
        'EgASgJUglwcm9maWxlSWQSOgoGdGFyZ2V0GAIgASgLMiIubmV0cGlsb3QudjEuUnVudGltZVRh'
        'cmdldElkZW50aXR5UgZ0YXJnZXQSGwoJcGFnZV9zaXplGAMgASgNUghwYWdlU2l6ZRJNChVtaW'
        '5pbXVtX3N0YXRlX3ZlcnNpb24YBCABKAsyGS5uZXRwaWxvdC52MS5TdGF0ZVZlcnNpb25SE21p'
        'bmltdW1TdGF0ZVZlcnNpb24SQQoHYWRkcmVzcxgFIAEoCzInLm5ldHBpbG90LnYxLlJ1bnRpbW'
        'VUYXJnZXRBZGRyZXNzRmlsdGVyUgdhZGRyZXNz');

@$core.Deprecated(
    'Use readRuntimeEnhancementTargetCacheRequestDescriptor instead')
const ReadRuntimeEnhancementTargetCacheRequest$json = {
  '1': 'ReadRuntimeEnhancementTargetCacheRequest',
  '2': [
    {
      '1': 'first',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCachePageFirst',
      '9': 0,
      '10': 'first'
    },
    {'1': 'page_token', '3': 8, '4': 1, '5': 9, '9': 0, '10': 'pageToken'},
  ],
  '8': [
    {'1': 'selector'},
  ],
  '9': [
    {'1': 1, '2': 7},
  ],
  '10': [
    'profile_id',
    'target',
    'offset',
    'limit',
    'expected_cache_revision',
    'expected_read_revision'
  ],
};

/// Descriptor for `ReadRuntimeEnhancementTargetCacheRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuntimeEnhancementTargetCacheRequestDescriptor =
    $convert.base64Decode(
        'CihSZWFkUnVudGltZUVuaGFuY2VtZW50VGFyZ2V0Q2FjaGVSZXF1ZXN0EksKBWZpcnN0GAcgAS'
        'gLMjMubmV0cGlsb3QudjEuUnVudGltZUVuaGFuY2VtZW50VGFyZ2V0Q2FjaGVQYWdlRmlyc3RI'
        'AFIFZmlyc3QSHwoKcGFnZV90b2tlbhgIIAEoCUgAUglwYWdlVG9rZW5CCgoIc2VsZWN0b3JKBA'
        'gBEAdSCnByb2ZpbGVfaWRSBnRhcmdldFIGb2Zmc2V0UgVsaW1pdFIXZXhwZWN0ZWRfY2FjaGVf'
        'cmV2aXNpb25SFmV4cGVjdGVkX3JlYWRfcmV2aXNpb24=');

@$core.Deprecated(
    'Use runtimeEnhancementTargetCachePathSummaryDescriptor instead')
const RuntimeEnhancementTargetCachePathSummary$json = {
  '1': 'RuntimeEnhancementTargetCachePathSummary',
  '2': [
    {
      '1': 'path',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetPath',
      '10': 'path'
    },
    {'1': 'level', '3': 2, '4': 1, '5': 9, '10': 'level'},
    {
      '1': 'summary',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetLayerSummary',
      '10': 'summary'
    },
    {
      '1': 'retained_event_count',
      '3': 4,
      '4': 1,
      '5': 13,
      '10': 'retainedEventCount'
    },
    {'1': 'identity_kind', '3': 5, '4': 1, '5': 9, '10': 'identityKind'},
    {
      '1': 'candidate_identity',
      '3': 6,
      '4': 1,
      '5': 9,
      '10': 'candidateIdentity'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTargetCachePathSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetCachePathSummaryDescriptor =
    $convert.base64Decode(
        'CihSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNoZVBhdGhTdW1tYXJ5EjIKBHBhdGgYASABKA'
        'syHi5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0UGF0aFIEcGF0aBIUCgVsZXZlbBgCIAEoCVIF'
        'bGV2ZWwSQAoHc3VtbWFyeRgDIAEoCzImLm5ldHBpbG90LnYxLlJ1bnRpbWVUYXJnZXRMYXllcl'
        'N1bW1hcnlSB3N1bW1hcnkSMAoUcmV0YWluZWRfZXZlbnRfY291bnQYBCABKA1SEnJldGFpbmVk'
        'RXZlbnRDb3VudBIjCg1pZGVudGl0eV9raW5kGAUgASgJUgxpZGVudGl0eUtpbmQSLQoSY2FuZG'
        'lkYXRlX2lkZW50aXR5GAYgASgJUhFjYW5kaWRhdGVJZGVudGl0eQ==');

@$core.Deprecated(
    'Use runtimeEnhancementTargetCachePublicationDescriptor instead')
const RuntimeEnhancementTargetCachePublication$json = {
  '1': 'RuntimeEnhancementTargetCachePublication',
  '2': [
    {'1': 'owner_epoch', '3': 1, '4': 1, '5': 9, '10': 'ownerEpoch'},
    {'1': 'artifact_sha256', '3': 2, '4': 1, '5': 9, '10': 'artifactSha256'},
    {'1': 'native_epoch', '3': 3, '4': 1, '5': 4, '10': 'nativeEpoch'},
    {'1': 'rule_revision', '3': 4, '4': 1, '5': 9, '10': 'ruleRevision'},
    {'1': 'proxy_revision', '3': 5, '4': 1, '5': 9, '10': 'proxyRevision'},
  ],
};

/// Descriptor for `RuntimeEnhancementTargetCachePublication`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetCachePublicationDescriptor =
    $convert.base64Decode(
        'CihSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNoZVB1YmxpY2F0aW9uEh8KC293bmVyX2Vwb2'
        'NoGAEgASgJUgpvd25lckVwb2NoEicKD2FydGlmYWN0X3NoYTI1NhgCIAEoCVIOYXJ0aWZhY3RT'
        'aGEyNTYSIQoMbmF0aXZlX2Vwb2NoGAMgASgEUgtuYXRpdmVFcG9jaBIjCg1ydWxlX3JldmlzaW'
        '9uGAQgASgJUgxydWxlUmV2aXNpb24SJQoOcHJveHlfcmV2aXNpb24YBSABKAlSDXByb3h5UmV2'
        'aXNpb24=');

@$core.Deprecated('Use runtimeEnhancementTargetCacheSourceDescriptor instead')
const RuntimeEnhancementTargetCacheSource$json = {
  '1': 'RuntimeEnhancementTargetCacheSource',
  '2': [
    {
      '1': 'configuration_revision',
      '3': 1,
      '4': 1,
      '5': 9,
      '10': 'configurationRevision'
    },
    {
      '1': 'catalog_identity_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'catalogIdentitySha256'
    },
    {'1': 'record_sha256', '3': 3, '4': 1, '5': 9, '10': 'recordSha256'},
    {'1': 'scope_sha256', '3': 4, '4': 1, '5': 9, '10': 'scopeSha256'},
    {'1': 'rule_space', '3': 5, '4': 1, '5': 9, '10': 'ruleSpace'},
    {'1': 'binding_ordinal', '3': 6, '4': 1, '5': 13, '10': 'bindingOrdinal'},
    {'1': 'rule_fingerprint', '3': 7, '4': 1, '5': 9, '10': 'ruleFingerprint'},
    {'1': 'original_adapter', '3': 8, '4': 1, '5': 9, '10': 'originalAdapter'},
    {
      '1': 'network_context_id',
      '3': 9,
      '4': 1,
      '5': 9,
      '10': 'networkContextId'
    },
    {'1': 'dns_context_id', '3': 10, '4': 1, '5': 9, '10': 'dnsContextId'},
    {
      '1': 'publication',
      '3': 11,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCachePublication',
      '10': 'publication'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTargetCacheSource`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetCacheSourceDescriptor = $convert.base64Decode(
    'CiNSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNoZVNvdXJjZRI1ChZjb25maWd1cmF0aW9uX3'
    'JldmlzaW9uGAEgASgJUhVjb25maWd1cmF0aW9uUmV2aXNpb24SNgoXY2F0YWxvZ19pZGVudGl0'
    'eV9zaGEyNTYYAiABKAlSFWNhdGFsb2dJZGVudGl0eVNoYTI1NhIjCg1yZWNvcmRfc2hhMjU2GA'
    'MgASgJUgxyZWNvcmRTaGEyNTYSIQoMc2NvcGVfc2hhMjU2GAQgASgJUgtzY29wZVNoYTI1NhId'
    'CgpydWxlX3NwYWNlGAUgASgJUglydWxlU3BhY2USJwoPYmluZGluZ19vcmRpbmFsGAYgASgNUg'
    '5iaW5kaW5nT3JkaW5hbBIpChBydWxlX2ZpbmdlcnByaW50GAcgASgJUg9ydWxlRmluZ2VycHJp'
    'bnQSKQoQb3JpZ2luYWxfYWRhcHRlchgIIAEoCVIPb3JpZ2luYWxBZGFwdGVyEiwKEm5ldHdvcm'
    'tfY29udGV4dF9pZBgJIAEoCVIQbmV0d29ya0NvbnRleHRJZBIkCg5kbnNfY29udGV4dF9pZBgK'
    'IAEoCVIMZG5zQ29udGV4dElkElcKC3B1YmxpY2F0aW9uGAsgASgLMjUubmV0cGlsb3QudjEuUn'
    'VudGltZUVuaGFuY2VtZW50VGFyZ2V0Q2FjaGVQdWJsaWNhdGlvblILcHVibGljYXRpb24=');

@$core.Deprecated(
    'Use runtimeEnhancementTargetTransferPathSummaryDescriptor instead')
const RuntimeEnhancementTargetTransferPathSummary$json = {
  '1': 'RuntimeEnhancementTargetTransferPathSummary',
  '2': [
    {'1': 'identity_kind', '3': 1, '4': 1, '5': 9, '10': 'identityKind'},
    {
      '1': 'candidate_identity',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'candidateIdentity'
    },
    {'1': 'direction', '3': 3, '4': 1, '5': 9, '10': 'direction'},
    {'1': 'sample_count', '3': 4, '4': 1, '5': 13, '10': 'sampleCount'},
    {
      '1': 'trial_sample_count',
      '3': 5,
      '4': 1,
      '5': 13,
      '10': 'trialSampleCount'
    },
    {
      '1': 'lower_bytes_per_second',
      '3': 6,
      '4': 1,
      '5': 4,
      '10': 'lowerBytesPerSecond'
    },
    {
      '1': 'upper_bytes_per_second',
      '3': 7,
      '4': 1,
      '5': 4,
      '10': 'upperBytesPerSecond'
    },
    {
      '1': 'first_observed_unix_ms',
      '3': 8,
      '4': 1,
      '5': 3,
      '10': 'firstObservedUnixMs'
    },
    {
      '1': 'last_observed_unix_ms',
      '3': 9,
      '4': 1,
      '5': 3,
      '10': 'lastObservedUnixMs'
    },
    {
      '1': 'min_sample_duration_ms',
      '3': 10,
      '4': 1,
      '5': 4,
      '10': 'minSampleDurationMs'
    },
    {
      '1': 'max_sample_duration_ms',
      '3': 11,
      '4': 1,
      '5': 4,
      '10': 'maxSampleDurationMs'
    },
    {
      '1': 'consistent_identity',
      '3': 12,
      '4': 1,
      '5': 8,
      '10': 'consistentIdentity'
    },
    {'1': 'adapter_chain', '3': 13, '4': 3, '5': 9, '10': 'adapterChain'},
    {
      '1': 'requested_address',
      '3': 14,
      '4': 1,
      '5': 9,
      '10': 'requestedAddress'
    },
    {
      '1': 'destination_is_fake_ip',
      '3': 15,
      '4': 1,
      '5': 8,
      '10': 'destinationIsFakeIp'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTargetTransferPathSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetTransferPathSummaryDescriptor = $convert.base64Decode(
    'CitSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRUcmFuc2ZlclBhdGhTdW1tYXJ5EiMKDWlkZW50aX'
    'R5X2tpbmQYASABKAlSDGlkZW50aXR5S2luZBItChJjYW5kaWRhdGVfaWRlbnRpdHkYAiABKAlS'
    'EWNhbmRpZGF0ZUlkZW50aXR5EhwKCWRpcmVjdGlvbhgDIAEoCVIJZGlyZWN0aW9uEiEKDHNhbX'
    'BsZV9jb3VudBgEIAEoDVILc2FtcGxlQ291bnQSLAoSdHJpYWxfc2FtcGxlX2NvdW50GAUgASgN'
    'UhB0cmlhbFNhbXBsZUNvdW50EjMKFmxvd2VyX2J5dGVzX3Blcl9zZWNvbmQYBiABKARSE2xvd2'
    'VyQnl0ZXNQZXJTZWNvbmQSMwoWdXBwZXJfYnl0ZXNfcGVyX3NlY29uZBgHIAEoBFITdXBwZXJC'
    'eXRlc1BlclNlY29uZBIzChZmaXJzdF9vYnNlcnZlZF91bml4X21zGAggASgDUhNmaXJzdE9ic2'
    'VydmVkVW5peE1zEjEKFWxhc3Rfb2JzZXJ2ZWRfdW5peF9tcxgJIAEoA1ISbGFzdE9ic2VydmVk'
    'VW5peE1zEjMKFm1pbl9zYW1wbGVfZHVyYXRpb25fbXMYCiABKARSE21pblNhbXBsZUR1cmF0aW'
    '9uTXMSMwoWbWF4X3NhbXBsZV9kdXJhdGlvbl9tcxgLIAEoBFITbWF4U2FtcGxlRHVyYXRpb25N'
    'cxIvChNjb25zaXN0ZW50X2lkZW50aXR5GAwgASgIUhJjb25zaXN0ZW50SWRlbnRpdHkSIwoNYW'
    'RhcHRlcl9jaGFpbhgNIAMoCVIMYWRhcHRlckNoYWluEisKEXJlcXVlc3RlZF9hZGRyZXNzGA4g'
    'ASgJUhByZXF1ZXN0ZWRBZGRyZXNzEjMKFmRlc3RpbmF0aW9uX2lzX2Zha2VfaXAYDyABKAhSE2'
    'Rlc3RpbmF0aW9uSXNGYWtlSXA=');

@$core.Deprecated(
    'Use runtimeEnhancementTargetTransferTrialSummaryDescriptor instead')
const RuntimeEnhancementTargetTransferTrialSummary$json = {
  '1': 'RuntimeEnhancementTargetTransferTrialSummary',
  '2': [
    {'1': 'identity_sha256', '3': 1, '4': 1, '5': 9, '10': 'identitySha256'},
    {
      '1': 'decision_trial_identity_sha256',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'decisionTrialIdentitySha256'
    },
    {
      '1': 'baseline_identity',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'baselineIdentity'
    },
    {
      '1': 'candidate_identity',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'candidateIdentity'
    },
    {'1': 'issued_at_unix_ms', '3': 5, '4': 1, '5': 3, '10': 'issuedAtUnixMs'},
    {
      '1': 'valid_until_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {
      '1': 'max_new_connections',
      '3': 7,
      '4': 1,
      '5': 13,
      '10': 'maxNewConnections'
    },
    {
      '1': 'max_concurrent_connections',
      '3': 8,
      '4': 1,
      '5': 13,
      '10': 'maxConcurrentConnections'
    },
    {'1': 'dial_timeout_ms', '3': 9, '4': 1, '5': 13, '10': 'dialTimeoutMs'},
  ],
};

/// Descriptor for `RuntimeEnhancementTargetTransferTrialSummary`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetTransferTrialSummaryDescriptor = $convert.base64Decode(
    'CixSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRUcmFuc2ZlclRyaWFsU3VtbWFyeRInCg9pZGVudG'
    'l0eV9zaGEyNTYYASABKAlSDmlkZW50aXR5U2hhMjU2EkMKHmRlY2lzaW9uX3RyaWFsX2lkZW50'
    'aXR5X3NoYTI1NhgCIAEoCVIbZGVjaXNpb25UcmlhbElkZW50aXR5U2hhMjU2EisKEWJhc2VsaW'
    '5lX2lkZW50aXR5GAMgASgJUhBiYXNlbGluZUlkZW50aXR5Ei0KEmNhbmRpZGF0ZV9pZGVudGl0'
    'eRgEIAEoCVIRY2FuZGlkYXRlSWRlbnRpdHkSKQoRaXNzdWVkX2F0X3VuaXhfbXMYBSABKANSDm'
    'lzc3VlZEF0VW5peE1zEi0KE3ZhbGlkX3VudGlsX3VuaXhfbXMYBiABKANSEHZhbGlkVW50aWxV'
    'bml4TXMSLgoTbWF4X25ld19jb25uZWN0aW9ucxgHIAEoDVIRbWF4TmV3Q29ubmVjdGlvbnMSPA'
    'oabWF4X2NvbmN1cnJlbnRfY29ubmVjdGlvbnMYCCABKA1SGG1heENvbmN1cnJlbnRDb25uZWN0'
    'aW9ucxImCg9kaWFsX3RpbWVvdXRfbXMYCSABKA1SDWRpYWxUaW1lb3V0TXM=');

@$core.Deprecated(
    'Use runtimeEnhancementTargetTransferWithdrawalDescriptor instead')
const RuntimeEnhancementTargetTransferWithdrawal$json = {
  '1': 'RuntimeEnhancementTargetTransferWithdrawal',
  '2': [
    {'1': 'reason_code', '3': 1, '4': 1, '5': 9, '10': 'reasonCode'},
    {'1': 'attempt_id', '3': 2, '4': 1, '5': 9, '10': 'attemptId'},
    {
      '1': 'comparison_identity_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'comparisonIdentitySha256'
    },
    {
      '1': 'observed_at_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTargetTransferWithdrawal`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    runtimeEnhancementTargetTransferWithdrawalDescriptor =
    $convert.base64Decode(
        'CipSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRUcmFuc2ZlcldpdGhkcmF3YWwSHwoLcmVhc29uX2'
        'NvZGUYASABKAlSCnJlYXNvbkNvZGUSHQoKYXR0ZW1wdF9pZBgCIAEoCVIJYXR0ZW1wdElkEjwK'
        'GmNvbXBhcmlzb25faWRlbnRpdHlfc2hhMjU2GAMgASgJUhhjb21wYXJpc29uSWRlbnRpdHlTaG'
        'EyNTYSLQoTb2JzZXJ2ZWRfYXRfdW5peF9tcxgEIAEoA1IQb2JzZXJ2ZWRBdFVuaXhNcw==');

@$core.Deprecated(
    'Use runtimeEnhancementTargetTransferContinuationCohortDescriptor instead')
const RuntimeEnhancementTargetTransferContinuationCohort$json = {
  '1': 'RuntimeEnhancementTargetTransferContinuationCohort',
  '2': [
    {'1': 'source', '3': 1, '4': 1, '5': 9, '10': 'source'},
    {
      '1': 'sealed_generation',
      '3': 2,
      '4': 1,
      '5': 13,
      '10': 'sealedGeneration'
    },
    {
      '1': 'path',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetTransferPathSummary',
      '10': 'path'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTargetTransferContinuationCohort`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    runtimeEnhancementTargetTransferContinuationCohortDescriptor =
    $convert.base64Decode(
        'CjJSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRUcmFuc2ZlckNvbnRpbnVhdGlvbkNvaG9ydBIWCg'
        'Zzb3VyY2UYASABKAlSBnNvdXJjZRIrChFzZWFsZWRfZ2VuZXJhdGlvbhgCIAEoDVIQc2VhbGVk'
        'R2VuZXJhdGlvbhJMCgRwYXRoGAMgASgLMjgubmV0cGlsb3QudjEuUnVudGltZUVuaGFuY2VtZW'
        '50VGFyZ2V0VHJhbnNmZXJQYXRoU3VtbWFyeVIEcGF0aA==');

@$core.Deprecated(
    'Use runtimeEnhancementTargetTransferContinuationDescriptor instead')
const RuntimeEnhancementTargetTransferContinuation$json = {
  '1': 'RuntimeEnhancementTargetTransferContinuation',
  '2': [
    {'1': 'generation', '3': 1, '4': 1, '5': 13, '10': 'generation'},
    {'1': 'phase', '3': 2, '4': 1, '5': 9, '10': 'phase'},
    {
      '1': 'current_comparison_identity_sha256',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'currentComparisonIdentitySha256'
    },
    {
      '1': 'requested_destination_relation',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'requestedDestinationRelation'
    },
    {
      '1': 'first_retired_at_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'firstRetiredAtUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {
      '1': 'comparison_valid_until_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'comparisonValidUntilUnixMs'
    },
    {
      '1': 'latest',
      '3': 8,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetTransferContinuationCohort',
      '10': 'latest'
    },
    {
      '1': 'pending',
      '3': 9,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetTransferPathSummary',
      '10': 'pending'
    },
    {
      '1': 'last_withdrawal_identity_sha256',
      '3': 10,
      '4': 1,
      '5': 9,
      '10': 'lastWithdrawalIdentitySha256'
    },
    {
      '1': 'last_withdrawal_generation',
      '3': 11,
      '4': 1,
      '5': 13,
      '10': 'lastWithdrawalGeneration'
    },
    {
      '1': 'last_withdrawal_at_unix_ms',
      '3': 12,
      '4': 1,
      '5': 3,
      '10': 'lastWithdrawalAtUnixMs'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTargetTransferContinuation`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetTransferContinuationDescriptor = $convert.base64Decode(
    'CixSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRUcmFuc2ZlckNvbnRpbnVhdGlvbhIeCgpnZW5lcm'
    'F0aW9uGAEgASgNUgpnZW5lcmF0aW9uEhQKBXBoYXNlGAIgASgJUgVwaGFzZRJLCiJjdXJyZW50'
    'X2NvbXBhcmlzb25faWRlbnRpdHlfc2hhMjU2GAMgASgJUh9jdXJyZW50Q29tcGFyaXNvbklkZW'
    '50aXR5U2hhMjU2EkQKHnJlcXVlc3RlZF9kZXN0aW5hdGlvbl9yZWxhdGlvbhgEIAEoCVIccmVx'
    'dWVzdGVkRGVzdGluYXRpb25SZWxhdGlvbhI2ChhmaXJzdF9yZXRpcmVkX2F0X3VuaXhfbXMYBS'
    'ABKANSFGZpcnN0UmV0aXJlZEF0VW5peE1zEi0KE3ZhbGlkX3VudGlsX3VuaXhfbXMYBiABKANS'
    'EHZhbGlkVW50aWxVbml4TXMSQgoeY29tcGFyaXNvbl92YWxpZF91bnRpbF91bml4X21zGAcgAS'
    'gDUhpjb21wYXJpc29uVmFsaWRVbnRpbFVuaXhNcxJXCgZsYXRlc3QYCCADKAsyPy5uZXRwaWxv'
    'dC52MS5SdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRUcmFuc2ZlckNvbnRpbnVhdGlvbkNvaG9ydF'
    'IGbGF0ZXN0ElIKB3BlbmRpbmcYCSADKAsyOC5uZXRwaWxvdC52MS5SdW50aW1lRW5oYW5jZW1l'
    'bnRUYXJnZXRUcmFuc2ZlclBhdGhTdW1tYXJ5UgdwZW5kaW5nEkUKH2xhc3Rfd2l0aGRyYXdhbF'
    '9pZGVudGl0eV9zaGEyNTYYCiABKAlSHGxhc3RXaXRoZHJhd2FsSWRlbnRpdHlTaGEyNTYSPAoa'
    'bGFzdF93aXRoZHJhd2FsX2dlbmVyYXRpb24YCyABKA1SGGxhc3RXaXRoZHJhd2FsR2VuZXJhdG'
    'lvbhI6ChpsYXN0X3dpdGhkcmF3YWxfYXRfdW5peF9tcxgMIAEoA1IWbGFzdFdpdGhkcmF3YWxB'
    'dFVuaXhNcw==');

@$core
    .Deprecated('Use runtimeEnhancementTargetSelectionFactsDescriptor instead')
const RuntimeEnhancementTargetSelectionFacts$json = {
  '1': 'RuntimeEnhancementTargetSelectionFacts',
  '2': [
    {'1': 'rank_basis', '3': 1, '4': 1, '5': 9, '10': 'rankBasis'},
    {
      '1': 'actual_attempt_lane',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'actualAttemptLane'
    },
    {
      '1': 'selected_candidate_identity',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'selectedCandidateIdentity'
    },
    {
      '1': 'comparison_identity_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'comparisonIdentitySha256'
    },
    {
      '1': 'trial_identity_sha256',
      '3': 5,
      '4': 1,
      '5': 9,
      '10': 'trialIdentitySha256'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTargetSelectionFacts`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetSelectionFactsDescriptor =
    $convert.base64Decode(
        'CiZSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRTZWxlY3Rpb25GYWN0cxIdCgpyYW5rX2Jhc2lzGA'
        'EgASgJUglyYW5rQmFzaXMSLgoTYWN0dWFsX2F0dGVtcHRfbGFuZRgCIAEoCVIRYWN0dWFsQXR0'
        'ZW1wdExhbmUSPgobc2VsZWN0ZWRfY2FuZGlkYXRlX2lkZW50aXR5GAMgASgJUhlzZWxlY3RlZE'
        'NhbmRpZGF0ZUlkZW50aXR5EjwKGmNvbXBhcmlzb25faWRlbnRpdHlfc2hhMjU2GAQgASgJUhhj'
        'b21wYXJpc29uSWRlbnRpdHlTaGEyNTYSMgoVdHJpYWxfaWRlbnRpdHlfc2hhMjU2GAUgASgJUh'
        'N0cmlhbElkZW50aXR5U2hhMjU2');

@$core.Deprecated(
    'Use runtimeEnhancementTargetTransferAdoptionDescriptor instead')
const RuntimeEnhancementTargetTransferAdoption$json = {
  '1': 'RuntimeEnhancementTargetTransferAdoption',
  '2': [
    {'1': 'attempt_id', '3': 1, '4': 1, '5': 9, '10': 'attemptId'},
    {'1': 'stage', '3': 2, '4': 1, '5': 9, '10': 'stage'},
    {
      '1': 'candidate_identity',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'candidateIdentity'
    },
    {
      '1': 'observed_at_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
    {
      '1': 'selection',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetSelectionFacts',
      '10': 'selection'
    },
    {'1': 'adapter_chain', '3': 6, '4': 3, '5': 9, '10': 'adapterChain'},
    {'1': 'upload_bytes', '3': 7, '4': 1, '5': 4, '10': 'uploadBytes'},
    {'1': 'download_bytes', '3': 8, '4': 1, '5': 4, '10': 'downloadBytes'},
  ],
};

/// Descriptor for `RuntimeEnhancementTargetTransferAdoption`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetTransferAdoptionDescriptor = $convert.base64Decode(
    'CihSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRUcmFuc2ZlckFkb3B0aW9uEh0KCmF0dGVtcHRfaW'
    'QYASABKAlSCWF0dGVtcHRJZBIUCgVzdGFnZRgCIAEoCVIFc3RhZ2USLQoSY2FuZGlkYXRlX2lk'
    'ZW50aXR5GAMgASgJUhFjYW5kaWRhdGVJZGVudGl0eRItChNvYnNlcnZlZF9hdF91bml4X21zGA'
    'QgASgDUhBvYnNlcnZlZEF0VW5peE1zElEKCXNlbGVjdGlvbhgFIAEoCzIzLm5ldHBpbG90LnYx'
    'LlJ1bnRpbWVFbmhhbmNlbWVudFRhcmdldFNlbGVjdGlvbkZhY3RzUglzZWxlY3Rpb24SIwoNYW'
    'RhcHRlcl9jaGFpbhgGIAMoCVIMYWRhcHRlckNoYWluEiEKDHVwbG9hZF9ieXRlcxgHIAEoBFIL'
    'dXBsb2FkQnl0ZXMSJQoOZG93bmxvYWRfYnl0ZXMYCCABKARSDWRvd25sb2FkQnl0ZXM=');

@$core.Deprecated(
    'Use runtimeEnhancementTrialBudgetObservationDescriptor instead')
const RuntimeEnhancementTrialBudgetObservation$json = {
  '1': 'RuntimeEnhancementTrialBudgetObservation',
  '2': [
    {'1': 'identity_sha256', '3': 1, '4': 1, '5': 9, '10': 'identitySha256'},
    {
      '1': 'observed_at_unix_ms',
      '3': 2,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
    {
      '1': 'used_connections',
      '3': 3,
      '4': 1,
      '5': 13,
      '9': 0,
      '10': 'usedConnections',
      '17': true
    },
    {
      '1': 'active_connections',
      '3': 4,
      '4': 1,
      '5': 13,
      '9': 1,
      '10': 'activeConnections',
      '17': true
    },
    {
      '1': 'remaining_connections',
      '3': 5,
      '4': 1,
      '5': 13,
      '9': 2,
      '10': 'remainingConnections',
      '17': true
    },
    {
      '1': 'retired',
      '3': 6,
      '4': 1,
      '5': 8,
      '9': 3,
      '10': 'retired',
      '17': true
    },
  ],
  '8': [
    {'1': '_used_connections'},
    {'1': '_active_connections'},
    {'1': '_remaining_connections'},
    {'1': '_retired'},
  ],
};

/// Descriptor for `RuntimeEnhancementTrialBudgetObservation`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTrialBudgetObservationDescriptor = $convert.base64Decode(
    'CihSdW50aW1lRW5oYW5jZW1lbnRUcmlhbEJ1ZGdldE9ic2VydmF0aW9uEicKD2lkZW50aXR5X3'
    'NoYTI1NhgBIAEoCVIOaWRlbnRpdHlTaGEyNTYSLQoTb2JzZXJ2ZWRfYXRfdW5peF9tcxgCIAEo'
    'A1IQb2JzZXJ2ZWRBdFVuaXhNcxIuChB1c2VkX2Nvbm5lY3Rpb25zGAMgASgNSABSD3VzZWRDb2'
    '5uZWN0aW9uc4gBARIyChJhY3RpdmVfY29ubmVjdGlvbnMYBCABKA1IAVIRYWN0aXZlQ29ubmVj'
    'dGlvbnOIAQESOAoVcmVtYWluaW5nX2Nvbm5lY3Rpb25zGAUgASgNSAJSFHJlbWFpbmluZ0Nvbm'
    '5lY3Rpb25ziAEBEh0KB3JldGlyZWQYBiABKAhIA1IHcmV0aXJlZIgBAUITChFfdXNlZF9jb25u'
    'ZWN0aW9uc0IVChNfYWN0aXZlX2Nvbm5lY3Rpb25zQhgKFl9yZW1haW5pbmdfY29ubmVjdGlvbn'
    'NCCgoIX3JldGlyZWQ=');

@$core
    .Deprecated('Use runtimeEnhancementTargetTransferCurrentDescriptor instead')
const RuntimeEnhancementTargetTransferCurrent$json = {
  '1': 'RuntimeEnhancementTargetTransferCurrent',
  '2': [
    {
      '1': 'source_current',
      '3': 1,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'sourceCurrent',
      '17': true
    },
    {
      '1': 'permission_current',
      '3': 2,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'permissionCurrent',
      '17': true
    },
    {
      '1': 'receipt_custody_current',
      '3': 3,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'receiptCustodyCurrent',
      '17': true
    },
    {
      '1': 'observed_at_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
    {
      '1': 'trial',
      '3': 5,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTrialBudgetObservation',
      '10': 'trial'
    },
  ],
  '8': [
    {'1': '_source_current'},
    {'1': '_permission_current'},
    {'1': '_receipt_custody_current'},
  ],
};

/// Descriptor for `RuntimeEnhancementTargetTransferCurrent`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetTransferCurrentDescriptor = $convert.base64Decode(
    'CidSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRUcmFuc2ZlckN1cnJlbnQSKgoOc291cmNlX2N1cn'
    'JlbnQYASABKAhIAFINc291cmNlQ3VycmVudIgBARIyChJwZXJtaXNzaW9uX2N1cnJlbnQYAiAB'
    'KAhIAVIRcGVybWlzc2lvbkN1cnJlbnSIAQESOwoXcmVjZWlwdF9jdXN0b2R5X2N1cnJlbnQYAy'
    'ABKAhIAlIVcmVjZWlwdEN1c3RvZHlDdXJyZW50iAEBEi0KE29ic2VydmVkX2F0X3VuaXhfbXMY'
    'BCABKANSEG9ic2VydmVkQXRVbml4TXMSSwoFdHJpYWwYBSABKAsyNS5uZXRwaWxvdC52MS5SdW'
    '50aW1lRW5oYW5jZW1lbnRUcmlhbEJ1ZGdldE9ic2VydmF0aW9uUgV0cmlhbEIRCg9fc291cmNl'
    'X2N1cnJlbnRCFQoTX3Blcm1pc3Npb25fY3VycmVudEIaChhfcmVjZWlwdF9jdXN0b2R5X2N1cn'
    'JlbnQ=');

@$core.Deprecated(
    'Use runtimeEnhancementTargetTransferEvidenceDescriptor instead')
const RuntimeEnhancementTargetTransferEvidence$json = {
  '1': 'RuntimeEnhancementTargetTransferEvidence',
  '2': [
    {'1': 'state', '3': 1, '4': 1, '5': 9, '10': 'state'},
    {
      '1': 'created_at_unix_ms',
      '3': 2,
      '4': 1,
      '5': 3,
      '10': 'createdAtUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 3,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {
      '1': 'comparison_identity_sha256',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'comparisonIdentitySha256'
    },
    {'1': 'historical_only', '3': 5, '4': 1, '5': 8, '10': 'historicalOnly'},
    {
      '1': 'paths',
      '3': 6,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetTransferPathSummary',
      '10': 'paths'
    },
    {
      '1': 'trial',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetTransferTrialSummary',
      '10': 'trial'
    },
    {
      '1': 'withdrawal',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetTransferWithdrawal',
      '10': 'withdrawal'
    },
    {
      '1': 'review_continuation',
      '3': 9,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetTransferContinuation',
      '10': 'reviewContinuation'
    },
    {
      '1': 'current',
      '3': 10,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetTransferCurrent',
      '10': 'current'
    },
    {
      '1': 'requested_destination_relation',
      '3': 11,
      '4': 1,
      '5': 9,
      '10': 'requestedDestinationRelation'
    },
    {
      '1': 'review_paths',
      '3': 12,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetTransferPathSummary',
      '10': 'reviewPaths'
    },
    {
      '1': 'adoptions',
      '3': 13,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetTransferAdoption',
      '10': 'adoptions'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTargetTransferEvidence`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetTransferEvidenceDescriptor = $convert.base64Decode(
    'CihSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRUcmFuc2ZlckV2aWRlbmNlEhQKBXN0YXRlGAEgAS'
    'gJUgVzdGF0ZRIrChJjcmVhdGVkX2F0X3VuaXhfbXMYAiABKANSD2NyZWF0ZWRBdFVuaXhNcxIt'
    'ChN2YWxpZF91bnRpbF91bml4X21zGAMgASgDUhB2YWxpZFVudGlsVW5peE1zEjwKGmNvbXBhcm'
    'lzb25faWRlbnRpdHlfc2hhMjU2GAQgASgJUhhjb21wYXJpc29uSWRlbnRpdHlTaGEyNTYSJwoP'
    'aGlzdG9yaWNhbF9vbmx5GAUgASgIUg5oaXN0b3JpY2FsT25seRJOCgVwYXRocxgGIAMoCzI4Lm'
    '5ldHBpbG90LnYxLlJ1bnRpbWVFbmhhbmNlbWVudFRhcmdldFRyYW5zZmVyUGF0aFN1bW1hcnlS'
    'BXBhdGhzEk8KBXRyaWFsGAcgASgLMjkubmV0cGlsb3QudjEuUnVudGltZUVuaGFuY2VtZW50VG'
    'FyZ2V0VHJhbnNmZXJUcmlhbFN1bW1hcnlSBXRyaWFsElcKCndpdGhkcmF3YWwYCCABKAsyNy5u'
    'ZXRwaWxvdC52MS5SdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRUcmFuc2ZlcldpdGhkcmF3YWxSCn'
    'dpdGhkcmF3YWwSagoTcmV2aWV3X2NvbnRpbnVhdGlvbhgJIAEoCzI5Lm5ldHBpbG90LnYxLlJ1'
    'bnRpbWVFbmhhbmNlbWVudFRhcmdldFRyYW5zZmVyQ29udGludWF0aW9uUhJyZXZpZXdDb250aW'
    '51YXRpb24STgoHY3VycmVudBgKIAEoCzI0Lm5ldHBpbG90LnYxLlJ1bnRpbWVFbmhhbmNlbWVu'
    'dFRhcmdldFRyYW5zZmVyQ3VycmVudFIHY3VycmVudBJECh5yZXF1ZXN0ZWRfZGVzdGluYXRpb2'
    '5fcmVsYXRpb24YCyABKAlSHHJlcXVlc3RlZERlc3RpbmF0aW9uUmVsYXRpb24SWwoMcmV2aWV3'
    'X3BhdGhzGAwgAygLMjgubmV0cGlsb3QudjEuUnVudGltZUVuaGFuY2VtZW50VGFyZ2V0VHJhbn'
    'NmZXJQYXRoU3VtbWFyeVILcmV2aWV3UGF0aHMSUwoJYWRvcHRpb25zGA0gAygLMjUubmV0cGls'
    'b3QudjEuUnVudGltZUVuaGFuY2VtZW50VGFyZ2V0VHJhbnNmZXJBZG9wdGlvblIJYWRvcHRpb2'
    '5z');

@$core.Deprecated('Use runtimeEnhancementProxySetupPriorDescriptor instead')
const RuntimeEnhancementProxySetupPrior$json = {
  '1': 'RuntimeEnhancementProxySetupPrior',
  '2': [
    {'1': 'identity_kind', '3': 1, '4': 1, '5': 9, '10': 'identityKind'},
    {
      '1': 'candidate_identity',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'candidateIdentity'
    },
    {'1': 'protocol', '3': 3, '4': 1, '5': 9, '10': 'protocol'},
    {
      '1': 'requested_address',
      '3': 4,
      '4': 1,
      '5': 9,
      '10': 'requestedAddress'
    },
    {'1': 'sample_count', '3': 5, '4': 1, '5': 13, '10': 'sampleCount'},
    {'1': 'waiting_p50_ms', '3': 6, '4': 1, '5': 13, '10': 'waitingP50Ms'},
    {
      '1': 'first_observed_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'firstObservedUnixMs'
    },
    {
      '1': 'last_observed_unix_ms',
      '3': 8,
      '4': 1,
      '5': 3,
      '10': 'lastObservedUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 9,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {'1': 'state', '3': 10, '4': 1, '5': 9, '10': 'state'},
    {
      '1': 'source_current',
      '3': 11,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'sourceCurrent',
      '17': true
    },
    {
      '1': 'permission_current',
      '3': 12,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'permissionCurrent',
      '17': true
    },
    {
      '1': 'eligible_for_rank',
      '3': 13,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'eligibleForRank',
      '17': true
    },
  ],
  '8': [
    {'1': '_source_current'},
    {'1': '_permission_current'},
    {'1': '_eligible_for_rank'},
  ],
};

/// Descriptor for `RuntimeEnhancementProxySetupPrior`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementProxySetupPriorDescriptor = $convert.base64Decode(
    'CiFSdW50aW1lRW5oYW5jZW1lbnRQcm94eVNldHVwUHJpb3ISIwoNaWRlbnRpdHlfa2luZBgBIA'
    'EoCVIMaWRlbnRpdHlLaW5kEi0KEmNhbmRpZGF0ZV9pZGVudGl0eRgCIAEoCVIRY2FuZGlkYXRl'
    'SWRlbnRpdHkSGgoIcHJvdG9jb2wYAyABKAlSCHByb3RvY29sEisKEXJlcXVlc3RlZF9hZGRyZX'
    'NzGAQgASgJUhByZXF1ZXN0ZWRBZGRyZXNzEiEKDHNhbXBsZV9jb3VudBgFIAEoDVILc2FtcGxl'
    'Q291bnQSJAoOd2FpdGluZ19wNTBfbXMYBiABKA1SDHdhaXRpbmdQNTBNcxIzChZmaXJzdF9vYn'
    'NlcnZlZF91bml4X21zGAcgASgDUhNmaXJzdE9ic2VydmVkVW5peE1zEjEKFWxhc3Rfb2JzZXJ2'
    'ZWRfdW5peF9tcxgIIAEoA1ISbGFzdE9ic2VydmVkVW5peE1zEi0KE3ZhbGlkX3VudGlsX3VuaX'
    'hfbXMYCSABKANSEHZhbGlkVW50aWxVbml4TXMSFAoFc3RhdGUYCiABKAlSBXN0YXRlEioKDnNv'
    'dXJjZV9jdXJyZW50GAsgASgISABSDXNvdXJjZUN1cnJlbnSIAQESMgoScGVybWlzc2lvbl9jdX'
    'JyZW50GAwgASgISAFSEXBlcm1pc3Npb25DdXJyZW50iAEBEi8KEWVsaWdpYmxlX2Zvcl9yYW5r'
    'GA0gASgISAJSD2VsaWdpYmxlRm9yUmFua4gBAUIRCg9fc291cmNlX2N1cnJlbnRCFQoTX3Blcm'
    '1pc3Npb25fY3VycmVudEIUChJfZWxpZ2libGVfZm9yX3Jhbms=');

@$core.Deprecated('Use runtimeEnhancementResponseStartPriorDescriptor instead')
const RuntimeEnhancementResponseStartPrior$json = {
  '1': 'RuntimeEnhancementResponseStartPrior',
  '2': [
    {'1': 'identity_kind', '3': 1, '4': 1, '5': 9, '10': 'identityKind'},
    {
      '1': 'candidate_identity',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'candidateIdentity'
    },
    {'1': 'measurement_kind', '3': 3, '4': 1, '5': 9, '10': 'measurementKind'},
    {'1': 'sample_count', '3': 4, '4': 1, '5': 13, '10': 'sampleCount'},
    {'1': 'waiting_p50_ms', '3': 5, '4': 1, '5': 13, '10': 'waitingP50Ms'},
    {
      '1': 'first_observed_unix_ms',
      '3': 6,
      '4': 1,
      '5': 3,
      '10': 'firstObservedUnixMs'
    },
    {
      '1': 'last_observed_unix_ms',
      '3': 7,
      '4': 1,
      '5': 3,
      '10': 'lastObservedUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 8,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {'1': 'state', '3': 9, '4': 1, '5': 9, '10': 'state'},
    {
      '1': 'source_current',
      '3': 10,
      '4': 1,
      '5': 8,
      '9': 0,
      '10': 'sourceCurrent',
      '17': true
    },
    {
      '1': 'permission_current',
      '3': 11,
      '4': 1,
      '5': 8,
      '9': 1,
      '10': 'permissionCurrent',
      '17': true
    },
    {
      '1': 'eligible_for_rank',
      '3': 12,
      '4': 1,
      '5': 8,
      '9': 2,
      '10': 'eligibleForRank',
      '17': true
    },
  ],
  '8': [
    {'1': '_source_current'},
    {'1': '_permission_current'},
    {'1': '_eligible_for_rank'},
  ],
};

/// Descriptor for `RuntimeEnhancementResponseStartPrior`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementResponseStartPriorDescriptor = $convert.base64Decode(
    'CiRSdW50aW1lRW5oYW5jZW1lbnRSZXNwb25zZVN0YXJ0UHJpb3ISIwoNaWRlbnRpdHlfa2luZB'
    'gBIAEoCVIMaWRlbnRpdHlLaW5kEi0KEmNhbmRpZGF0ZV9pZGVudGl0eRgCIAEoCVIRY2FuZGlk'
    'YXRlSWRlbnRpdHkSKQoQbWVhc3VyZW1lbnRfa2luZBgDIAEoCVIPbWVhc3VyZW1lbnRLaW5kEi'
    'EKDHNhbXBsZV9jb3VudBgEIAEoDVILc2FtcGxlQ291bnQSJAoOd2FpdGluZ19wNTBfbXMYBSAB'
    'KA1SDHdhaXRpbmdQNTBNcxIzChZmaXJzdF9vYnNlcnZlZF91bml4X21zGAYgASgDUhNmaXJzdE'
    '9ic2VydmVkVW5peE1zEjEKFWxhc3Rfb2JzZXJ2ZWRfdW5peF9tcxgHIAEoA1ISbGFzdE9ic2Vy'
    'dmVkVW5peE1zEi0KE3ZhbGlkX3VudGlsX3VuaXhfbXMYCCABKANSEHZhbGlkVW50aWxVbml4TX'
    'MSFAoFc3RhdGUYCSABKAlSBXN0YXRlEioKDnNvdXJjZV9jdXJyZW50GAogASgISABSDXNvdXJj'
    'ZUN1cnJlbnSIAQESMgoScGVybWlzc2lvbl9jdXJyZW50GAsgASgISAFSEXBlcm1pc3Npb25DdX'
    'JyZW50iAEBEi8KEWVsaWdpYmxlX2Zvcl9yYW5rGAwgASgISAJSD2VsaWdpYmxlRm9yUmFua4gB'
    'AUIRCg9fc291cmNlX2N1cnJlbnRCFQoTX3Blcm1pc3Npb25fY3VycmVudEIUChJfZWxpZ2libG'
    'VfZm9yX3Jhbms=');

@$core.Deprecated('Use runtimeEnhancementDatagramAttemptDescriptor instead')
const RuntimeEnhancementDatagramAttempt$json = {
  '1': 'RuntimeEnhancementDatagramAttempt',
  '2': [
    {'1': 'identity_kind', '3': 1, '4': 1, '5': 9, '10': 'identityKind'},
    {'1': 'attempt_id', '3': 2, '4': 1, '5': 9, '10': 'attemptId'},
    {
      '1': 'candidate_identity',
      '3': 3,
      '4': 1,
      '5': 9,
      '10': 'candidateIdentity'
    },
    {'1': 'stage', '3': 4, '4': 1, '5': 9, '10': 'stage'},
    {'1': 'peer_ip', '3': 5, '4': 1, '5': 9, '10': 'peerIp'},
    {'1': 'peer_port', '3': 6, '4': 1, '5': 13, '10': 'peerPort'},
    {'1': 'sent_bytes', '3': 7, '4': 1, '5': 4, '10': 'sentBytes'},
    {'1': 'received_bytes', '3': 8, '4': 1, '5': 4, '10': 'receivedBytes'},
    {
      '1': 'started_at_unix_ms',
      '3': 9,
      '4': 1,
      '5': 3,
      '10': 'startedAtUnixMs'
    },
    {
      '1': 'observed_at_unix_ms',
      '3': 10,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 11,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {'1': 'adapter_chain', '3': 12, '4': 3, '5': 9, '10': 'adapterChain'},
    {
      '1': 'first_reply_elapsed_ms',
      '3': 13,
      '4': 1,
      '5': 13,
      '10': 'firstReplyElapsedMs'
    },
    {
      '1': 'quic_initial_state',
      '3': 14,
      '4': 1,
      '5': 9,
      '10': 'quicInitialState'
    },
    {
      '1': 'quic_initial_fallback_used',
      '3': 15,
      '4': 1,
      '5': 8,
      '10': 'quicInitialFallbackUsed'
    },
    {
      '1': 'quic_initial_attempt_count',
      '3': 16,
      '4': 1,
      '5': 13,
      '10': 'quicInitialAttemptCount'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementDatagramAttempt`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementDatagramAttemptDescriptor = $convert.base64Decode(
    'CiFSdW50aW1lRW5oYW5jZW1lbnREYXRhZ3JhbUF0dGVtcHQSIwoNaWRlbnRpdHlfa2luZBgBIA'
    'EoCVIMaWRlbnRpdHlLaW5kEh0KCmF0dGVtcHRfaWQYAiABKAlSCWF0dGVtcHRJZBItChJjYW5k'
    'aWRhdGVfaWRlbnRpdHkYAyABKAlSEWNhbmRpZGF0ZUlkZW50aXR5EhQKBXN0YWdlGAQgASgJUg'
    'VzdGFnZRIXCgdwZWVyX2lwGAUgASgJUgZwZWVySXASGwoJcGVlcl9wb3J0GAYgASgNUghwZWVy'
    'UG9ydBIdCgpzZW50X2J5dGVzGAcgASgEUglzZW50Qnl0ZXMSJQoOcmVjZWl2ZWRfYnl0ZXMYCC'
    'ABKARSDXJlY2VpdmVkQnl0ZXMSKwoSc3RhcnRlZF9hdF91bml4X21zGAkgASgDUg9zdGFydGVk'
    'QXRVbml4TXMSLQoTb2JzZXJ2ZWRfYXRfdW5peF9tcxgKIAEoA1IQb2JzZXJ2ZWRBdFVuaXhNcx'
    'ItChN2YWxpZF91bnRpbF91bml4X21zGAsgASgDUhB2YWxpZFVudGlsVW5peE1zEiMKDWFkYXB0'
    'ZXJfY2hhaW4YDCADKAlSDGFkYXB0ZXJDaGFpbhIzChZmaXJzdF9yZXBseV9lbGFwc2VkX21zGA'
    '0gASgNUhNmaXJzdFJlcGx5RWxhcHNlZE1zEiwKEnF1aWNfaW5pdGlhbF9zdGF0ZRgOIAEoCVIQ'
    'cXVpY0luaXRpYWxTdGF0ZRI7ChpxdWljX2luaXRpYWxfZmFsbGJhY2tfdXNlZBgPIAEoCFIXcX'
    'VpY0luaXRpYWxGYWxsYmFja1VzZWQSOwoacXVpY19pbml0aWFsX2F0dGVtcHRfY291bnQYECAB'
    'KA1SF3F1aWNJbml0aWFsQXR0ZW1wdENvdW50');

@$core.Deprecated('Use runtimeEnhancementTargetCacheEntryDescriptor instead')
const RuntimeEnhancementTargetCacheEntry$json = {
  '1': 'RuntimeEnhancementTargetCacheEntry',
  '2': [
    {'1': 'id', '3': 1, '4': 1, '5': 9, '10': 'id'},
    {'1': 'record_id', '3': 2, '4': 1, '5': 9, '10': 'recordId'},
    {
      '1': 'target',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'target'
    },
    {
      '1': 'observed_at_unix_ms',
      '3': 4,
      '4': 1,
      '5': 3,
      '10': 'observedAtUnixMs'
    },
    {
      '1': 'valid_until_unix_ms',
      '3': 5,
      '4': 1,
      '5': 3,
      '10': 'validUntilUnixMs'
    },
    {
      '1': 'paths',
      '3': 6,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCachePathSummary',
      '10': 'paths'
    },
    {
      '1': 'source',
      '3': 7,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCacheSource',
      '10': 'source'
    },
    {
      '1': 'transfer',
      '3': 8,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetTransferEvidence',
      '10': 'transfer'
    },
    {
      '1': 'setup_priors',
      '3': 9,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementProxySetupPrior',
      '10': 'setupPriors'
    },
    {
      '1': 'response_start_priors',
      '3': 10,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementResponseStartPrior',
      '10': 'responseStartPriors'
    },
    {
      '1': 'datagram_attempts',
      '3': 11,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementDatagramAttempt',
      '10': 'datagramAttempts'
    },
    {
      '1': 'datagram_attempt_limit',
      '3': 12,
      '4': 1,
      '5': 13,
      '10': 'datagramAttemptLimit'
    },
    {
      '1': 'datagram_attempts_truncated',
      '3': 13,
      '4': 1,
      '5': 8,
      '10': 'datagramAttemptsTruncated'
    },
    {
      '1': 'last_tls_hello_race',
      '3': 14,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTLSHelloRace',
      '10': 'lastTlsHelloRace'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTargetCacheEntry`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List runtimeEnhancementTargetCacheEntryDescriptor = $convert.base64Decode(
    'CiJSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNoZUVudHJ5Eg4KAmlkGAEgASgJUgJpZBIbCg'
    'lyZWNvcmRfaWQYAiABKAlSCHJlY29yZElkEjoKBnRhcmdldBgDIAEoCzIiLm5ldHBpbG90LnYx'
    'LlJ1bnRpbWVUYXJnZXRJZGVudGl0eVIGdGFyZ2V0Ei0KE29ic2VydmVkX2F0X3VuaXhfbXMYBC'
    'ABKANSEG9ic2VydmVkQXRVbml4TXMSLQoTdmFsaWRfdW50aWxfdW5peF9tcxgFIAEoA1IQdmFs'
    'aWRVbnRpbFVuaXhNcxJLCgVwYXRocxgGIAMoCzI1Lm5ldHBpbG90LnYxLlJ1bnRpbWVFbmhhbm'
    'NlbWVudFRhcmdldENhY2hlUGF0aFN1bW1hcnlSBXBhdGhzEkgKBnNvdXJjZRgHIAEoCzIwLm5l'
    'dHBpbG90LnYxLlJ1bnRpbWVFbmhhbmNlbWVudFRhcmdldENhY2hlU291cmNlUgZzb3VyY2USUQ'
    'oIdHJhbnNmZXIYCCABKAsyNS5uZXRwaWxvdC52MS5SdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRU'
    'cmFuc2ZlckV2aWRlbmNlUgh0cmFuc2ZlchJRCgxzZXR1cF9wcmlvcnMYCSADKAsyLi5uZXRwaW'
    'xvdC52MS5SdW50aW1lRW5oYW5jZW1lbnRQcm94eVNldHVwUHJpb3JSC3NldHVwUHJpb3JzEmUK'
    'FXJlc3BvbnNlX3N0YXJ0X3ByaW9ycxgKIAMoCzIxLm5ldHBpbG90LnYxLlJ1bnRpbWVFbmhhbm'
    'NlbWVudFJlc3BvbnNlU3RhcnRQcmlvclITcmVzcG9uc2VTdGFydFByaW9ycxJbChFkYXRhZ3Jh'
    'bV9hdHRlbXB0cxgLIAMoCzIuLm5ldHBpbG90LnYxLlJ1bnRpbWVFbmhhbmNlbWVudERhdGFncm'
    'FtQXR0ZW1wdFIQZGF0YWdyYW1BdHRlbXB0cxI0ChZkYXRhZ3JhbV9hdHRlbXB0X2xpbWl0GAwg'
    'ASgNUhRkYXRhZ3JhbUF0dGVtcHRMaW1pdBI+ChtkYXRhZ3JhbV9hdHRlbXB0c190cnVuY2F0ZW'
    'QYDSABKAhSGWRhdGFncmFtQXR0ZW1wdHNUcnVuY2F0ZWQSWgoTbGFzdF90bHNfaGVsbG9fcmFj'
    'ZRgOIAEoCzIrLm5ldHBpbG90LnYxLlJ1bnRpbWVFbmhhbmNlbWVudFRMU0hlbGxvUmFjZVIQbG'
    'FzdFRsc0hlbGxvUmFjZQ==');

@$core.Deprecated(
    'Use readRuntimeEnhancementTargetCacheResponseDescriptor instead')
const ReadRuntimeEnhancementTargetCacheResponse$json = {
  '1': 'ReadRuntimeEnhancementTargetCacheResponse',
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
    {'1': 'cache_revision', '3': 3, '4': 1, '5': 9, '10': 'cacheRevision'},
    {
      '1': 'entries',
      '3': 4,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCacheEntry',
      '10': 'entries'
    },
    {'1': 'total_entries', '3': 5, '4': 1, '5': 13, '10': 'totalEntries'},
    {'1': 'next_offset', '3': 6, '4': 1, '5': 13, '10': 'nextOffset'},
    {'1': 'saved_snapshot_id', '3': 7, '4': 1, '5': 9, '10': 'savedSnapshotId'},
    {
      '1': 'restore_valid_until_unix_ms',
      '3': 8,
      '4': 1,
      '5': 3,
      '10': 'restoreValidUntilUnixMs'
    },
    {'1': 'read_revision', '3': 10, '4': 1, '5': 9, '10': 'readRevision'},
    {
      '1': 'saved_targets',
      '3': 11,
      '4': 3,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'savedTargets'
    },
    {'1': 'snapshot_id', '3': 12, '4': 1, '5': 9, '10': 'snapshotId'},
    {'1': 'snapshot_unix_ms', '3': 13, '4': 1, '5': 3, '10': 'snapshotUnixMs'},
    {'1': 'offset', '3': 14, '4': 1, '5': 13, '10': 'offset'},
    {'1': 'next_page_token', '3': 15, '4': 1, '5': 9, '10': 'nextPageToken'},
    {'1': 'complete', '3': 16, '4': 1, '5': 8, '10': 'complete'},
    {
      '1': 'selected_target',
      '3': 17,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '10': 'selectedTarget'
    },
    {
      '1': 'selected_address',
      '3': 18,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetAddressFilter',
      '10': 'selectedAddress'
    },
  ],
};

/// Descriptor for `ReadRuntimeEnhancementTargetCacheResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List readRuntimeEnhancementTargetCacheResponseDescriptor = $convert.base64Decode(
    'CilSZWFkUnVudGltZUVuaGFuY2VtZW50VGFyZ2V0Q2FjaGVSZXNwb25zZRIdCgpwcm9maWxlX2'
    'lkGAEgASgJUglwcm9maWxlSWQSSwoUc291cmNlX3N0YXRlX3ZlcnNpb24YAiABKAsyGS5uZXRw'
    'aWxvdC52MS5TdGF0ZVZlcnNpb25SEnNvdXJjZVN0YXRlVmVyc2lvbhIlCg5jYWNoZV9yZXZpc2'
    'lvbhgDIAEoCVINY2FjaGVSZXZpc2lvbhJJCgdlbnRyaWVzGAQgAygLMi8ubmV0cGlsb3QudjEu'
    'UnVudGltZUVuaGFuY2VtZW50VGFyZ2V0Q2FjaGVFbnRyeVIHZW50cmllcxIjCg10b3RhbF9lbn'
    'RyaWVzGAUgASgNUgx0b3RhbEVudHJpZXMSHwoLbmV4dF9vZmZzZXQYBiABKA1SCm5leHRPZmZz'
    'ZXQSKgoRc2F2ZWRfc25hcHNob3RfaWQYByABKAlSD3NhdmVkU25hcHNob3RJZBI8ChtyZXN0b3'
    'JlX3ZhbGlkX3VudGlsX3VuaXhfbXMYCCABKANSF3Jlc3RvcmVWYWxpZFVudGlsVW5peE1zEiMK'
    'DXJlYWRfcmV2aXNpb24YCiABKAlSDHJlYWRSZXZpc2lvbhJHCg1zYXZlZF90YXJnZXRzGAsgAy'
    'gLMiIubmV0cGlsb3QudjEuUnVudGltZVRhcmdldElkZW50aXR5UgxzYXZlZFRhcmdldHMSHwoL'
    'c25hcHNob3RfaWQYDCABKAlSCnNuYXBzaG90SWQSKAoQc25hcHNob3RfdW5peF9tcxgNIAEoA1'
    'IOc25hcHNob3RVbml4TXMSFgoGb2Zmc2V0GA4gASgNUgZvZmZzZXQSJgoPbmV4dF9wYWdlX3Rv'
    'a2VuGA8gASgJUg1uZXh0UGFnZVRva2VuEhoKCGNvbXBsZXRlGBAgASgIUghjb21wbGV0ZRJLCg'
    '9zZWxlY3RlZF90YXJnZXQYESABKAsyIi5uZXRwaWxvdC52MS5SdW50aW1lVGFyZ2V0SWRlbnRp'
    'dHlSDnNlbGVjdGVkVGFyZ2V0ElIKEHNlbGVjdGVkX2FkZHJlc3MYEiABKAsyJy5uZXRwaWxvdC'
    '52MS5SdW50aW1lVGFyZ2V0QWRkcmVzc0ZpbHRlclIPc2VsZWN0ZWRBZGRyZXNz');

@$core.Deprecated('Use clearAllEnhancementTargetCacheDescriptor instead')
const ClearAllEnhancementTargetCache$json = {
  '1': 'ClearAllEnhancementTargetCache',
};

/// Descriptor for `ClearAllEnhancementTargetCache`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List clearAllEnhancementTargetCacheDescriptor =
    $convert.base64Decode('Ch5DbGVhckFsbEVuaGFuY2VtZW50VGFyZ2V0Q2FjaGU=');

@$core.Deprecated(
    'Use clearRuntimeEnhancementTargetCacheRequestDescriptor instead')
const ClearRuntimeEnhancementTargetCacheRequest$json = {
  '1': 'ClearRuntimeEnhancementTargetCacheRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_cache_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedCacheRevision'
    },
    {
      '1': 'target',
      '3': 3,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetIdentity',
      '9': 0,
      '10': 'target'
    },
    {
      '1': 'all',
      '3': 4,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ClearAllEnhancementTargetCache',
      '9': 0,
      '10': 'all'
    },
  ],
  '8': [
    {'1': 'scope'},
  ],
};

/// Descriptor for `ClearRuntimeEnhancementTargetCacheRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    clearRuntimeEnhancementTargetCacheRequestDescriptor = $convert.base64Decode(
        'CilDbGVhclJ1bnRpbWVFbmhhbmNlbWVudFRhcmdldENhY2hlUmVxdWVzdBIdCgpwcm9maWxlX2'
        'lkGAEgASgJUglwcm9maWxlSWQSNgoXZXhwZWN0ZWRfY2FjaGVfcmV2aXNpb24YAiABKAlSFWV4'
        'cGVjdGVkQ2FjaGVSZXZpc2lvbhI8CgZ0YXJnZXQYAyABKAsyIi5uZXRwaWxvdC52MS5SdW50aW'
        '1lVGFyZ2V0SWRlbnRpdHlIAFIGdGFyZ2V0Ej8KA2FsbBgEIAEoCzIrLm5ldHBpbG90LnYxLkNs'
        'ZWFyQWxsRW5oYW5jZW1lbnRUYXJnZXRDYWNoZUgAUgNhbGxCBwoFc2NvcGU=');

@$core.Deprecated(
    'Use restoreRuntimeEnhancementTargetCacheRequestDescriptor instead')
const RestoreRuntimeEnhancementTargetCacheRequest$json = {
  '1': 'RestoreRuntimeEnhancementTargetCacheRequest',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {
      '1': 'expected_cache_revision',
      '3': 2,
      '4': 1,
      '5': 9,
      '10': 'expectedCacheRevision'
    },
    {'1': 'snapshot_id', '3': 3, '4': 1, '5': 9, '10': 'snapshotId'},
  ],
};

/// Descriptor for `RestoreRuntimeEnhancementTargetCacheRequest`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    restoreRuntimeEnhancementTargetCacheRequestDescriptor =
    $convert.base64Decode(
        'CitSZXN0b3JlUnVudGltZUVuaGFuY2VtZW50VGFyZ2V0Q2FjaGVSZXF1ZXN0Eh0KCnByb2ZpbG'
        'VfaWQYASABKAlSCXByb2ZpbGVJZBI2ChdleHBlY3RlZF9jYWNoZV9yZXZpc2lvbhgCIAEoCVIV'
        'ZXhwZWN0ZWRDYWNoZVJldmlzaW9uEh8KC3NuYXBzaG90X2lkGAMgASgJUgpzbmFwc2hvdElk');

@$core.Deprecated(
    'Use runtimeEnhancementTargetCacheMutationResultDescriptor instead')
const RuntimeEnhancementTargetCacheMutationResult$json = {
  '1': 'RuntimeEnhancementTargetCacheMutationResult',
  '2': [
    {'1': 'profile_id', '3': 1, '4': 1, '5': 9, '10': 'profileId'},
    {'1': 'snapshot_id', '3': 2, '4': 1, '5': 9, '10': 'snapshotId'},
    {'1': 'affected_targets', '3': 3, '4': 1, '5': 13, '10': 'affectedTargets'},
  ],
};

/// Descriptor for `RuntimeEnhancementTargetCacheMutationResult`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    runtimeEnhancementTargetCacheMutationResultDescriptor =
    $convert.base64Decode(
        'CitSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNoZU11dGF0aW9uUmVzdWx0Eh0KCnByb2ZpbG'
        'VfaWQYASABKAlSCXByb2ZpbGVJZBIfCgtzbmFwc2hvdF9pZBgCIAEoCVIKc25hcHNob3RJZBIp'
        'ChBhZmZlY3RlZF90YXJnZXRzGAMgASgNUg9hZmZlY3RlZFRhcmdldHM=');

@$core.Deprecated(
    'Use runtimeEnhancementTargetCacheMutationResponseDescriptor instead')
const RuntimeEnhancementTargetCacheMutationResponse$json = {
  '1': 'RuntimeEnhancementTargetCacheMutationResponse',
  '2': [
    {
      '1': 'mutation',
      '3': 1,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.MutationReceipt',
      '10': 'mutation'
    },
    {
      '1': 'result',
      '3': 2,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCacheMutationResult',
      '10': 'result'
    },
  ],
};

/// Descriptor for `RuntimeEnhancementTargetCacheMutationResponse`. Decode as a `google.protobuf.DescriptorProto`.
final $typed_data.Uint8List
    runtimeEnhancementTargetCacheMutationResponseDescriptor =
    $convert.base64Decode(
        'Ci1SdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNoZU11dGF0aW9uUmVzcG9uc2USOAoIbXV0YX'
        'Rpb24YASABKAsyHC5uZXRwaWxvdC52MS5NdXRhdGlvblJlY2VpcHRSCG11dGF0aW9uElAKBnJl'
        'c3VsdBgCIAEoCzI4Lm5ldHBpbG90LnYxLlJ1bnRpbWVFbmhhbmNlbWVudFRhcmdldENhY2hlTX'
        'V0YXRpb25SZXN1bHRSBnJlc3VsdA==');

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
      '1': 'report_runtime_target_evidence',
      '3': 141,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportRuntimeTargetEvidenceRequest',
      '9': 0,
      '10': 'reportRuntimeTargetEvidence'
    },
    {
      '1': 'read_runtime_target_evidence',
      '3': 142,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuntimeTargetEvidenceRequest',
      '9': 0,
      '10': 'readRuntimeTargetEvidence'
    },
    {
      '1': 'report_runtime_dns_evidence',
      '3': 144,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportRuntimeDNSEvidenceRequest',
      '9': 0,
      '10': 'reportRuntimeDnsEvidence'
    },
    {
      '1': 'read_runtime_dns_evidence',
      '3': 145,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuntimeDNSEvidenceRequest',
      '9': 0,
      '10': 'readRuntimeDnsEvidence'
    },
    {
      '1': 'read_runtime_temporary_target_route',
      '3': 146,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuntimeTemporaryTargetRouteRequest',
      '9': 0,
      '10': 'readRuntimeTemporaryTargetRoute'
    },
    {
      '1': 'preview_runtime_temporary_target_route',
      '3': 147,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PreviewRuntimeTemporaryTargetRouteRequest',
      '9': 0,
      '10': 'previewRuntimeTemporaryTargetRoute'
    },
    {
      '1': 'apply_runtime_temporary_target_route',
      '3': 148,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ApplyRuntimeTemporaryTargetRouteRequest',
      '9': 0,
      '10': 'applyRuntimeTemporaryTargetRoute'
    },
    {
      '1': 'revoke_runtime_temporary_target_route',
      '3': 149,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RevokeRuntimeTemporaryTargetRouteRequest',
      '9': 0,
      '10': 'revokeRuntimeTemporaryTargetRoute'
    },
    {
      '1': 'read_runtime_persistent_repairs',
      '3': 150,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuntimePersistentRepairsRequest',
      '9': 0,
      '10': 'readRuntimePersistentRepairs'
    },
    {
      '1': 'preview_runtime_persistent_repair',
      '3': 151,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PreviewRuntimePersistentRepairRequest',
      '9': 0,
      '10': 'previewRuntimePersistentRepair'
    },
    {
      '1': 'apply_runtime_persistent_repair',
      '3': 152,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ApplyRuntimePersistentRepairRequest',
      '9': 0,
      '10': 'applyRuntimePersistentRepair'
    },
    {
      '1': 'revoke_runtime_persistent_repair',
      '3': 153,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RevokeRuntimePersistentRepairRequest',
      '9': 0,
      '10': 'revokeRuntimePersistentRepair'
    },
    {
      '1': 'set_runtime_persistent_repair_enabled',
      '3': 154,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SetRuntimePersistentRepairEnabledRequest',
      '9': 0,
      '10': 'setRuntimePersistentRepairEnabled'
    },
    {
      '1': 'read_profile_repair_inputs',
      '3': 155,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadProfileRepairInputsRequest',
      '9': 0,
      '10': 'readProfileRepairInputs'
    },
    {
      '1': 'delete_profile_repair_input',
      '3': 156,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DeleteProfileRepairInputRequest',
      '9': 0,
      '10': 'deleteProfileRepairInput'
    },
    {
      '1': 'read_enhancement_grant_choices',
      '3': 157,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadEnhancementGrantChoicesRequest',
      '9': 0,
      '10': 'readEnhancementGrantChoices'
    },
    {
      '1': 'preview_enhancement_grant',
      '3': 158,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PreviewEnhancementGrantRequest',
      '9': 0,
      '10': 'previewEnhancementGrant'
    },
    {
      '1': 'confirm_enhancement_grant',
      '3': 159,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ConfirmEnhancementGrantRequest',
      '9': 0,
      '10': 'confirmEnhancementGrant'
    },
    {
      '1': 'revoke_enhancement_grant',
      '3': 160,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RevokeEnhancementGrantRequest',
      '9': 0,
      '10': 'revokeEnhancementGrant'
    },
    {
      '1': 'read_enhancement_grants',
      '3': 161,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadEnhancementGrantsRequest',
      '9': 0,
      '10': 'readEnhancementGrants'
    },
    {
      '1': 'read_runtime_enhancement_target_cache',
      '3': 162,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuntimeEnhancementTargetCacheRequest',
      '9': 0,
      '10': 'readRuntimeEnhancementTargetCache'
    },
    {
      '1': 'clear_runtime_enhancement_target_cache',
      '3': 163,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ClearRuntimeEnhancementTargetCacheRequest',
      '9': 0,
      '10': 'clearRuntimeEnhancementTargetCache'
    },
    {
      '1': 'restore_runtime_enhancement_target_cache',
      '3': 164,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RestoreRuntimeEnhancementTargetCacheRequest',
      '9': 0,
      '10': 'restoreRuntimeEnhancementTargetCache'
    },
    {
      '1': 'set_runtime_target_transfer_paused',
      '3': 165,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SetRuntimeTargetTransferPausedRequest',
      '9': 0,
      '10': 'setRuntimeTargetTransferPaused'
    },
    {
      '1': 'set_selector_group_selection',
      '3': 166,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SetSelectorGroupSelectionRequest',
      '9': 0,
      '10': 'setSelectorGroupSelection'
    },
    {
      '1': 'read_live_selector_groups',
      '3': 167,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadLiveSelectorGroupsRequest',
      '9': 0,
      '10': 'readLiveSelectorGroups'
    },
    {
      '1': 'recover_runtime_dns',
      '3': 225,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RecoverRuntimeDNSRequest',
      '9': 0,
      '10': 'recoverRuntimeDns'
    },
    {
      '1': 'verify_runtime_target',
      '3': 226,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.VerifyRuntimeTargetRequest',
      '9': 0,
      '10': 'verifyRuntimeTarget'
    },
    {
      '1': 'target_operation_intent',
      '3': 227,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TargetOperationIntentRequest',
      '9': 0,
      '10': 'targetOperationIntent'
    },
    {
      '1': 'clear_runtime_target_evidence',
      '3': 143,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ClearRuntimeTargetEvidenceRequest',
      '9': 0,
      '10': 'clearRuntimeTargetEvidence'
    },
    {
      '1': 'get_profile_lifecycle',
      '3': 134,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.GetProfileLifecycleRequest',
      '9': 0,
      '10': 'getProfileLifecycle'
    },
    {
      '1': 'get_profile_revision',
      '3': 135,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.GetProfileRevisionRequest',
      '9': 0,
      '10': 'getProfileRevision'
    },
    {
      '1': 'preview_profile_update',
      '3': 136,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PreviewProfileUpdateRequest',
      '9': 0,
      '10': 'previewProfileUpdate'
    },
    {
      '1': 'apply_profile_update',
      '3': 137,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ApplyProfileUpdateRequest',
      '9': 0,
      '10': 'applyProfileUpdate'
    },
    {
      '1': 'update_profile_subscription',
      '3': 138,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UpdateProfileSubscriptionRequest',
      '9': 0,
      '10': 'updateProfileSubscription'
    },
    {
      '1': 'get_app_vpn_scope',
      '3': 139,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.GetAppVpnScopeRequest',
      '9': 0,
      '10': 'getAppVpnScope'
    },
    {
      '1': 'update_app_vpn_scope',
      '3': 140,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.UpdateAppVpnScopeRequest',
      '9': 0,
      '10': 'updateAppVpnScope'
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
    {
      '1': 'list_installed_apps',
      '3': 220,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListInstalledAppsRequest',
      '9': 0,
      '10': 'listInstalledApps'
    },
    {
      '1': 'read_rule_draft',
      '3': 221,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuleDraftRequest',
      '9': 0,
      '10': 'readRuleDraft'
    },
    {
      '1': 'write_rule_draft',
      '3': 222,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.WriteRuleDraftRequest',
      '9': 0,
      '10': 'writeRuleDraft'
    },
    {
      '1': 'delete_rule_draft',
      '3': 223,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DeleteRuleDraftRequest',
      '9': 0,
      '10': 'deleteRuleDraft'
    },
    {
      '1': 'fetch_profile_subscription',
      '3': 224,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.FetchProfileSubscriptionRequest',
      '9': 0,
      '10': 'fetchProfileSubscription'
    },
    {
      '1': 'profile_subscription_check_settings',
      '3': 228,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileSubscriptionCheckSettingsRequest',
      '9': 0,
      '10': 'profileSubscriptionCheckSettings'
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
    'BsYW5TbmFwc2hvdFJlcXVlc3RIAFIWYnVpbGRSb3V0ZVBsYW5TbmFwc2hvdBJ3Ch5yZXBvcnRf'
    'cnVudGltZV90YXJnZXRfZXZpZGVuY2UYjQEgASgLMi8ubmV0cGlsb3QudjEuUmVwb3J0UnVudG'
    'ltZVRhcmdldEV2aWRlbmNlUmVxdWVzdEgAUhtyZXBvcnRSdW50aW1lVGFyZ2V0RXZpZGVuY2US'
    'cQoccmVhZF9ydW50aW1lX3RhcmdldF9ldmlkZW5jZRiOASABKAsyLS5uZXRwaWxvdC52MS5SZW'
    'FkUnVudGltZVRhcmdldEV2aWRlbmNlUmVxdWVzdEgAUhlyZWFkUnVudGltZVRhcmdldEV2aWRl'
    'bmNlEm4KG3JlcG9ydF9ydW50aW1lX2Ruc19ldmlkZW5jZRiQASABKAsyLC5uZXRwaWxvdC52MS'
    '5SZXBvcnRSdW50aW1lRE5TRXZpZGVuY2VSZXF1ZXN0SABSGHJlcG9ydFJ1bnRpbWVEbnNFdmlk'
    'ZW5jZRJoChlyZWFkX3J1bnRpbWVfZG5zX2V2aWRlbmNlGJEBIAEoCzIqLm5ldHBpbG90LnYxLl'
    'JlYWRSdW50aW1lRE5TRXZpZGVuY2VSZXF1ZXN0SABSFnJlYWRSdW50aW1lRG5zRXZpZGVuY2US'
    'hAEKI3JlYWRfcnVudGltZV90ZW1wb3JhcnlfdGFyZ2V0X3JvdXRlGJIBIAEoCzIzLm5ldHBpbG'
    '90LnYxLlJlYWRSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVSZXF1ZXN0SABSH3JlYWRSdW50'
    'aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGUSjQEKJnByZXZpZXdfcnVudGltZV90ZW1wb3JhcnlfdG'
    'FyZ2V0X3JvdXRlGJMBIAEoCzI2Lm5ldHBpbG90LnYxLlByZXZpZXdSdW50aW1lVGVtcG9yYXJ5'
    'VGFyZ2V0Um91dGVSZXF1ZXN0SABSInByZXZpZXdSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dG'
    'UShwEKJGFwcGx5X3J1bnRpbWVfdGVtcG9yYXJ5X3RhcmdldF9yb3V0ZRiUASABKAsyNC5uZXRw'
    'aWxvdC52MS5BcHBseVJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRSb3V0ZVJlcXVlc3RIAFIgYXBwbH'
    'lSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGUSigEKJXJldm9rZV9ydW50aW1lX3RlbXBvcmFy'
    'eV90YXJnZXRfcm91dGUYlQEgASgLMjUubmV0cGlsb3QudjEuUmV2b2tlUnVudGltZVRlbXBvcm'
    'FyeVRhcmdldFJvdXRlUmVxdWVzdEgAUiFyZXZva2VSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91'
    'dGUSegofcmVhZF9ydW50aW1lX3BlcnNpc3RlbnRfcmVwYWlycxiWASABKAsyMC5uZXRwaWxvdC'
    '52MS5SZWFkUnVudGltZVBlcnNpc3RlbnRSZXBhaXJzUmVxdWVzdEgAUhxyZWFkUnVudGltZVBl'
    'cnNpc3RlbnRSZXBhaXJzEoABCiFwcmV2aWV3X3J1bnRpbWVfcGVyc2lzdGVudF9yZXBhaXIYlw'
    'EgASgLMjIubmV0cGlsb3QudjEuUHJldmlld1J1bnRpbWVQZXJzaXN0ZW50UmVwYWlyUmVxdWVz'
    'dEgAUh5wcmV2aWV3UnVudGltZVBlcnNpc3RlbnRSZXBhaXISegofYXBwbHlfcnVudGltZV9wZX'
    'JzaXN0ZW50X3JlcGFpchiYASABKAsyMC5uZXRwaWxvdC52MS5BcHBseVJ1bnRpbWVQZXJzaXN0'
    'ZW50UmVwYWlyUmVxdWVzdEgAUhxhcHBseVJ1bnRpbWVQZXJzaXN0ZW50UmVwYWlyEn0KIHJldm'
    '9rZV9ydW50aW1lX3BlcnNpc3RlbnRfcmVwYWlyGJkBIAEoCzIxLm5ldHBpbG90LnYxLlJldm9r'
    'ZVJ1bnRpbWVQZXJzaXN0ZW50UmVwYWlyUmVxdWVzdEgAUh1yZXZva2VSdW50aW1lUGVyc2lzdG'
    'VudFJlcGFpchKKAQolc2V0X3J1bnRpbWVfcGVyc2lzdGVudF9yZXBhaXJfZW5hYmxlZBiaASAB'
    'KAsyNS5uZXRwaWxvdC52MS5TZXRSdW50aW1lUGVyc2lzdGVudFJlcGFpckVuYWJsZWRSZXF1ZX'
    'N0SABSIXNldFJ1bnRpbWVQZXJzaXN0ZW50UmVwYWlyRW5hYmxlZBJrChpyZWFkX3Byb2ZpbGVf'
    'cmVwYWlyX2lucHV0cxibASABKAsyKy5uZXRwaWxvdC52MS5SZWFkUHJvZmlsZVJlcGFpcklucH'
    'V0c1JlcXVlc3RIAFIXcmVhZFByb2ZpbGVSZXBhaXJJbnB1dHMSbgobZGVsZXRlX3Byb2ZpbGVf'
    'cmVwYWlyX2lucHV0GJwBIAEoCzIsLm5ldHBpbG90LnYxLkRlbGV0ZVByb2ZpbGVSZXBhaXJJbn'
    'B1dFJlcXVlc3RIAFIYZGVsZXRlUHJvZmlsZVJlcGFpcklucHV0EncKHnJlYWRfZW5oYW5jZW1l'
    'bnRfZ3JhbnRfY2hvaWNlcxidASABKAsyLy5uZXRwaWxvdC52MS5SZWFkRW5oYW5jZW1lbnRHcm'
    'FudENob2ljZXNSZXF1ZXN0SABSG3JlYWRFbmhhbmNlbWVudEdyYW50Q2hvaWNlcxJqChlwcmV2'
    'aWV3X2VuaGFuY2VtZW50X2dyYW50GJ4BIAEoCzIrLm5ldHBpbG90LnYxLlByZXZpZXdFbmhhbm'
    'NlbWVudEdyYW50UmVxdWVzdEgAUhdwcmV2aWV3RW5oYW5jZW1lbnRHcmFudBJqChljb25maXJt'
    'X2VuaGFuY2VtZW50X2dyYW50GJ8BIAEoCzIrLm5ldHBpbG90LnYxLkNvbmZpcm1FbmhhbmNlbW'
    'VudEdyYW50UmVxdWVzdEgAUhdjb25maXJtRW5oYW5jZW1lbnRHcmFudBJnChhyZXZva2VfZW5o'
    'YW5jZW1lbnRfZ3JhbnQYoAEgASgLMioubmV0cGlsb3QudjEuUmV2b2tlRW5oYW5jZW1lbnRHcm'
    'FudFJlcXVlc3RIAFIWcmV2b2tlRW5oYW5jZW1lbnRHcmFudBJkChdyZWFkX2VuaGFuY2VtZW50'
    'X2dyYW50cxihASABKAsyKS5uZXRwaWxvdC52MS5SZWFkRW5oYW5jZW1lbnRHcmFudHNSZXF1ZX'
    'N0SABSFXJlYWRFbmhhbmNlbWVudEdyYW50cxKKAQolcmVhZF9ydW50aW1lX2VuaGFuY2VtZW50'
    'X3RhcmdldF9jYWNoZRiiASABKAsyNS5uZXRwaWxvdC52MS5SZWFkUnVudGltZUVuaGFuY2VtZW'
    '50VGFyZ2V0Q2FjaGVSZXF1ZXN0SABSIXJlYWRSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNo'
    'ZRKNAQomY2xlYXJfcnVudGltZV9lbmhhbmNlbWVudF90YXJnZXRfY2FjaGUYowEgASgLMjYubm'
    'V0cGlsb3QudjEuQ2xlYXJSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNoZVJlcXVlc3RIAFIi'
    'Y2xlYXJSdW50aW1lRW5oYW5jZW1lbnRUYXJnZXRDYWNoZRKTAQoocmVzdG9yZV9ydW50aW1lX2'
    'VuaGFuY2VtZW50X3RhcmdldF9jYWNoZRikASABKAsyOC5uZXRwaWxvdC52MS5SZXN0b3JlUnVu'
    'dGltZUVuaGFuY2VtZW50VGFyZ2V0Q2FjaGVSZXF1ZXN0SABSJHJlc3RvcmVSdW50aW1lRW5oYW'
    '5jZW1lbnRUYXJnZXRDYWNoZRKBAQoic2V0X3J1bnRpbWVfdGFyZ2V0X3RyYW5zZmVyX3BhdXNl'
    'ZBilASABKAsyMi5uZXRwaWxvdC52MS5TZXRSdW50aW1lVGFyZ2V0VHJhbnNmZXJQYXVzZWRSZX'
    'F1ZXN0SABSHnNldFJ1bnRpbWVUYXJnZXRUcmFuc2ZlclBhdXNlZBJxChxzZXRfc2VsZWN0b3Jf'
    'Z3JvdXBfc2VsZWN0aW9uGKYBIAEoCzItLm5ldHBpbG90LnYxLlNldFNlbGVjdG9yR3JvdXBTZW'
    'xlY3Rpb25SZXF1ZXN0SABSGXNldFNlbGVjdG9yR3JvdXBTZWxlY3Rpb24SaAoZcmVhZF9saXZl'
    'X3NlbGVjdG9yX2dyb3VwcxinASABKAsyKi5uZXRwaWxvdC52MS5SZWFkTGl2ZVNlbGVjdG9yR3'
    'JvdXBzUmVxdWVzdEgAUhZyZWFkTGl2ZVNlbGVjdG9yR3JvdXBzElgKE3JlY292ZXJfcnVudGlt'
    'ZV9kbnMY4QEgASgLMiUubmV0cGlsb3QudjEuUmVjb3ZlclJ1bnRpbWVETlNSZXF1ZXN0SABSEX'
    'JlY292ZXJSdW50aW1lRG5zEl4KFXZlcmlmeV9ydW50aW1lX3RhcmdldBjiASABKAsyJy5uZXRw'
    'aWxvdC52MS5WZXJpZnlSdW50aW1lVGFyZ2V0UmVxdWVzdEgAUhN2ZXJpZnlSdW50aW1lVGFyZ2'
    'V0EmQKF3RhcmdldF9vcGVyYXRpb25faW50ZW50GOMBIAEoCzIpLm5ldHBpbG90LnYxLlRhcmdl'
    'dE9wZXJhdGlvbkludGVudFJlcXVlc3RIAFIVdGFyZ2V0T3BlcmF0aW9uSW50ZW50EnQKHWNsZW'
    'FyX3J1bnRpbWVfdGFyZ2V0X2V2aWRlbmNlGI8BIAEoCzIuLm5ldHBpbG90LnYxLkNsZWFyUnVu'
    'dGltZVRhcmdldEV2aWRlbmNlUmVxdWVzdEgAUhpjbGVhclJ1bnRpbWVUYXJnZXRFdmlkZW5jZR'
    'JeChVnZXRfcHJvZmlsZV9saWZlY3ljbGUYhgEgASgLMicubmV0cGlsb3QudjEuR2V0UHJvZmls'
    'ZUxpZmVjeWNsZVJlcXVlc3RIAFITZ2V0UHJvZmlsZUxpZmVjeWNsZRJbChRnZXRfcHJvZmlsZV'
    '9yZXZpc2lvbhiHASABKAsyJi5uZXRwaWxvdC52MS5HZXRQcm9maWxlUmV2aXNpb25SZXF1ZXN0'
    'SABSEmdldFByb2ZpbGVSZXZpc2lvbhJhChZwcmV2aWV3X3Byb2ZpbGVfdXBkYXRlGIgBIAEoCz'
    'IoLm5ldHBpbG90LnYxLlByZXZpZXdQcm9maWxlVXBkYXRlUmVxdWVzdEgAUhRwcmV2aWV3UHJv'
    'ZmlsZVVwZGF0ZRJbChRhcHBseV9wcm9maWxlX3VwZGF0ZRiJASABKAsyJi5uZXRwaWxvdC52MS'
    '5BcHBseVByb2ZpbGVVcGRhdGVSZXF1ZXN0SABSEmFwcGx5UHJvZmlsZVVwZGF0ZRJwCht1cGRh'
    'dGVfcHJvZmlsZV9zdWJzY3JpcHRpb24YigEgASgLMi0ubmV0cGlsb3QudjEuVXBkYXRlUHJvZm'
    'lsZVN1YnNjcmlwdGlvblJlcXVlc3RIAFIZdXBkYXRlUHJvZmlsZVN1YnNjcmlwdGlvbhJQChFn'
    'ZXRfYXBwX3Zwbl9zY29wZRiLASABKAsyIi5uZXRwaWxvdC52MS5HZXRBcHBWcG5TY29wZVJlcX'
    'Vlc3RIAFIOZ2V0QXBwVnBuU2NvcGUSWQoUdXBkYXRlX2FwcF92cG5fc2NvcGUYjAEgASgLMiUu'
    'bmV0cGlsb3QudjEuVXBkYXRlQXBwVnBuU2NvcGVSZXF1ZXN0SABSEXVwZGF0ZUFwcFZwblNjb3'
    'BlElgKE3JlcG9ydF91aV9oZWFydGJlYXQYyAEgASgLMiUubmV0cGlsb3QudjEuUmVwb3J0VWlI'
    'ZWFydGJlYXRSZXF1ZXN0SABSEXJlcG9ydFVpSGVhcnRiZWF0ElwKFXJlcG9ydF91aV9zZXNzaW'
    '9uX2VuZBjJASABKAsyJi5uZXRwaWxvdC52MS5SZXBvcnRVaVNlc3Npb25FbmRSZXF1ZXN0SABS'
    'EnJlcG9ydFVpU2Vzc2lvbkVuZBJCCgtwcm9iZV9wYXRocxjKASABKAsyHi5uZXRwaWxvdC52MS'
    '5Qcm9iZVBhdGhzUmVxdWVzdEgAUgpwcm9iZVBhdGhzElgKE2xvYWRfdWlfcHJlZmVyZW5jZXMY'
    'ywEgASgLMiUubmV0cGlsb3QudjEuTG9hZFVpUHJlZmVyZW5jZXNSZXF1ZXN0SABSEWxvYWRVaV'
    'ByZWZlcmVuY2VzEl4KFXVwZGF0ZV91aV9wcmVmZXJlbmNlcxjMASABKAsyJy5uZXRwaWxvdC52'
    'MS5VcGRhdGVVaVByZWZlcmVuY2VzUmVxdWVzdEgAUhN1cGRhdGVVaVByZWZlcmVuY2VzEmcKGG'
    'FwcGx5X3R1bm5lbF9wcmVmZXJlbmNlcxjNASABKAsyKi5uZXRwaWxvdC52MS5BcHBseVR1bm5l'
    'bFByZWZlcmVuY2VzUmVxdWVzdEgAUhZhcHBseVR1bm5lbFByZWZlcmVuY2VzEoABCiJnZXRfbm'
    '90aWZpY2F0aW9uX3Blcm1pc3Npb25fc3RhdHVzGM4BIAEoCzIwLm5ldHBpbG90LnYxLk5vdGlm'
    'aWNhdGlvblBlcm1pc3Npb25TdGF0dXNSZXF1ZXN0SABSH2dldE5vdGlmaWNhdGlvblBlcm1pc3'
    'Npb25TdGF0dXMSeQoeZW5zdXJlX25vdGlmaWNhdGlvbl9wZXJtaXNzaW9uGM8BIAEoCzIwLm5l'
    'dHBpbG90LnYxLkVuc3VyZU5vdGlmaWNhdGlvblBlcm1pc3Npb25SZXF1ZXN0SABSHGVuc3VyZU'
    '5vdGlmaWNhdGlvblBlcm1pc3Npb24STwoRb3Blbl9hcHBfc2V0dGluZ3MY0AEgASgLMiAubmV0'
    'cGlsb3QudjEuT3BlblNldHRpbmdzUmVxdWVzdEgAUg9vcGVuQXBwU2V0dGluZ3MSdQoib3Blbl'
    '9iYXR0ZXJ5X29wdGltaXphdGlvbl9zZXR0aW5ncxjRASABKAsyJS5uZXRwaWxvdC52MS5EZWZl'
    'cnJlZE9wZXJhdGlvblJlcXVlc3RIAFIfb3BlbkJhdHRlcnlPcHRpbWl6YXRpb25TZXR0aW5ncx'
    'JXChJleHBvcnRfZGlhZ25vc3RpY3MY0gEgASgLMiUubmV0cGlsb3QudjEuRXhwb3J0RGlhZ25v'
    'c3RpY3NSZXF1ZXN0SABSEWV4cG9ydERpYWdub3N0aWNzElIKEXBpY2tfcHJvZmlsZV9maWxlGN'
    'MBIAEoCzIjLm5ldHBpbG90LnYxLlBpY2tQcm9maWxlRmlsZVJlcXVlc3RIAFIPcGlja1Byb2Zp'
    'bGVGaWxlEkUKDHN0YXJ0X3R1bm5lbBjUASABKAsyHy5uZXRwaWxvdC52MS5TdGFydFR1bm5lbF'
    'JlcXVlc3RIAFILc3RhcnRUdW5uZWwSQgoLc3RvcF90dW5uZWwY1QEgASgLMh4ubmV0cGlsb3Qu'
    'djEuU3RvcFR1bm5lbFJlcXVlc3RIAFIKc3RvcFR1bm5lbBJPChFnZXRfdHVubmVsX3N0YXR1cx'
    'jWASABKAsyIC5uZXRwaWxvdC52MS5UdW5uZWxTdGF0dXNSZXF1ZXN0SABSD2dldFR1bm5lbFN0'
    'YXR1cxJhChZyZWNvdmVyX3R1bm5lbF9zZXNzaW9uGNcBIAEoCzIoLm5ldHBpbG90LnYxLlJlY2'
    '92ZXJUdW5uZWxTZXNzaW9uUmVxdWVzdEgAUhRyZWNvdmVyVHVubmVsU2Vzc2lvbhJVChJxdWVy'
    'eV9ob3N0X2NvbW1hbmQY2AEgASgLMiQubmV0cGlsb3QudjEuUXVlcnlIb3N0Q29tbWFuZFJlcX'
    'Vlc3RIAFIQcXVlcnlIb3N0Q29tbWFuZBJVChJsaXN0X2hvc3RfY29tbWFuZHMY2QEgASgLMiQu'
    'bmV0cGlsb3QudjEuTGlzdEhvc3RDb21tYW5kc1JlcXVlc3RIAFIQbGlzdEhvc3RDb21tYW5kcx'
    'JYChRnZXRfaG9zdF9kaWFnbm9zdGljcxjaASABKAsyIy5uZXRwaWxvdC52MS5Ib3N0RGlhZ25v'
    'c3RpY3NSZXF1ZXN0SABSEmdldEhvc3REaWFnbm9zdGljcxJPChFnZXRfaG9zdF9zbmFwc2hvdB'
    'jbASABKAsyIC5uZXRwaWxvdC52MS5Ib3N0U25hcHNob3RSZXF1ZXN0SABSD2dldEhvc3RTbmFw'
    'c2hvdBJYChNsaXN0X2luc3RhbGxlZF9hcHBzGNwBIAEoCzIlLm5ldHBpbG90LnYxLkxpc3RJbn'
    'N0YWxsZWRBcHBzUmVxdWVzdEgAUhFsaXN0SW5zdGFsbGVkQXBwcxJMCg9yZWFkX3J1bGVfZHJh'
    'ZnQY3QEgASgLMiEubmV0cGlsb3QudjEuUmVhZFJ1bGVEcmFmdFJlcXVlc3RIAFINcmVhZFJ1bG'
    'VEcmFmdBJPChB3cml0ZV9ydWxlX2RyYWZ0GN4BIAEoCzIiLm5ldHBpbG90LnYxLldyaXRlUnVs'
    'ZURyYWZ0UmVxdWVzdEgAUg53cml0ZVJ1bGVEcmFmdBJSChFkZWxldGVfcnVsZV9kcmFmdBjfAS'
    'ABKAsyIy5uZXRwaWxvdC52MS5EZWxldGVSdWxlRHJhZnRSZXF1ZXN0SABSD2RlbGV0ZVJ1bGVE'
    'cmFmdBJtChpmZXRjaF9wcm9maWxlX3N1YnNjcmlwdGlvbhjgASABKAsyLC5uZXRwaWxvdC52MS'
    '5GZXRjaFByb2ZpbGVTdWJzY3JpcHRpb25SZXF1ZXN0SABSGGZldGNoUHJvZmlsZVN1YnNjcmlw'
    'dGlvbhKGAQojcHJvZmlsZV9zdWJzY3JpcHRpb25fY2hlY2tfc2V0dGluZ3MY5AEgASgLMjQubm'
    'V0cGlsb3QudjEuUHJvZmlsZVN1YnNjcmlwdGlvbkNoZWNrU2V0dGluZ3NSZXF1ZXN0SABSIHBy'
    'b2ZpbGVTdWJzY3JpcHRpb25DaGVja1NldHRpbmdzQgsKCW9wZXJhdGlvbg==');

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
      '1': 'report_runtime_target_evidence',
      '3': 141,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportRuntimeTargetEvidenceResponse',
      '9': 0,
      '10': 'reportRuntimeTargetEvidence'
    },
    {
      '1': 'read_runtime_target_evidence',
      '3': 142,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuntimeTargetEvidenceResponse',
      '9': 0,
      '10': 'readRuntimeTargetEvidence'
    },
    {
      '1': 'report_runtime_dns_evidence',
      '3': 144,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReportRuntimeDNSEvidenceResponse',
      '9': 0,
      '10': 'reportRuntimeDnsEvidence'
    },
    {
      '1': 'read_runtime_dns_evidence',
      '3': 145,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuntimeDNSEvidenceResponse',
      '9': 0,
      '10': 'readRuntimeDnsEvidence'
    },
    {
      '1': 'read_runtime_temporary_target_route',
      '3': 146,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuntimeTemporaryTargetRouteResponse',
      '9': 0,
      '10': 'readRuntimeTemporaryTargetRoute'
    },
    {
      '1': 'preview_runtime_temporary_target_route',
      '3': 147,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PreviewRuntimeTemporaryTargetRouteResponse',
      '9': 0,
      '10': 'previewRuntimeTemporaryTargetRoute'
    },
    {
      '1': 'apply_runtime_temporary_target_route',
      '3': 148,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteMutationResponse',
      '9': 0,
      '10': 'applyRuntimeTemporaryTargetRoute'
    },
    {
      '1': 'revoke_runtime_temporary_target_route',
      '3': 149,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTemporaryTargetRouteMutationResponse',
      '9': 0,
      '10': 'revokeRuntimeTemporaryTargetRoute'
    },
    {
      '1': 'read_runtime_persistent_repairs',
      '3': 150,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuntimePersistentRepairsResponse',
      '9': 0,
      '10': 'readRuntimePersistentRepairs'
    },
    {
      '1': 'preview_runtime_persistent_repair',
      '3': 151,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PreviewRuntimePersistentRepairResponse',
      '9': 0,
      '10': 'previewRuntimePersistentRepair'
    },
    {
      '1': 'apply_runtime_persistent_repair',
      '3': 152,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairMutationResponse',
      '9': 0,
      '10': 'applyRuntimePersistentRepair'
    },
    {
      '1': 'revoke_runtime_persistent_repair',
      '3': 153,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairMutationResponse',
      '9': 0,
      '10': 'revokeRuntimePersistentRepair'
    },
    {
      '1': 'set_runtime_persistent_repair_enabled',
      '3': 154,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimePersistentRepairMutationResponse',
      '9': 0,
      '10': 'setRuntimePersistentRepairEnabled'
    },
    {
      '1': 'read_profile_repair_inputs',
      '3': 155,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadProfileRepairInputsResponse',
      '9': 0,
      '10': 'readProfileRepairInputs'
    },
    {
      '1': 'delete_profile_repair_input',
      '3': 156,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeMutationResponse',
      '9': 0,
      '10': 'deleteProfileRepairInput'
    },
    {
      '1': 'read_enhancement_grant_choices',
      '3': 157,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadEnhancementGrantChoicesResponse',
      '9': 0,
      '10': 'readEnhancementGrantChoices'
    },
    {
      '1': 'preview_enhancement_grant',
      '3': 158,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PreviewEnhancementGrantResponse',
      '9': 0,
      '10': 'previewEnhancementGrant'
    },
    {
      '1': 'confirm_enhancement_grant',
      '3': 159,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantMutationResponse',
      '9': 0,
      '10': 'confirmEnhancementGrant'
    },
    {
      '1': 'revoke_enhancement_grant',
      '3': 160,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.EnhancementGrantMutationResponse',
      '9': 0,
      '10': 'revokeEnhancementGrant'
    },
    {
      '1': 'read_enhancement_grants',
      '3': 161,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadEnhancementGrantsResponse',
      '9': 0,
      '10': 'readEnhancementGrants'
    },
    {
      '1': 'read_runtime_enhancement_target_cache',
      '3': 162,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuntimeEnhancementTargetCacheResponse',
      '9': 0,
      '10': 'readRuntimeEnhancementTargetCache'
    },
    {
      '1': 'clear_runtime_enhancement_target_cache',
      '3': 163,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCacheMutationResponse',
      '9': 0,
      '10': 'clearRuntimeEnhancementTargetCache'
    },
    {
      '1': 'restore_runtime_enhancement_target_cache',
      '3': 164,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeEnhancementTargetCacheMutationResponse',
      '9': 0,
      '10': 'restoreRuntimeEnhancementTargetCache'
    },
    {
      '1': 'set_runtime_target_transfer_paused',
      '3': 165,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeTargetTransferControlMutationResponse',
      '9': 0,
      '10': 'setRuntimeTargetTransferPaused'
    },
    {
      '1': 'set_selector_group_selection',
      '3': 166,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.SetSelectorGroupSelectionResponse',
      '9': 0,
      '10': 'setSelectorGroupSelection'
    },
    {
      '1': 'read_live_selector_groups',
      '3': 167,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadLiveSelectorGroupsResponse',
      '9': 0,
      '10': 'readLiveSelectorGroups'
    },
    {
      '1': 'recover_runtime_dns',
      '3': 225,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RecoverRuntimeDNSResponse',
      '9': 0,
      '10': 'recoverRuntimeDns'
    },
    {
      '1': 'verify_runtime_target',
      '3': 226,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.VerifyRuntimeTargetResponse',
      '9': 0,
      '10': 'verifyRuntimeTarget'
    },
    {
      '1': 'target_operation_intent',
      '3': 227,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.TargetOperationIntentResponse',
      '9': 0,
      '10': 'targetOperationIntent'
    },
    {
      '1': 'clear_runtime_target_evidence',
      '3': 143,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ClearRuntimeTargetEvidenceResponse',
      '9': 0,
      '10': 'clearRuntimeTargetEvidence'
    },
    {
      '1': 'get_profile_lifecycle',
      '3': 134,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.GetProfileLifecycleResponse',
      '9': 0,
      '10': 'getProfileLifecycle'
    },
    {
      '1': 'get_profile_revision',
      '3': 135,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.GetProfileRevisionResponse',
      '9': 0,
      '10': 'getProfileRevision'
    },
    {
      '1': 'preview_profile_update',
      '3': 136,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.PreviewProfileUpdateResponse',
      '9': 0,
      '10': 'previewProfileUpdate'
    },
    {
      '1': 'apply_profile_update',
      '3': 137,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeMutationResponse',
      '9': 0,
      '10': 'applyProfileUpdate'
    },
    {
      '1': 'update_profile_subscription',
      '3': 138,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeMutationResponse',
      '9': 0,
      '10': 'updateProfileSubscription'
    },
    {
      '1': 'get_app_vpn_scope',
      '3': 139,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.GetAppVpnScopeResponse',
      '9': 0,
      '10': 'getAppVpnScope'
    },
    {
      '1': 'update_app_vpn_scope',
      '3': 140,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.RuntimeMutationResponse',
      '9': 0,
      '10': 'updateAppVpnScope'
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
    {
      '1': 'list_installed_apps',
      '3': 220,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ListInstalledAppsResponse',
      '9': 0,
      '10': 'listInstalledApps'
    },
    {
      '1': 'read_rule_draft',
      '3': 221,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ReadRuleDraftResponse',
      '9': 0,
      '10': 'readRuleDraft'
    },
    {
      '1': 'write_rule_draft',
      '3': 222,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.WriteRuleDraftResponse',
      '9': 0,
      '10': 'writeRuleDraft'
    },
    {
      '1': 'delete_rule_draft',
      '3': 223,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.DeleteRuleDraftResponse',
      '9': 0,
      '10': 'deleteRuleDraft'
    },
    {
      '1': 'fetch_profile_subscription',
      '3': 224,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.FetchProfileSubscriptionResponse',
      '9': 0,
      '10': 'fetchProfileSubscription'
    },
    {
      '1': 'profile_subscription_check_settings',
      '3': 228,
      '4': 1,
      '5': 11,
      '6': '.netpilot.v1.ProfileSubscriptionCheckSettingsResponse',
      '9': 0,
      '10': 'profileSubscriptionCheckSettings'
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
    'U25hcHNob3QSeAoecmVwb3J0X3J1bnRpbWVfdGFyZ2V0X2V2aWRlbmNlGI0BIAEoCzIwLm5ldH'
    'BpbG90LnYxLlJlcG9ydFJ1bnRpbWVUYXJnZXRFdmlkZW5jZVJlc3BvbnNlSABSG3JlcG9ydFJ1'
    'bnRpbWVUYXJnZXRFdmlkZW5jZRJyChxyZWFkX3J1bnRpbWVfdGFyZ2V0X2V2aWRlbmNlGI4BIA'
    'EoCzIuLm5ldHBpbG90LnYxLlJlYWRSdW50aW1lVGFyZ2V0RXZpZGVuY2VSZXNwb25zZUgAUhly'
    'ZWFkUnVudGltZVRhcmdldEV2aWRlbmNlEm8KG3JlcG9ydF9ydW50aW1lX2Ruc19ldmlkZW5jZR'
    'iQASABKAsyLS5uZXRwaWxvdC52MS5SZXBvcnRSdW50aW1lRE5TRXZpZGVuY2VSZXNwb25zZUgA'
    'UhhyZXBvcnRSdW50aW1lRG5zRXZpZGVuY2USaQoZcmVhZF9ydW50aW1lX2Ruc19ldmlkZW5jZR'
    'iRASABKAsyKy5uZXRwaWxvdC52MS5SZWFkUnVudGltZUROU0V2aWRlbmNlUmVzcG9uc2VIAFIW'
    'cmVhZFJ1bnRpbWVEbnNFdmlkZW5jZRKFAQojcmVhZF9ydW50aW1lX3RlbXBvcmFyeV90YXJnZX'
    'Rfcm91dGUYkgEgASgLMjQubmV0cGlsb3QudjEuUmVhZFJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRS'
    'b3V0ZVJlc3BvbnNlSABSH3JlYWRSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGUSjgEKJnByZX'
    'ZpZXdfcnVudGltZV90ZW1wb3JhcnlfdGFyZ2V0X3JvdXRlGJMBIAEoCzI3Lm5ldHBpbG90LnYx'
    'LlByZXZpZXdSdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVSZXNwb25zZUgAUiJwcmV2aWV3Un'
    'VudGltZVRlbXBvcmFyeVRhcmdldFJvdXRlEosBCiRhcHBseV9ydW50aW1lX3RlbXBvcmFyeV90'
    'YXJnZXRfcm91dGUYlAEgASgLMjgubmV0cGlsb3QudjEuUnVudGltZVRlbXBvcmFyeVRhcmdldF'
    'JvdXRlTXV0YXRpb25SZXNwb25zZUgAUiBhcHBseVJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRSb3V0'
    'ZRKNAQolcmV2b2tlX3J1bnRpbWVfdGVtcG9yYXJ5X3RhcmdldF9yb3V0ZRiVASABKAsyOC5uZX'
    'RwaWxvdC52MS5SdW50aW1lVGVtcG9yYXJ5VGFyZ2V0Um91dGVNdXRhdGlvblJlc3BvbnNlSABS'
    'IXJldm9rZVJ1bnRpbWVUZW1wb3JhcnlUYXJnZXRSb3V0ZRJ7Ch9yZWFkX3J1bnRpbWVfcGVyc2'
    'lzdGVudF9yZXBhaXJzGJYBIAEoCzIxLm5ldHBpbG90LnYxLlJlYWRSdW50aW1lUGVyc2lzdGVu'
    'dFJlcGFpcnNSZXNwb25zZUgAUhxyZWFkUnVudGltZVBlcnNpc3RlbnRSZXBhaXJzEoEBCiFwcm'
    'V2aWV3X3J1bnRpbWVfcGVyc2lzdGVudF9yZXBhaXIYlwEgASgLMjMubmV0cGlsb3QudjEuUHJl'
    'dmlld1J1bnRpbWVQZXJzaXN0ZW50UmVwYWlyUmVzcG9uc2VIAFIecHJldmlld1J1bnRpbWVQZX'
    'JzaXN0ZW50UmVwYWlyEn4KH2FwcGx5X3J1bnRpbWVfcGVyc2lzdGVudF9yZXBhaXIYmAEgASgL'
    'MjQubmV0cGlsb3QudjEuUnVudGltZVBlcnNpc3RlbnRSZXBhaXJNdXRhdGlvblJlc3BvbnNlSA'
    'BSHGFwcGx5UnVudGltZVBlcnNpc3RlbnRSZXBhaXISgAEKIHJldm9rZV9ydW50aW1lX3BlcnNp'
    'c3RlbnRfcmVwYWlyGJkBIAEoCzI0Lm5ldHBpbG90LnYxLlJ1bnRpbWVQZXJzaXN0ZW50UmVwYW'
    'lyTXV0YXRpb25SZXNwb25zZUgAUh1yZXZva2VSdW50aW1lUGVyc2lzdGVudFJlcGFpchKJAQol'
    'c2V0X3J1bnRpbWVfcGVyc2lzdGVudF9yZXBhaXJfZW5hYmxlZBiaASABKAsyNC5uZXRwaWxvdC'
    '52MS5SdW50aW1lUGVyc2lzdGVudFJlcGFpck11dGF0aW9uUmVzcG9uc2VIAFIhc2V0UnVudGlt'
    'ZVBlcnNpc3RlbnRSZXBhaXJFbmFibGVkEmwKGnJlYWRfcHJvZmlsZV9yZXBhaXJfaW5wdXRzGJ'
    'sBIAEoCzIsLm5ldHBpbG90LnYxLlJlYWRQcm9maWxlUmVwYWlySW5wdXRzUmVzcG9uc2VIAFIX'
    'cmVhZFByb2ZpbGVSZXBhaXJJbnB1dHMSZgobZGVsZXRlX3Byb2ZpbGVfcmVwYWlyX2lucHV0GJ'
    'wBIAEoCzIkLm5ldHBpbG90LnYxLlJ1bnRpbWVNdXRhdGlvblJlc3BvbnNlSABSGGRlbGV0ZVBy'
    'b2ZpbGVSZXBhaXJJbnB1dBJ4Ch5yZWFkX2VuaGFuY2VtZW50X2dyYW50X2Nob2ljZXMYnQEgAS'
    'gLMjAubmV0cGlsb3QudjEuUmVhZEVuaGFuY2VtZW50R3JhbnRDaG9pY2VzUmVzcG9uc2VIAFIb'
    'cmVhZEVuaGFuY2VtZW50R3JhbnRDaG9pY2VzEmsKGXByZXZpZXdfZW5oYW5jZW1lbnRfZ3Jhbn'
    'QYngEgASgLMiwubmV0cGlsb3QudjEuUHJldmlld0VuaGFuY2VtZW50R3JhbnRSZXNwb25zZUgA'
    'UhdwcmV2aWV3RW5oYW5jZW1lbnRHcmFudBJsChljb25maXJtX2VuaGFuY2VtZW50X2dyYW50GJ'
    '8BIAEoCzItLm5ldHBpbG90LnYxLkVuaGFuY2VtZW50R3JhbnRNdXRhdGlvblJlc3BvbnNlSABS'
    'F2NvbmZpcm1FbmhhbmNlbWVudEdyYW50EmoKGHJldm9rZV9lbmhhbmNlbWVudF9ncmFudBigAS'
    'ABKAsyLS5uZXRwaWxvdC52MS5FbmhhbmNlbWVudEdyYW50TXV0YXRpb25SZXNwb25zZUgAUhZy'
    'ZXZva2VFbmhhbmNlbWVudEdyYW50EmUKF3JlYWRfZW5oYW5jZW1lbnRfZ3JhbnRzGKEBIAEoCz'
    'IqLm5ldHBpbG90LnYxLlJlYWRFbmhhbmNlbWVudEdyYW50c1Jlc3BvbnNlSABSFXJlYWRFbmhh'
    'bmNlbWVudEdyYW50cxKLAQolcmVhZF9ydW50aW1lX2VuaGFuY2VtZW50X3RhcmdldF9jYWNoZR'
    'iiASABKAsyNi5uZXRwaWxvdC52MS5SZWFkUnVudGltZUVuaGFuY2VtZW50VGFyZ2V0Q2FjaGVS'
    'ZXNwb25zZUgAUiFyZWFkUnVudGltZUVuaGFuY2VtZW50VGFyZ2V0Q2FjaGUSkQEKJmNsZWFyX3'
    'J1bnRpbWVfZW5oYW5jZW1lbnRfdGFyZ2V0X2NhY2hlGKMBIAEoCzI6Lm5ldHBpbG90LnYxLlJ1'
    'bnRpbWVFbmhhbmNlbWVudFRhcmdldENhY2hlTXV0YXRpb25SZXNwb25zZUgAUiJjbGVhclJ1bn'
    'RpbWVFbmhhbmNlbWVudFRhcmdldENhY2hlEpUBCihyZXN0b3JlX3J1bnRpbWVfZW5oYW5jZW1l'
    'bnRfdGFyZ2V0X2NhY2hlGKQBIAEoCzI6Lm5ldHBpbG90LnYxLlJ1bnRpbWVFbmhhbmNlbWVudF'
    'RhcmdldENhY2hlTXV0YXRpb25SZXNwb25zZUgAUiRyZXN0b3JlUnVudGltZUVuaGFuY2VtZW50'
    'VGFyZ2V0Q2FjaGUSiAEKInNldF9ydW50aW1lX3RhcmdldF90cmFuc2Zlcl9wYXVzZWQYpQEgAS'
    'gLMjkubmV0cGlsb3QudjEuUnVudGltZVRhcmdldFRyYW5zZmVyQ29udHJvbE11dGF0aW9uUmVz'
    'cG9uc2VIAFIec2V0UnVudGltZVRhcmdldFRyYW5zZmVyUGF1c2VkEnIKHHNldF9zZWxlY3Rvcl'
    '9ncm91cF9zZWxlY3Rpb24YpgEgASgLMi4ubmV0cGlsb3QudjEuU2V0U2VsZWN0b3JHcm91cFNl'
    'bGVjdGlvblJlc3BvbnNlSABSGXNldFNlbGVjdG9yR3JvdXBTZWxlY3Rpb24SaQoZcmVhZF9saX'
    'ZlX3NlbGVjdG9yX2dyb3VwcxinASABKAsyKy5uZXRwaWxvdC52MS5SZWFkTGl2ZVNlbGVjdG9y'
    'R3JvdXBzUmVzcG9uc2VIAFIWcmVhZExpdmVTZWxlY3Rvckdyb3VwcxJZChNyZWNvdmVyX3J1bn'
    'RpbWVfZG5zGOEBIAEoCzImLm5ldHBpbG90LnYxLlJlY292ZXJSdW50aW1lRE5TUmVzcG9uc2VI'
    'AFIRcmVjb3ZlclJ1bnRpbWVEbnMSXwoVdmVyaWZ5X3J1bnRpbWVfdGFyZ2V0GOIBIAEoCzIoLm'
    '5ldHBpbG90LnYxLlZlcmlmeVJ1bnRpbWVUYXJnZXRSZXNwb25zZUgAUhN2ZXJpZnlSdW50aW1l'
    'VGFyZ2V0EmUKF3RhcmdldF9vcGVyYXRpb25faW50ZW50GOMBIAEoCzIqLm5ldHBpbG90LnYxLl'
    'RhcmdldE9wZXJhdGlvbkludGVudFJlc3BvbnNlSABSFXRhcmdldE9wZXJhdGlvbkludGVudBJ1'
    'Ch1jbGVhcl9ydW50aW1lX3RhcmdldF9ldmlkZW5jZRiPASABKAsyLy5uZXRwaWxvdC52MS5DbG'
    'VhclJ1bnRpbWVUYXJnZXRFdmlkZW5jZVJlc3BvbnNlSABSGmNsZWFyUnVudGltZVRhcmdldEV2'
    'aWRlbmNlEl8KFWdldF9wcm9maWxlX2xpZmVjeWNsZRiGASABKAsyKC5uZXRwaWxvdC52MS5HZX'
    'RQcm9maWxlTGlmZWN5Y2xlUmVzcG9uc2VIAFITZ2V0UHJvZmlsZUxpZmVjeWNsZRJcChRnZXRf'
    'cHJvZmlsZV9yZXZpc2lvbhiHASABKAsyJy5uZXRwaWxvdC52MS5HZXRQcm9maWxlUmV2aXNpb2'
    '5SZXNwb25zZUgAUhJnZXRQcm9maWxlUmV2aXNpb24SYgoWcHJldmlld19wcm9maWxlX3VwZGF0'
    'ZRiIASABKAsyKS5uZXRwaWxvdC52MS5QcmV2aWV3UHJvZmlsZVVwZGF0ZVJlc3BvbnNlSABSFH'
    'ByZXZpZXdQcm9maWxlVXBkYXRlElkKFGFwcGx5X3Byb2ZpbGVfdXBkYXRlGIkBIAEoCzIkLm5l'
    'dHBpbG90LnYxLlJ1bnRpbWVNdXRhdGlvblJlc3BvbnNlSABSEmFwcGx5UHJvZmlsZVVwZGF0ZR'
    'JnCht1cGRhdGVfcHJvZmlsZV9zdWJzY3JpcHRpb24YigEgASgLMiQubmV0cGlsb3QudjEuUnVu'
    'dGltZU11dGF0aW9uUmVzcG9uc2VIAFIZdXBkYXRlUHJvZmlsZVN1YnNjcmlwdGlvbhJRChFnZX'
    'RfYXBwX3Zwbl9zY29wZRiLASABKAsyIy5uZXRwaWxvdC52MS5HZXRBcHBWcG5TY29wZVJlc3Bv'
    'bnNlSABSDmdldEFwcFZwblNjb3BlElgKFHVwZGF0ZV9hcHBfdnBuX3Njb3BlGIwBIAEoCzIkLm'
    '5ldHBpbG90LnYxLlJ1bnRpbWVNdXRhdGlvblJlc3BvbnNlSABSEXVwZGF0ZUFwcFZwblNjb3Bl'
    'ElkKE3JlcG9ydF91aV9oZWFydGJlYXQYyAEgASgLMiYubmV0cGlsb3QudjEuUmVwb3J0VWlIZW'
    'FydGJlYXRSZXNwb25zZUgAUhFyZXBvcnRVaUhlYXJ0YmVhdBJdChVyZXBvcnRfdWlfc2Vzc2lv'
    'bl9lbmQYyQEgASgLMicubmV0cGlsb3QudjEuUmVwb3J0VWlTZXNzaW9uRW5kUmVzcG9uc2VIAF'
    'IScmVwb3J0VWlTZXNzaW9uRW5kEkMKC3Byb2JlX3BhdGhzGMoBIAEoCzIfLm5ldHBpbG90LnYx'
    'LlByb2JlUGF0aHNSZXNwb25zZUgAUgpwcm9iZVBhdGhzElkKE2xvYWRfdWlfcHJlZmVyZW5jZX'
    'MYywEgASgLMiYubmV0cGlsb3QudjEuTG9hZFVpUHJlZmVyZW5jZXNSZXNwb25zZUgAUhFsb2Fk'
    'VWlQcmVmZXJlbmNlcxJfChV1cGRhdGVfdWlfcHJlZmVyZW5jZXMYzAEgASgLMigubmV0cGlsb3'
    'QudjEuVXBkYXRlVWlQcmVmZXJlbmNlc1Jlc3BvbnNlSABSE3VwZGF0ZVVpUHJlZmVyZW5jZXMS'
    'aAoYYXBwbHlfdHVubmVsX3ByZWZlcmVuY2VzGM0BIAEoCzIrLm5ldHBpbG90LnYxLkFwcGx5VH'
    'VubmVsUHJlZmVyZW5jZXNSZXNwb25zZUgAUhZhcHBseVR1bm5lbFByZWZlcmVuY2VzEoEBCiJn'
    'ZXRfbm90aWZpY2F0aW9uX3Blcm1pc3Npb25fc3RhdHVzGM4BIAEoCzIxLm5ldHBpbG90LnYxLk'
    '5vdGlmaWNhdGlvblBlcm1pc3Npb25TdGF0dXNSZXNwb25zZUgAUh9nZXROb3RpZmljYXRpb25Q'
    'ZXJtaXNzaW9uU3RhdHVzEnoKHmVuc3VyZV9ub3RpZmljYXRpb25fcGVybWlzc2lvbhjPASABKA'
    'syMS5uZXRwaWxvdC52MS5FbnN1cmVOb3RpZmljYXRpb25QZXJtaXNzaW9uUmVzcG9uc2VIAFIc'
    'ZW5zdXJlTm90aWZpY2F0aW9uUGVybWlzc2lvbhJQChFvcGVuX2FwcF9zZXR0aW5ncxjQASABKA'
    'syIS5uZXRwaWxvdC52MS5PcGVuU2V0dGluZ3NSZXNwb25zZUgAUg9vcGVuQXBwU2V0dGluZ3MS'
    'dgoib3Blbl9iYXR0ZXJ5X29wdGltaXphdGlvbl9zZXR0aW5ncxjRASABKAsyJi5uZXRwaWxvdC'
    '52MS5EZWZlcnJlZE9wZXJhdGlvblJlc3BvbnNlSABSH29wZW5CYXR0ZXJ5T3B0aW1pemF0aW9u'
    'U2V0dGluZ3MSWAoSZXhwb3J0X2RpYWdub3N0aWNzGNIBIAEoCzImLm5ldHBpbG90LnYxLkV4cG'
    '9ydERpYWdub3N0aWNzUmVzcG9uc2VIAFIRZXhwb3J0RGlhZ25vc3RpY3MSUwoRcGlja19wcm9m'
    'aWxlX2ZpbGUY0wEgASgLMiQubmV0cGlsb3QudjEuUGlja1Byb2ZpbGVGaWxlUmVzcG9uc2VIAF'
    'IPcGlja1Byb2ZpbGVGaWxlEkYKDHN0YXJ0X3R1bm5lbBjUASABKAsyIC5uZXRwaWxvdC52MS5T'
    'dGFydFR1bm5lbFJlc3BvbnNlSABSC3N0YXJ0VHVubmVsEkMKC3N0b3BfdHVubmVsGNUBIAEoCz'
    'IfLm5ldHBpbG90LnYxLlN0b3BUdW5uZWxSZXNwb25zZUgAUgpzdG9wVHVubmVsElAKEWdldF90'
    'dW5uZWxfc3RhdHVzGNYBIAEoCzIhLm5ldHBpbG90LnYxLlR1bm5lbFN0YXR1c1Jlc3BvbnNlSA'
    'BSD2dldFR1bm5lbFN0YXR1cxJiChZyZWNvdmVyX3R1bm5lbF9zZXNzaW9uGNcBIAEoCzIpLm5l'
    'dHBpbG90LnYxLlJlY292ZXJUdW5uZWxTZXNzaW9uUmVzcG9uc2VIAFIUcmVjb3ZlclR1bm5lbF'
    'Nlc3Npb24SVgoScXVlcnlfaG9zdF9jb21tYW5kGNgBIAEoCzIlLm5ldHBpbG90LnYxLlF1ZXJ5'
    'SG9zdENvbW1hbmRSZXNwb25zZUgAUhBxdWVyeUhvc3RDb21tYW5kElYKEmxpc3RfaG9zdF9jb2'
    '1tYW5kcxjZASABKAsyJS5uZXRwaWxvdC52MS5MaXN0SG9zdENvbW1hbmRzUmVzcG9uc2VIAFIQ'
    'bGlzdEhvc3RDb21tYW5kcxJZChRnZXRfaG9zdF9kaWFnbm9zdGljcxjaASABKAsyJC5uZXRwaW'
    'xvdC52MS5Ib3N0RGlhZ25vc3RpY3NSZXNwb25zZUgAUhJnZXRIb3N0RGlhZ25vc3RpY3MSUAoR'
    'Z2V0X2hvc3Rfc25hcHNob3QY2wEgASgLMiEubmV0cGlsb3QudjEuSG9zdFNuYXBzaG90UmVzcG'
    '9uc2VIAFIPZ2V0SG9zdFNuYXBzaG90ElkKE2xpc3RfaW5zdGFsbGVkX2FwcHMY3AEgASgLMiYu'
    'bmV0cGlsb3QudjEuTGlzdEluc3RhbGxlZEFwcHNSZXNwb25zZUgAUhFsaXN0SW5zdGFsbGVkQX'
    'BwcxJNCg9yZWFkX3J1bGVfZHJhZnQY3QEgASgLMiIubmV0cGlsb3QudjEuUmVhZFJ1bGVEcmFm'
    'dFJlc3BvbnNlSABSDXJlYWRSdWxlRHJhZnQSUAoQd3JpdGVfcnVsZV9kcmFmdBjeASABKAsyIy'
    '5uZXRwaWxvdC52MS5Xcml0ZVJ1bGVEcmFmdFJlc3BvbnNlSABSDndyaXRlUnVsZURyYWZ0ElMK'
    'EWRlbGV0ZV9ydWxlX2RyYWZ0GN8BIAEoCzIkLm5ldHBpbG90LnYxLkRlbGV0ZVJ1bGVEcmFmdF'
    'Jlc3BvbnNlSABSD2RlbGV0ZVJ1bGVEcmFmdBJuChpmZXRjaF9wcm9maWxlX3N1YnNjcmlwdGlv'
    'bhjgASABKAsyLS5uZXRwaWxvdC52MS5GZXRjaFByb2ZpbGVTdWJzY3JpcHRpb25SZXNwb25zZU'
    'gAUhhmZXRjaFByb2ZpbGVTdWJzY3JpcHRpb24ShwEKI3Byb2ZpbGVfc3Vic2NyaXB0aW9uX2No'
    'ZWNrX3NldHRpbmdzGOQBIAEoCzI1Lm5ldHBpbG90LnYxLlByb2ZpbGVTdWJzY3JpcHRpb25DaG'
    'Vja1NldHRpbmdzUmVzcG9uc2VIAFIgcHJvZmlsZVN1YnNjcmlwdGlvbkNoZWNrU2V0dGluZ3NC'
    'CAoGcmVzdWx0');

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
