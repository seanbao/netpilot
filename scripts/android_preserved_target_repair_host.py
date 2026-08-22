"""Exact retained Host command/effects delta for the reviewed target workflow.

Read-only leaf: the caller owns archive/source/Core/native/whole validation.
Expected identities come from actual producer typed receipts + reviewed canonical
parameters, never an after-database ID allowlist. Unknown workflow/GC fails closed.
"""
from __future__ import annotations
import base64
import hashlib
import json
from pathlib import Path
import re
import sqlite3
from scripts.targetlab.verify_scoped_authority_fair20_report import Protocol, Rejected, go_json

class TargetRepairHostError(ValueError): pass

def need(value, label):
    if not value: raise TargetRepairHostError(label)

MAX_I64=(1<<63)-1
SHA=re.compile(r"[0-9a-f]{64}\Z")
FINGERPRINT=re.compile(r"sha256:[0-9a-f]{64}\Z")

# Fixed reviewed production schema, not learned from an after snapshot.
HOST_COMMANDS_COLUMNS=('logical_id', 'operation', 'payload_fingerprint', 'canonical_payload', 'phase', 'state', 'created_unix_ms', 'updated_unix_ms', 'expires_unix_ms', 'terminal_unix_ms', 'target_token', 'target_generation', 'target_revision', 'target_updated_unix_ms', 'result_json', 'error_code', 'error_message', 'error_retryable')
HOST_COMMAND_EFFECTS_COLUMNS=('effect_id', 'command_logical_id', 'command_ordinal', 'command_operation', 'command_payload_fingerprint', 'command_created_unix_ms', 'command_expires_unix_ms', 'kind', 'state', 'attempt', 'lease_owner', 'lease_until_unix_ms', 'target_token', 'target_generation', 'target_revision', 'target_updated_unix_ms', 'desired_token', 'desired_generation', 'desired_revision', 'desired_updated_unix_ms', 'cleanup_token', 'cleanup_generation', 'cleanup_revision', 'cleanup_updated_unix_ms', 'desired_artifact_sha256', 'desired_artifact_size_bytes', 'desired_artifact_source_lineage', 'desired_artifact_source_generation', 'desired_artifact_smart_routing', 'desired_artifact_content_sha256', 'applied_artifact_sha256', 'applied_artifact_size_bytes', 'applied_artifact_source_lineage', 'applied_artifact_source_generation', 'applied_artifact_smart_routing', 'applied_artifact_content_sha256', 'created_unix_ms', 'updated_unix_ms', 'terminal_unix_ms', 'detail', 'last_proof_id', 'last_proof_outcome', 'last_proof_observed_unix_ms', 'last_proof_claim_fingerprint', 'last_proof_external_witness', 'last_proof_native_owner_observation', 'last_proof_permission_result', 'last_proof_desired_artifact_sha256', 'last_proof_desired_artifact_size_bytes', 'last_proof_desired_artifact_source_lineage', 'last_proof_desired_artifact_source_generation', 'last_proof_desired_artifact_smart_routing', 'last_proof_cleanup_token', 'last_proof_cleanup_generation', 'last_proof_cleanup_revision', 'last_proof_cleanup_updated_unix_ms', 'last_proof_detail', 'last_proof_native_runtime_fence_fingerprint')
HOST_COMMAND_EFFECT_MANIFESTS_COLUMNS=('command_logical_id', 'command_operation', 'command_payload_fingerprint', 'command_created_unix_ms', 'command_expires_unix_ms', 'effect_count', 'last_ordinal')
TUNNEL_SESSION_COLUMNS=('singleton', 'phase', 'token', 'generation', 'revision', 'desired_artifact_sha256', 'applied_artifact_sha256', 'config_core_lineage', 'config_core_generation', 'profile_id', 'smart_routing', 'clash_port', 'updated_unix_ms', 'runtime_apply_state', 'runtime_target_lineage', 'runtime_target_generation', 'runtime_applied_lineage', 'runtime_applied_generation', 'runtime_error', 'runtime_recovery_required')
HOST_LIFECYCLE_OWNERSHIP_COLUMNS=('singleton', 'execution_owner_logical_id', 'reserved_stop_logical_id', 'blocking_owner_logical_id', 'blocking_effect_id', 'cleanup_token', 'cleanup_generation', 'cleanup_revision', 'cleanup_updated_unix_ms', 'wait_reason')
HOST_HISTORY_CARDINALITY_COLUMNS=('singleton', 'command_count', 'effect_count', 'mutation_revision', 'sealed_revision')

NATIVE_RUNTIME_RECEIPTS_COLUMNS=('authority_singleton', 'effect_id', 'attempt', 'claim_fingerprint', 'kind', 'process_epoch', 'service_generation', 'origin', 'phase', 'resource_revision', 'registered_unix_ms', 'recorded_unix_ms', 'external_witness_id', 'recovery_authorization_fingerprint', 'outcome_token', 'outcome_generation', 'outcome_revision', 'outcome_updated_unix_ms', 'outcome_artifact_sha256', 'outcome_artifact_size_bytes', 'outcome_source_lineage', 'outcome_source_generation', 'outcome_smart_routing', 'detail')
NATIVE_RUNTIME_STATE_COLUMNS=('singleton', 'process_epoch', 'process_started_unix_ms', 'service_generation', 'lifecycle', 'resource_revision', 'active_effect_id', 'active_attempt', 'active_claim_fingerprint', 'active_kind', 'active_process_epoch', 'active_service_generation', 'observed_token', 'observed_generation', 'observed_revision', 'observed_updated_unix_ms', 'observed_artifact_sha256', 'observed_artifact_size_bytes', 'observed_source_lineage', 'observed_source_generation', 'observed_smart_routing', 'updated_unix_ms', 'external_witness_id', 'detail')

def integer(value, label, minimum=1):
    need(type(value) is int and minimum <= value <= MAX_I64, label)
    return value

def state_version(value, label, kind=None):
    need(type(value) is dict and set(value)=={'lineage','generation'} and
         isinstance(value['lineage'],str) and re.fullmatch(r'[hs]1:[0-9a-f]{32}',value['lineage']),label)
    integer(value['generation'],label)
    if kind is not None:need(value['lineage'].startswith(kind+'1:'),label+'_wrong_authority_domain')
    return value

def covers(actual, floor, label):
    state_version(actual,label);state_version(floor,label)
    need(actual['lineage']==floor['lineage'] and actual['generation']>=floor['generation'],label)

def cursor(value, label):
    need(type(value) is dict and set(value)=={'ref','revision','updated_unix_ms'} and
         type(value['ref']) is dict and set(value['ref'])=={'opaque_id','generation'} and
         isinstance(value['ref']['opaque_id'],str) and SHA.fullmatch(value['ref']['opaque_id']),label)
    for v in (value['ref']['generation'],value['revision'],value['updated_unix_ms']):integer(v,label)
    return value

def sql_cursor(row, prefix):
    columns=[prefix+'_'+k for k in ('token','generation','revision','updated_unix_ms')]
    parts=[row[k] for k in columns]
    if all(v is None for v in parts):return None
    need(all(v is not None for v in parts),'partial_SQL_cursor:'+prefix)
    return cursor({'ref':{'opaque_id':parts[0],'generation':parts[1]},'revision':parts[2],'updated_unix_ms':parts[3]},'SQL_cursor:'+prefix)

def artifact(row, prefix):
    keys=[prefix+'_'+k for k in ('sha256','size_bytes','source_lineage','source_generation','smart_routing')]
    values=[row[k] for k in keys]
    if all(v is None for v in values):return None
    need(all(v is not None for v in values) and isinstance(values[0],str) and SHA.fullmatch(values[0]),'partial_or_foreign_artifact:'+prefix)
    integer(values[1],'artifact_size');integer(values[3],'artifact_source_generation')
    need(type(values[4]) is int and values[4] in (0,1),'artifact_smart_routing')
    version=state_version({'lineage':values[2],'generation':values[3]},'artifact_source','s')
    return {'sha256':values[0],'size_bytes':values[1],'source_state_version':version,'smart_routing':bool(values[4])}

def _decode(protocol, report, key, name):
    need(isinstance(report.get(key),str),'missing_actual_typed_original:'+key)
    try:
        raw=base64.b64decode(report[key],validate=True)
        need(0<len(raw)<=256*1024,'typed_original_bound')
        return protocol.decode(name,raw)
    except (Rejected,ValueError,TypeError,KeyError) as error:
        raise TargetRepairHostError('invalid_actual_typed_original:'+key) from error

def _rows(db, table, columns, key):
    actual=tuple(row[1] for row in db.execute('PRAGMA table_info("'+table+'")'))
    need(set(actual)==set(columns) and len(actual)==len(columns),'unreviewed_Host_schema:'+table)
    result={}
    for source in db.execute('SELECT * FROM "'+table+'"'):
        row=dict(source);identity=tuple(row[k] for k in key) if isinstance(key,tuple) else row[key]
        need(identity not in result,'duplicate_Host_identity:'+table)
        result[identity]=row
    return result

def _read_root(root):
    root=Path(root);path=root/'no_backup/netpilot-platform-state-v1.db'
    need(root.is_absolute() and root==root.resolve() and path.is_file() and not path.is_symlink(),'actual_unpacked_Host_DB_required')
    with sqlite3.connect(path.as_uri()+'?mode=ro',uri=True) as db:
        db.row_factory=sqlite3.Row;db.execute('PRAGMA query_only=ON');db.execute('BEGIN')
        tables={}
        for table,columns,key in (
            ('host_commands',HOST_COMMANDS_COLUMNS,'logical_id'),
            ('host_command_effects',HOST_COMMAND_EFFECTS_COLUMNS,'effect_id'),
            ('host_command_effect_manifests',HOST_COMMAND_EFFECT_MANIFESTS_COLUMNS,'command_logical_id'),
            ('tunnel_session',TUNNEL_SESSION_COLUMNS,'singleton'),
            ('host_lifecycle_ownership',HOST_LIFECYCLE_OWNERSHIP_COLUMNS,'singleton'),
            ('host_history_cardinality',HOST_HISTORY_CARDINALITY_COLUMNS,'singleton'),
            ('native_runtime_receipts',NATIVE_RUNTIME_RECEIPTS_COLUMNS,('effect_id','attempt','claim_fingerprint','kind','process_epoch','service_generation')),
            ('native_runtime_state',NATIVE_RUNTIME_STATE_COLUMNS,'singleton')):
            tables[table]=_rows(db,table,columns,key)
        meta=[dict(v) for v in db.execute('SELECT singleton,host_lineage,host_generation FROM platform_meta')]
        need(len(meta)==1 and meta[0]['singleton']==1,'Host_meta_singleton')
        tables['version']=state_version({'lineage':meta[0]['host_lineage'],'generation':meta[0]['host_generation']},'Host_DB_version','h')
    return tables

def _typed_equal(a,b):
    return type(a) is type(b) and (set(a)==set(b) and all(_typed_equal(a[k],b[k]) for k in a) if isinstance(a,dict) else a==b)

def _retained(before, after, table):
    for key,row in before[table].items():
        need(key in after[table],'original_Host_row_missing_GC_not_covered:'+table)
        need(_typed_equal(row,after[table][key]),'original_Host_row_changed:'+table)
    return {k:v for k,v in after[table].items() if k not in before[table]}

def _ref(value, operation):
    need(type(value) is dict and set(value)=={'logical_id','operation','payload_fingerprint','created_unix_ms','expires_unix_ms'} and
         value['operation']==operation and type(value['operation']) is int and isinstance(value['payload_fingerprint'],str) and
         FINGERPRINT.fullmatch(value['payload_fingerprint']),'actual_Host_ref_required')
    created=integer(value['created_unix_ms'],'Host_ref_created');until=integer(value['expires_unix_ms'],'Host_ref_expires')
    need(created<until and isinstance(value['logical_id'],str) and
         re.fullmatch(r'm1:'+str(created)+':'+str(until)+r':[0-9a-f]{32}',value['logical_id']),'Host_ref_full_identity')
    return value

def _receipt(receipt,operation,version):
    need(type(receipt) is dict and receipt.get('state')==3 and receipt.get('phase')==4 and
         'terminal_error' not in receipt,'original_Host_terminal_not_committed')
    ref=_ref(receipt.get('ref'),operation)
    cursor(receipt.get('tunnel_session'),'Host_terminal_full_cursor')
    integer(receipt.get('terminal_unix_ms'),'Host_terminal_time')
    need(receipt.get('updated_unix_ms')==receipt['terminal_unix_ms'],'Host_terminal_updated_time')
    covers(version,receipt.get('host_state_version'),'Host_receipt_DB_lineage_version')
    return ref

def _command(row,ref,receipt,canonical):
    operation={212:'OPERATION_START_TUNNEL',213:'OPERATION_STOP_TUNNEL'}[ref['operation']]
    need(row['logical_id']==ref['logical_id'] and row['operation']==operation and
         row['payload_fingerprint']==ref['payload_fingerprint'] and row['created_unix_ms']==ref['created_unix_ms'] and
         row['expires_unix_ms']==ref['expires_unix_ms'],'Host_command_actual_ref_mismatch')
    need(type(row['canonical_payload']) is str and row['canonical_payload'].encode()==canonical and
         ref['payload_fingerprint']=='sha256:'+hashlib.sha256(canonical).hexdigest(),'Host_command_canonical_payload_mismatch')
    need(row['state']=='committed' and row['phase']=='settled' and row['terminal_unix_ms']==receipt['terminal_unix_ms'] and
         row['updated_unix_ms']==receipt['updated_unix_ms'] and all(row[k] is None for k in ('error_code','error_message','error_retryable')),
         'Host_command_original_terminal_mismatch')
    need(sql_cursor(row,'target')==receipt['tunnel_session'],'Host_command_target_full_cursor')
    need(row['terminal_unix_ms']>=ref['created_unix_ms'],'Host_terminal_precedes_creation')
    need(row['result_json']=='{}','unreviewed_Host_result_payload')

def _digest(domain,value):return hashlib.sha256((domain+'\0'+value).encode()).hexdigest()

def _field(value):
    if value is None:return '-1:'
    value=str(value);return str(len(value.encode('utf-16-le'))//2)+':'+value

def _claim(row,prepared=False):
    parts=['android-host-effect-claim-v2',row['effect_id'],str(row['command_ordinal']),row['command_logical_id'],
           {'OPERATION_START_TUNNEL':'OPERATION_START_TUNNEL','OPERATION_STOP_TUNNEL':'OPERATION_STOP_TUNNEL'}[row['command_operation']],
           row['command_payload_fingerprint'],str(row['command_created_unix_ms']),str(row['command_expires_unix_ms']),
           row['kind'],str(row['attempt']),row['lease_owner'],str(row['lease_until_unix_ms'])]
    def c(value):
        if value is None:return [None]
        return ['cursor',value['ref']['opaque_id'],str(value['ref']['generation']),str(value['revision']),str(value['updated_unix_ms'])]
    def a(value):
        if value is None:return [None]
        return ['artifact',value['sha256'],str(value['size_bytes']),value['source_state_version']['lineage'],
                str(value['source_state_version']['generation']),'1' if value['smart_routing'] else '0']
    parts+=c(sql_cursor(row,'target'))+c(sql_cursor(row,'desired'))
    # Preparation success materializes a descriptor into the row after its original null-artifact claim.
    parts+=a(None if prepared else artifact(row,'desired_artifact'))+a(artifact(row,'applied_artifact'))+c(sql_cursor(row,'cleanup'))
    return 'sha256:'+hashlib.sha256(''.join(_field(v) for v in parts).encode()).hexdigest()

def _effect(row,ref,ordinal,kind,target,desired,desired_artifact,applied_artifact,cleanup):
    need(row['command_logical_id']==ref['logical_id'] and row['command_ordinal']==ordinal and
         row['command_operation']=={212:'OPERATION_START_TUNNEL',213:'OPERATION_STOP_TUNNEL'}[ref['operation']] and
         row['command_payload_fingerprint']==ref['payload_fingerprint'] and
         row['command_created_unix_ms']==ref['created_unix_ms'] and row['command_expires_unix_ms']==ref['expires_unix_ms'],
         'effect_original_command_ref')
    expected_id='e1:'+_digest('android-host-effect-v1',ref['logical_id']+':'+str(ordinal))[:32]
    need(row['effect_id']==expected_id and row['kind']==kind,'effect_domain_identity_or_kind')
    need(sql_cursor(row,'target')==target and sql_cursor(row,'desired')==desired and sql_cursor(row,'cleanup')==cleanup,
         'effect_full_cursor_binding')
    need(artifact(row,'desired_artifact')==desired_artifact and artifact(row,'applied_artifact')==applied_artifact,
         'effect_artifact_source_binding')
    for prefix in ('desired_artifact','applied_artifact'):
        need(row[prefix+'_content_sha256'] is None,'terminal_effect_retains_live_content_pin')
    need(row['state']=='succeeded' and row['last_proof_outcome']=='succeeded' and row['detail'] is None and
         row['last_proof_detail'] is None and row['last_proof_native_owner_observation'] is None and row['last_proof_permission_result'] is None,
         'effect_original_success_proof')
    integer(row['attempt'],'effect_attempt');integer(row['created_unix_ms'],'effect_created')
    integer(row['lease_until_unix_ms'],'effect_lease_deadline');integer(row['last_proof_observed_unix_ms'],'effect_proof_observed')
    integer(row['terminal_unix_ms'],'effect_terminal_time');integer(row['updated_unix_ms'],'effect_updated_time')
    need(isinstance(row['lease_owner'],str) and 0<len(row['lease_owner'])<=256 and
         row['created_unix_ms']<=row['last_proof_observed_unix_ms']<=row['terminal_unix_ms']==row['updated_unix_ms'] and
         row['last_proof_observed_unix_ms']<row['lease_until_unix_ms'],'effect_lease_terminal_time')
    proof_id='p1:'+_digest('android-host-effect-proof-v1',row['effect_id']+':'+str(row['attempt'])+':succeeded')[:32]
    need(row['last_proof_id']==proof_id and row['last_proof_claim_fingerprint']==_claim(row,kind=='prepare_start_artifact'),
         'effect_original_claim_proof_fingerprint')
    need(isinstance(row['last_proof_external_witness'],str) and re.fullmatch(r'[A-Za-z0-9._:/-]{1,256}',row['last_proof_external_witness']),
         'effect_external_witness_missing')
    need(artifact(row,'last_proof_desired_artifact')==desired_artifact and sql_cursor(row,'last_proof_cleanup')==cleanup,
         'effect_proof_artifact_or_cleanup_mismatch')
    if kind=='prepare_start_artifact':
        need(row['last_proof_external_witness']=='core:start-artifact' and row['last_proof_native_runtime_fence_fingerprint'] is None,
             'preparation_proof_origin')
    else:
        need(isinstance(row['last_proof_native_runtime_fence_fingerprint'],str) and
             FINGERPRINT.fullmatch(row['last_proof_native_runtime_fence_fingerprint']),'production_native_commit_fence_missing')


def _stopped_session(tables, expected, successful_source=None):
    rows=tables['tunnel_session']
    if expected is None:
        need(not rows,'original_absent_session_changed');return
    need(set(rows)=={1},'stopped_session_singleton')
    row=rows[1]
    actual=cursor({'ref':{'opaque_id':row['token'],'generation':row['generation']},'revision':row['revision'],
                   'updated_unix_ms':row['updated_unix_ms']},'stopped_SQL_cursor')
    need(row['phase']=='stopped' and actual==expected,'stopped_SQL_successor_mismatch')
    for k in ('desired_artifact_sha256','applied_artifact_sha256','config_core_lineage','config_core_generation','profile_id','smart_routing','clash_port'):
        need(row[k] is None,'stopped_SQL_retains_materialization')
    if successful_source is not None:
        need(row['runtime_apply_state']=='not_required' and row['runtime_target_lineage']==successful_source['lineage'] and
             row['runtime_target_generation']==successful_source['generation'] and row['runtime_applied_lineage'] is None and
             row['runtime_applied_generation'] is None and row['runtime_error']=='' and
             type(row['runtime_recovery_required']) is int and row['runtime_recovery_required']==0,'stopped_runtime_projection_changed')


def _native_sql(before,after,start_effect,stop_effect,descriptor,running_cursor):
    old_state=before['native_runtime_state']
    need(set(old_state) in (set(),{1}),'before_native_state_singleton')
    if old_state:
        old=old_state[1]
        need(old['lifecycle'] in {'detached','attached','foreground_ready','retired'} and
             type(old['resource_revision']) is int and old['resource_revision']>=0 and old['resource_revision']%2==0 and
             all(v is None for k,v in old.items() if k.startswith(('active_','observed_'))),'before_native_owner_or_claim_not_absent')
    added=_retained(before,after,'native_runtime_receipts')
    expected={start_effect['effect_id']:start_effect,stop_effect['effect_id']:stop_effect}
    need(len(added)==len(expected),'missing_or_extra_native_receipt')
    seen=set();receipts=[]
    for row in added.values():
        effect=expected.get(row['effect_id'])
        need(effect is not None and row['effect_id'] not in seen,'unknown_native_receipt_effect')
        seen.add(row['effect_id'])
        need(row['authority_singleton']==1 and row['attempt']==effect['attempt'] and
             row['claim_fingerprint']==effect['last_proof_claim_fingerprint'] and row['kind']==effect['kind'] and
             row['origin']=='service_dispatch' and row['phase']=='succeeded' and
             row['external_witness_id']==effect['last_proof_external_witness'] and row['detail'] is None and
             row['recovery_authorization_fingerprint'] is None,'native_receipt_not_original_capability_or_outcome')
        need(isinstance(row['process_epoch'],str) and re.fullmatch(r'pe1:[0-9a-f]{64}',row['process_epoch']) and
             effect['lease_owner']=='android-durable-host:'+row['process_epoch'],'native_process_epoch_not_original_lease_owner')
        integer(row['service_generation'],'native_service_generation');integer(row['resource_revision'],'native_receipt_revision')
        need(row['resource_revision']%2==0,'native_receipt_unstable_revision')
        integer(row['registered_unix_ms'],'native_receipt_registered');integer(row['recorded_unix_ms'],'native_receipt_recorded')
        need(effect['created_unix_ms']<=row['registered_unix_ms']<=row['recorded_unix_ms']<=effect['last_proof_observed_unix_ms'],
             'native_receipt_not_in_original_effect_window')
        outcome=[row[k] for k in NATIVE_RUNTIME_RECEIPTS_COLUMNS if k.startswith('outcome_')]
        if effect is start_effect:
            need(sql_cursor(row,'outcome')==running_cursor,'native_Start_receipt_foreign_full_cursor')
            need(row['outcome_artifact_sha256']==descriptor['sha256'] and row['outcome_artifact_size_bytes']==descriptor['size_bytes'] and
                 row['outcome_source_lineage']==descriptor['source_state_version']['lineage'] and
                 row['outcome_source_generation']==descriptor['source_state_version']['generation'] and
                 type(row['outcome_smart_routing']) is int and row['outcome_smart_routing']==int(descriptor['smart_routing']),
                 'native_Start_receipt_foreign_artifact_source')
        else:need(all(v is None for v in outcome),'native_Stop_receipt_retains_owner')
        receipts.append(row)
    need(seen==set(expected),'native_original_receipt_missing')
    start_row=next(r for r in receipts if r['effect_id']==start_effect['effect_id'])
    stop_row=next(r for r in receipts if r['effect_id']==stop_effect['effect_id'])
    need(start_row['process_epoch']==stop_row['process_epoch'] and start_row['service_generation']==stop_row['service_generation'] and
         stop_row['resource_revision']>start_row['resource_revision'] and stop_row['recorded_unix_ms']>=start_row['recorded_unix_ms'],
         'native_service_or_process_owner_changed')
    state_rows=after['native_runtime_state'];need(set(state_rows)=={1},'current_native_state_missing')
    state=state_rows[1]
    need(state['lifecycle'] in {'detached','attached','foreground_ready','retired'} and
         type(state['resource_revision']) is int and state['resource_revision']>=0 and state['resource_revision']%2==0 and
         all(v is None for k,v in state.items() if k.startswith(('active_','observed_'))),'current_native_state_active_or_foreign_owner')
    need(isinstance(state['process_epoch'],str) and re.fullmatch(r'pe1:[0-9a-f]{64}',state['process_epoch']) and
         isinstance(state['external_witness_id'],str) and re.fullmatch(r'[A-Za-z0-9._:/-]{1,256}',state['external_witness_id']),'current_native_epoch_witness')
    integer(state['process_started_unix_ms'],'current_native_process_started');integer(state['updated_unix_ms'],'current_native_updated')
    need(state['updated_unix_ms']>=state['process_started_unix_ms'],'current_native_state_time')
    if state['process_epoch']==stop_row['process_epoch']:
        need(state['resource_revision']>=stop_row['resource_revision'] and state['updated_unix_ms']>=stop_row['recorded_unix_ms'],
             'current_native_state_regressed')
    else:
        need(isinstance(state['process_epoch'],str) and state['process_epoch'] and
             state['process_started_unix_ms']>=stop_row['recorded_unix_ms'],'foreign_current_native_process_epoch')
    if state['lifecycle']=='detached':need(state['service_generation'] is None and state['detail'] is None,'detached_native_service_retained')
    else:
        integer(state['service_generation'],'current_native_service_generation')
        if state['lifecycle']=='retired':need(isinstance(state['detail'],str) and 0<len(state['detail'].encode())<=512,'retired_native_detail')
        else:need(state['detail'] is None,'active_native_checkpoint_failure_detail')
    return {'NativeReceiptSQL_checked':True,'currentNativeState_bound':True,
            'native_receipt_origins':'actual retained service_dispatch SQL rows, exact reviewed Host effect/attempt/claim/outcome/witness',
            'new_native_receipts':[{'effect_id':r['effect_id'],'attempt':r['attempt'],'claim_fingerprint':r['claim_fingerprint'],
                'kind':r['kind'],'process_epoch':r['process_epoch'],'service_generation':r['service_generation']} for r in receipts],
            'historical_expanded_native_commit_fence_reconstructed':False}


def validate_target_repair_host(*,protocol,before_root:Path,after_root:Path,outer_report:dict,profile_id:str,
                               fixture_content_sha256:str,runtime_config:dict,preferences:dict,target_lab_run:str,core_facts:dict)->dict:
    need(type(protocol) is Protocol and protocol.fingerprint=='sha256:'+Protocol.SCHEMA_SHA,'current_descriptor_required')
    need(core_facts.get('Core_census_validated') is True and type(core_facts.get('mutations')) is dict,'independently_closed_Core_census_required')
    need(core_facts.get('runtime_config')==runtime_config and core_facts.get('fixture_content_sha256')==fixture_content_sha256,
         'Core_fixture_runtime_binding')
    need(isinstance(fixture_content_sha256,str) and FINGERPRINT.fullmatch(fixture_content_sha256) and
         runtime_config.get('profile_id')==profile_id and isinstance(runtime_config.get('configuration_revision'),str) and
         FINGERPRINT.fullmatch(runtime_config['configuration_revision']) and type(preferences.get('smart_routing')) is bool,
         'actual_fixture_config_preferences')
    need(re.fullmatch(r'[0-9a-f]{16}',target_lab_run) and outer_report.get('run_id')==target_lab_run and
         outer_report.get('temporary_profile_id')==profile_id and outer_report.get('configuration_revision')==runtime_config['configuration_revision'] and
         outer_report.get('profile_yaml_sha256')==fixture_content_sha256.removeprefix('sha256:'),'actual_outer_fixture_identity')
    before=_read_root(before_root);after=_read_root(after_root)
    covers(after['version'],before['version'],'Host_lineage_changed_or_regressed')
    new={table:_retained(before,after,table) for table in ('host_commands','host_command_effects','host_command_effect_manifests')}
    baseline=_decode(protocol,outer_report,'owned_start_baseline_protobuf_base64','TunnelStatusResponse')
    start=_decode(protocol,outer_report,'owned_start_terminal_protobuf_base64','HostCommandReceipt')
    running=_decode(protocol,outer_report,'owned_stop_expected_protobuf_base64','TunnelStatusResponse')
    stop=_decode(protocol,outer_report,'owned_stop_terminal_protobuf_base64','HostCommandReceipt')
    successor=cursor(_decode(protocol,outer_report,'owned_stop_successor_protobuf_base64','TunnelSessionCursor'),'actual_Stop_successor')
    life=baseline.get('lifecycle',{});runtime=baseline.get('runtime',{})
    need(life.get('state')==1 and all(runtime.get(k) is False for k in ('host_runtime_active','ingress_active','control_endpoint_active')),
         'actual_original_stopped_baseline_required')
    expectation=life.get('session')
    need(type(expectation) is dict and (set(expectation)=={'absent'} and expectation['absent'] is True or
         set(expectation)=={'session'}),'original_session_expectation_unknown')
    previous=cursor(expectation['session'],'original_stopped_cursor') if 'session' in expectation else None
    _stopped_session(before,previous);covers(life.get('host_state_version'),before['version'],'Start_baseline_Host_version')
    start_ref=_receipt(start,212,after['version']);stop_ref=_receipt(stop,213,after['version'])
    covers(start['host_state_version'],life['host_state_version'],'Start_original_Host_lineage')
    current=running.get('lifecycle',{});live=running.get('runtime',{})
    need(current.get('state')==4 and current.get('profile_id')==profile_id and current.get('session')=={'session':start['tunnel_session']} and
         all(live.get(k) is True for k in ('host_runtime_active','ingress_active','control_endpoint_active','native_owner_confirmed')),
         'preStop_does_not_own_original_Start_materialization')
    covers(current.get('host_state_version'),start['host_state_version'],'preStop_Host_lineage')
    covers(stop['host_state_version'],current['host_state_version'],'Stop_Host_lineage')
    need(stop['tunnel_session']==start['tunnel_session'] and start_ref['logical_id']!=stop_ref['logical_id'],'Stop_target_substituted')
    apply=current.get('artifact_apply',{});identity=apply.get('applied_artifact',{})
    need(apply.get('state')==3 and isinstance(identity.get('config_sha256'),str) and SHA.fullmatch(identity['config_sha256']) and
         type(identity.get('smart_routing')) is bool and identity['smart_routing']==preferences['smart_routing'],'actual_applied_artifact')
    source=state_version(identity.get('source_state_version'),'actual_artifact_Core_source','s')
    covers(source,runtime_config.get('state_version'),'artifact_does_not_cover_actual_config')
    owner=live.get('monitor',{}).get('route_authority_source',{})
    need(set(owner)=={'owner_epoch','artifact_sha256','profile_id'} and owner.get('profile_id')==profile_id and
         owner.get('artifact_sha256')=='sha256:'+identity['config_sha256'] and isinstance(owner.get('owner_epoch'),str) and
         re.fullmatch(r'rm1:[0-9a-f]{32}:[1-9][0-9]*',owner['owner_epoch']),'actual_native_owner_source')
    need(outer_report.get('owner_epoch')==owner['owner_epoch'] and outer_report.get('applied_artifact_sha256')==identity['config_sha256'] and
         outer_report.get('session_generation')==start['tunnel_session']['ref']['generation'] and
         outer_report.get('session_revision')==start['tunnel_session']['revision'],'outer_owner_summary_mismatch')
    expected={start_ref['logical_id'],stop_ref['logical_id']}
    need(set(new['host_commands'])==expected and set(new['host_command_effect_manifests'])==expected,'unknown_or_missing_new_Host_command_or_manifest')
    start_canonical=go_json({'expected_host_state_version':life['host_state_version'],'expected_tunnel':expectation,
                             'profile_id':profile_id,'smart_routing':preferences['smart_routing']},sort=True)
    stop_canonical=go_json({'expected_host_state_version':current['host_state_version'],'expected_tunnel':start['tunnel_session'],
                            'reason':'TUNNEL_STOP_REASON_USER'},sort=True)
    _command(new['host_commands'][start_ref['logical_id']],start_ref,start,start_canonical)
    _command(new['host_commands'][stop_ref['logical_id']],stop_ref,stop,stop_canonical)
    by_command={ref['logical_id']:sorted([r for r in new['host_command_effects'].values() if r['command_logical_id']==ref['logical_id']],
                                      key=lambda r:r['command_ordinal']) for ref in (start_ref,stop_ref)}
    need(len(by_command[start_ref['logical_id']])==2 and len(by_command[stop_ref['logical_id']])==1 and
         len(new['host_command_effects'])==3,'unknown_missing_or_extra_workflow_effect')
    prep,native=by_command[start_ref['logical_id']];cleanup=by_command[stop_ref['logical_id']][0]
    descriptor=artifact(native,'desired_artifact')
    need(descriptor is not None and descriptor['sha256']==identity['config_sha256'] and descriptor['source_state_version']==source and
         descriptor['smart_routing']==preferences['smart_routing'],'Start_effect_applied_artifact_mismatch')
    _effect(prep,start_ref,1,'prepare_start_artifact',previous,None,descriptor,None,None)
    _effect(native,start_ref,2,'start_native_tunnel',previous,start['tunnel_session'],descriptor,None,None)
    _effect(cleanup,stop_ref,1,'stop_native_tunnel',start['tunnel_session'],successor,None,descriptor,start['tunnel_session'])
    for ref,receipt in ((start_ref,start),(stop_ref,stop)):
        need(all(row['terminal_unix_ms']<=receipt['terminal_unix_ms'] for row in by_command[ref['logical_id']]),
             'Host_terminal_precedes_effect_terminal')
    need(start['tunnel_session']['ref']['opaque_id']==_digest('android-host-start-session-v1',start_ref['logical_id']) and
         start['tunnel_session']['ref']['generation']==(previous['ref']['generation']+1 if previous else 1) and
         start['tunnel_session']['revision']==1 and prep['created_unix_ms']<=start['tunnel_session']['updated_unix_ms']<=native['last_proof_observed_unix_ms'] and
         (previous is None or start['tunnel_session']['updated_unix_ms']>previous['updated_unix_ms']),'Start_domain_successor')
    wanted={'ref':{'opaque_id':_digest('android-host-stopped-session-v1',stop_ref['logical_id']),
                   'generation':start['tunnel_session']['ref']['generation']+1},'revision':1,
            'updated_unix_ms':max(cleanup['created_unix_ms'],start['tunnel_session']['updated_unix_ms']+1)}
    need(successor==wanted,'Stop_successor_not_original_effect_domain')
    for ref,count in ((start_ref,2),(stop_ref,1)):
        manifest=new['host_command_effect_manifests'][ref['logical_id']]
        need(manifest=={'command_logical_id':ref['logical_id'],'command_operation':{212:'OPERATION_START_TUNNEL',213:'OPERATION_STOP_TUNNEL'}[ref['operation']],
                        'command_payload_fingerprint':ref['payload_fingerprint'],'command_created_unix_ms':ref['created_unix_ms'],
                        'command_expires_unix_ms':ref['expires_unix_ms'],'effect_count':count,'last_ordinal':count},'effect_manifest_exact_closure')
    _stopped_session(after,successor,source)
    native_facts=_native_sql(before,after,native,cleanup,descriptor,start['tunnel_session'])
    for tables in (before,after):
        ownership=tables['host_lifecycle_ownership']
        need(set(ownership)=={1} and all(v is None for k,v in ownership[1].items() if k!='singleton'),'foreign_Host_lifecycle_owner')
        counters=tables['host_history_cardinality'];need(set(counters)=={1},'Host_cardinality_singleton')
        c=counters[1]
        need(c['command_count']==len(tables['host_commands']) and c['effect_count']==len(tables['host_command_effects']) and
             c['mutation_revision']==c['sealed_revision'],'unsealed_or_incomplete_Host_census')
    return {'Host_census_validated':True,'whole_retention_pass':False,'original_Host_rows_unchanged':True,
            'new_Host_command_refs':{'start':start_ref,'stop':stop_ref},
            'new_effect_ids':sorted(new['host_command_effects']),
            **native_facts,
            'start_origin':'actual-test-client-typed-receipt/source-reviewed-canonical-arguments/durable-original-SQL',
            'stop_origin':'actual-test-client-preStop-and-typed-receipt/durable-original-SQL/effect-desired-successor',
            'expected_native_owner':{'profile_id':profile_id,'owner_epoch':owner['owner_epoch'],'artifact_sha256':descriptor['sha256'],
                'profile_content_sha256':fixture_content_sha256,'configuration_revision':runtime_config['configuration_revision'],
                'run_id':target_lab_run,'session_cursor':start['tunnel_session'],'source_state_version':source,
                'host_lineage':after['version']['lineage']},
            'limits':['No original Start RequestEnvelope was retained or synthesized.','Unexpected internal consequences or original GC are rejected, not inferred from after IDs.',
                      'Historical native commit-fence expanded snapshots are not reconstructed from final state; receipt/outcome/witness SQL is checked. Native live/business and whole archive proof remain independent caller layers.']}
