"""File-only one ordinary UI pause leaf; never a raw-strict or whole-retention PASS."""
from __future__ import annotations
import hashlib,json,re
from pathlib import Path
from scripts.android_preserved_ui_retention import intent_record,fields
from scripts.targetlab.verify_scoped_authority_fair20_report import Protocol,go_json,json_bytes

class DownloadPauseIntentError(RuntimeError):pass

def need(ok,label):
    if not ok:raise DownloadPauseIntentError(label)

def validate_pause_intent_chain(*,protocol:Protocol,profile_id:str,target:dict,configuration_revision:str,control_revision:int,core_lineage:str,
        before_snapshot:bytes,before_file:bytes|None,typed_pending_snapshot:bytes,typed_original_intent:bytes,
        captures:list[bytes],after_snapshot:bytes,after_file:bytes,query_response:bytes)->dict:
    need(type(protocol) is Protocol and protocol.fingerprint=='sha256:'+Protocol.SCHEMA_SHA,'actual_current_protocol_required')
    need(type(control_revision) is int and 0<=control_revision<(1<<64)-1 and isinstance(core_lineage,str) and bool(core_lineage) and
         isinstance(profile_id,str) and bool(profile_id) and re.fullmatch(r'sha256:[0-9a-f]{64}',configuration_revision), 'exact_original_pause_context')
    initial=protocol.decode('TargetOperationIntentSnapshot',before_snapshot)
    final=protocol.decode('TargetOperationIntentSnapshot',after_snapshot)
    typed=protocol.decode('TargetOperationIntentSnapshot',typed_pending_snapshot)
    need(set(initial)==set(final)=={'revision'} and re.fullmatch(r'pti1_(?:empty|[0-9a-f]{32})',initial['revision']) and
         re.fullmatch(r'pti1_[0-9a-f]{32}',final['revision']),'known_initial_and_final_empty_snapshots')
    if before_file is None:need(initial=={'revision':'pti1_empty'},'absent_disk_must_be_actual_empty_revision')
    else:need(intent_record(before_file,protocol)[0]['snapshot']==initial,'initial_disk_snapshot_differs')
    need(type(captures) is list and len(captures)==2 and captures[-1]==after_file,'exact_original_two_raw_records')
    created,semantic=intent_record(captures[0],protocol);deleted,empty=intent_record(captures[1],protocol)
    need(set(created)=={'schema_version','snapshot','previous_revision'} and created['previous_revision']==initial['revision'] and
         created['snapshot']==typed and re.fullmatch(r'pti1_[0-9a-f]{32}',typed.get('revision','')) and fields(captures[0][40:])[2][1]==typed_pending_snapshot and semantic==typed_original_intent,
         'actual_original_Create_and_independent_typed_snapshot_required')
    intent=protocol.decode('TargetOperationIntent',typed_original_intent)
    need(set(intent)<= {'intent_id','created_unix_ms','profile_display_name','target_transfer_control'} and
         {'intent_id','created_unix_ms','target_transfer_control'}<=set(intent) and
         re.fullmatch(r'toi1_[0-9a-f]{32}',intent['intent_id']) and intent['intent_id']!='toi1_'+'0'*32,
         'exact_owned_pause_intent_kind_and_ID')
    pending=intent['target_transfer_control'];need(set(pending)=={'command','mutation_ref'},'original_pause_command_and_ref')
    command=pending['command'];ref=pending['mutation_ref']
    expected={'profile_id':profile_id,'target':target,'expected_configuration_revision':configuration_revision,
              'expected_control_revision':control_revision,'paused':True}
    need(command==expected,'owned_exact_profile_target_configuration_control_and_pause')
    need(set(ref)=={'logical_id','operation','payload_fingerprint','created_unix_ms','expires_unix_ms'} and ref['operation']==165 and
         type(ref['created_unix_ms']) is int and 0<ref['created_unix_ms']<ref['expires_unix_ms'] and
         intent['created_unix_ms']==ref['created_unix_ms'],'original_pause_MutationRef')
    match=re.fullmatch(r'm1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})',ref['logical_id'])
    need(match and match.group(3)!='0'*32 and tuple(map(int,match.group(1,2)))==(ref['created_unix_ms'],ref['expires_unix_ms']) and
         ref['expires_unix_ms']-ref['created_unix_ms']<=30*24*60*60*1000,'original_ref_time_and_nonce')
    canonical=go_json(protocol.canonical_mutation('SetRuntimeTargetTransferPausedRequest',command),sort=True)
    need(ref['payload_fingerprint']=='sha256:'+hashlib.sha256(canonical).hexdigest(),'original_pause_canonical_fingerprint')
    need(set(deleted)=={'schema_version','snapshot','previous_revision','deleted_intent_id','deleted_intent_sha256'} and empty is None and
         deleted['previous_revision']==typed['revision'] and deleted['snapshot']==final and initial['revision']!=typed['revision']!=final['revision'] and
         deleted['deleted_intent_id']==intent['intent_id'] and deleted['deleted_intent_sha256']=='sha256:'+hashlib.sha256(typed_original_intent).hexdigest(),
         'Delete_must_close_the_exact_original_Create')
    query=protocol.decode('QueryMutationResponse',query_response)
    receipt=query.get('receipt',{})
    need(set(query)=={'receipt','committed_profile_id','target_transfer_control'} and query['committed_profile_id']==profile_id and
         receipt.get('ref')==ref and receipt.get('state')==3 and receipt.get('terminal_unix_ms',0)>0 and
         receipt.get('state_version',{}).get('lineage')==core_lineage and receipt['state_version'].get('generation',0)>0,
         'actual_original_committed_query_receipt_required')
    result=query['target_transfer_control']
    expected_result={'configuration_revision':configuration_revision,'control_revision':control_revision+1,
                     'target':target,'paused':True,'applies_to_new_connections':True}
    if control_revision != 0:expected_result['previous_control_revision']=control_revision
    need(result==expected_result,'original_pause_result_matches_all_reviewed_fields')
    return {'criterion':'netpilot.owned-download-pause-original-intent-chain.v1','original_pause_intent_chain_validated':True,
            'mutation_ref':ref,'command':command,'terminal_receipt':receipt,'query_result':result,
            'after_snapshot_sha256':hashlib.sha256(after_snapshot).hexdigest(),'after_disk_sha256':hashlib.sha256(after_file).hexdigest(),
            'CoreSQLite_census_checked':False,'native_or_HTTP_checked':False,'raw_strict_runtime_retention_passed':False,'whole_retention_pass':False}


def verify_captured_pause(*,protocol:Protocol,before_root:Path,after_root:Path,report:dict,profile_id:str,target:dict,
        configuration_revision:str,control_revision:int,core_lineage:str)->dict:
    """Roots must already be original-TAR/coherent-projection bound by the outer verifier."""
    run=report['run_id'];need(re.fullmatch('[0-9a-f]{16}',run),'actual_original_run')
    reference=report['owned_pause_intent_evidence'];relative='preserved-download-pause/'+run+'/manifest.json'
    need(reference['relativeManifest']==relative,'own_original_manifest_path')
    root=after_root/'no_backup'/'preserved-download-pause'/run
    manifest_path=root/'manifest.json';need(manifest_path.is_file() and not manifest_path.is_symlink() and manifest_path.stat().st_size<=2*1024**2,'bounded_original_manifest')
    manifest_raw=manifest_path.read_bytes();need(hashlib.sha256(manifest_raw).hexdigest()==reference['manifestSHA256'],'original_manifest_SHA')
    manifest=json_bytes(manifest_raw)
    need(manifest['schema']=='netpilot.preserved-download-pause.manifest.v1' and manifest['run']==run and manifest['profileId']==profile_id and
         manifest['controlSchemaFingerprint']==protocol.fingerprint and manifest['configurationRevision']==configuration_revision and
         manifest['controlRevisionUnsigned']==str(control_revision) and manifest['originalCoreLineage']==core_lineage and
         manifest['rawCaptureValidated'] is True and manifest['captureCount']==2 and manifest['typedOriginalCount']==1 and
         manifest['rawCaptureFailureObserved'] is False and manifest['finalDiskObservedBeforeClose'] is True,'original_single_pause_capture_manifest')
    def original(record):
        name=record['name'];need(re.fullmatch(r'[A-Za-z0-9_.-]+',name),'bounded_original_member_name')
        path=root/name;need(path.is_file() and not path.is_symlink() and path.stat().st_size<=40*1024,'regular_original_member')
        raw=path.read_bytes();need(len(raw)==record['bytes'] and hashlib.sha256(raw).hexdigest()==record['sha256'],'original_member_bytes_changed');return raw
    def disk(parent):
        path=parent/'no_backup/netpilot-target-intent/intent.pb'
        need(not path.is_symlink(),'original_intent_symlink')
        return path.read_bytes() if path.exists() else None
    before=disk(before_root);after=disk(after_root);need(after is not None,'actual_final_empty_tombstone_required')
    need((manifest['beforeDisk']['state']=='absent' and before is None) or
         (manifest['beforeDisk']['state']=='present' and original(manifest['beforeDisk'])==before),'before_TAR_disk_identity')
    need(manifest['afterDisk']['state']=='present' and original(manifest['afterDisk'])==after,'after_TAR_disk_identity')
    for directory in (before_root,after_root):
        path=directory/'no_backup/netpilot-rule-drafts/documents.pb'
        need(not path.is_symlink(),'original_draft_symlink')
        value=hashlib.sha256(path.read_bytes()).hexdigest() if path.exists() else 'absent'
        need(value==manifest['originalRuleDraftSHA256OrAbsent'],'all_original_rule_draft_bytes_preserved')
    need(protocol.decode('RuntimeTargetIdentity',original(manifest['target']))==target,'actual_typed_target')
    rows=manifest['intentCaptureRecords'];need(len(rows)==2 and [r['ordinal'] for r in rows]==[0,1],'original_capture_order')
    return validate_pause_intent_chain(protocol=protocol,profile_id=profile_id,target=target,configuration_revision=configuration_revision,
        control_revision=control_revision,core_lineage=core_lineage,before_snapshot=original(manifest['beforeSnapshot']),before_file=before,
        typed_pending_snapshot=original(manifest['typedPendingSnapshot']),typed_original_intent=original(manifest['typedOriginalIntent']),
        captures=[original(row) for row in rows],after_snapshot=original(manifest['afterSnapshot']),after_file=after,
        query_response=original(manifest['originalQueryMutationResponse']))
