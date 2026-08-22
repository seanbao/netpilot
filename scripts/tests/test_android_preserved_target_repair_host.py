"""Tiny synthetic SQLite+real-descriptor Host leaf tests; never phone/whole proof."""
import base64
import copy
import hashlib
import importlib.util
from pathlib import Path
import sqlite3
import tempfile
import unittest

from scripts.tests.test_android_preserved_target_repair_intent_chain import PROTOCOL, encode
from scripts.targetlab.verify_scoped_authority_fair20_report import go_json

ENTRY=Path(__file__).resolve().parents[1]/'android_preserved_target_repair_host.py'
SPEC=importlib.util.spec_from_file_location('synthetic_target_host_leaf',ENTRY)
HOST=importlib.util.module_from_spec(SPEC);SPEC.loader.exec_module(HOST)
H='h1:'+'a'*32;C='s1:'+'b'*32;PROFILE='synthetic-own-profile';LAB='1'*16;CONFIG='sha256:'+'c'*64
ART='d'*64;CONTENT='sha256:'+'e'*64;OWNER='rm1:'+'f'*32+':1';PROCESS='pe1:'+'9'*64

def version(lineage,generation):return {'lineage':lineage,'generation':generation}
def cursor(token,generation,updated):return {'ref':{'opaque_id':token,'generation':generation},'revision':1,'updated_unix_ms':updated}
def ref(created,operation,payload):return {'logical_id':f'm1:{created}:{created+86400000}:'+str(operation-211)*32,
    'operation':operation,'payload_fingerprint':'sha256:'+hashlib.sha256(payload).hexdigest(),'created_unix_ms':created,'expires_unix_ms':created+86400000}
def sql_cursor(row,prefix,value):
    if value:
        row.update({prefix+'_token':value['ref']['opaque_id'],prefix+'_generation':value['ref']['generation'],
                    prefix+'_revision':value['revision'],prefix+'_updated_unix_ms':value['updated_unix_ms']})
def artifact(row,prefix,value):
    if value:row.update({prefix+'_sha256':value['sha256'],prefix+'_size_bytes':value['size_bytes'],prefix+'_source_lineage':value['source_state_version']['lineage'],
        prefix+'_source_generation':value['source_state_version']['generation'],prefix+'_smart_routing':int(value['smart_routing'])})

def make_effect(command,ordinal,kind,target,desired,descriptor,applied,cleanup,created,observed):
    row=dict.fromkeys(HOST.HOST_COMMAND_EFFECTS_COLUMNS)
    row.update(effect_id='e1:'+HOST._digest('android-host-effect-v1',command['logical_id']+':'+str(ordinal))[:32],
        command_logical_id=command['logical_id'],command_ordinal=ordinal,command_operation={212:'OPERATION_START_TUNNEL',213:'OPERATION_STOP_TUNNEL'}[command['operation']],
        command_payload_fingerprint=command['payload_fingerprint'],command_created_unix_ms=command['created_unix_ms'],
        command_expires_unix_ms=command['expires_unix_ms'],kind=kind,state='succeeded',attempt=1,lease_owner='synthetic-worker',
        lease_until_unix_ms=observed+1000,created_unix_ms=created,updated_unix_ms=observed+1,terminal_unix_ms=observed+1,
        last_proof_outcome='succeeded',last_proof_observed_unix_ms=observed,
        last_proof_external_witness='core:start-artifact' if kind=='prepare_start_artifact' else 'native:'+kind,
        last_proof_native_runtime_fence_fingerprint=None if kind=='prepare_start_artifact' else 'sha256:'+'0'*64)
    for prefix,value in (('target',target),('desired',desired),('cleanup',cleanup),('last_proof_cleanup',cleanup)):sql_cursor(row,prefix,value)
    for prefix,value in (('desired_artifact',descriptor),('applied_artifact',applied),('last_proof_desired_artifact',descriptor)):artifact(row,prefix,value)
    if kind!='prepare_start_artifact':row['lease_owner']='android-durable-host:'+PROCESS
    row['last_proof_id']='p1:'+HOST._digest('android-host-effect-proof-v1',row['effect_id']+':1:succeeded')[:32]
    row['last_proof_claim_fingerprint']=HOST._claim(row,kind=='prepare_start_artifact')
    return row

def command_row(reference,receipt,payload):
    row=dict.fromkeys(HOST.HOST_COMMANDS_COLUMNS)
    row.update(logical_id=reference['logical_id'],operation={212:'OPERATION_START_TUNNEL',213:'OPERATION_STOP_TUNNEL'}[reference['operation']],
        payload_fingerprint=reference['payload_fingerprint'],canonical_payload=payload.decode(),phase='settled',state='committed',
        created_unix_ms=reference['created_unix_ms'],updated_unix_ms=receipt['terminal_unix_ms'],expires_unix_ms=reference['expires_unix_ms'],
        terminal_unix_ms=receipt['terminal_unix_ms'],result_json='{}')
    sql_cursor(row,'target',receipt['tunnel_session']);return row

def make_case(folder,absent=False):
    previous=None if absent else cursor('1'*64,4,10000)
    expectation={'absent':True} if absent else {'session':previous}
    base={'lifecycle':{'state':1,'session':expectation,'host_state_version':version(H,10)},
          'runtime':{'host_runtime_active':False,'ingress_active':False,'control_endpoint_active':False}}
    payload=go_json({'expected_host_state_version':version(H,10),'expected_tunnel':expectation,'profile_id':PROFILE,'smart_routing':True},sort=True)
    start_ref=ref(20000,212,payload)
    running_cursor=cursor(HOST._digest('android-host-start-session-v1',start_ref['logical_id']),1 if absent else 5,20020)
    start={'ref':start_ref,'state':3,'phase':4,'tunnel_session':running_cursor,'updated_unix_ms':20400,'terminal_unix_ms':20400,'host_state_version':version(H,20)}
    identity={'config_sha256':ART,'source_state_version':version(C,5),'smart_routing':True}
    running={'lifecycle':{'state':4,'session':{'session':running_cursor},'host_state_version':version(H,22),'profile_id':PROFILE,
                         'artifact_apply':{'state':3,'applied_artifact':identity}},
             'runtime':{'host_runtime_active':True,'ingress_active':True,'control_endpoint_active':True,'native_owner_confirmed':True,
                        'monitor':{'route_authority_source':{'owner_epoch':OWNER,'artifact_sha256':'sha256:'+ART,'profile_id':PROFILE}}}}
    stop_payload=go_json({'expected_host_state_version':version(H,22),'expected_tunnel':running_cursor,'reason':'TUNNEL_STOP_REASON_USER'},sort=True)
    stop_ref=ref(30000,213,stop_payload)
    stopped_cursor=cursor(HOST._digest('android-host-stopped-session-v1',stop_ref['logical_id']),running_cursor['ref']['generation']+1,30010)
    stop={'ref':stop_ref,'state':3,'phase':4,'tunnel_session':running_cursor,'updated_unix_ms':30400,'terminal_unix_ms':30400,'host_state_version':version(H,30)}
    descriptor={'sha256':ART,'size_bytes':123,'source_state_version':version(C,5),'smart_routing':True}
    effects=[make_effect(start_ref,1,'prepare_start_artifact',previous,None,descriptor,None,None,20010,20100),
             make_effect(start_ref,2,'start_native_tunnel',previous,running_cursor,descriptor,None,None,20101,20300),
             make_effect(stop_ref,1,'stop_native_tunnel',running_cursor,stopped_cursor,None,descriptor,running_cursor,30010,30300)]
    native=[]
    for effect,resource in ((effects[1],2),(effects[2],4)):
        row=dict.fromkeys(HOST.NATIVE_RUNTIME_RECEIPTS_COLUMNS)
        row.update(authority_singleton=1,effect_id=effect['effect_id'],attempt=1,claim_fingerprint=effect['last_proof_claim_fingerprint'],
            kind=effect['kind'],process_epoch=PROCESS,service_generation=7,origin='service_dispatch',phase='succeeded',
            resource_revision=resource,registered_unix_ms=effect['created_unix_ms'],recorded_unix_ms=effect['last_proof_observed_unix_ms']-1,
            external_witness_id=effect['last_proof_external_witness'])
        if effect is effects[1]:
            sql_cursor(row,'outcome',running_cursor)
            row.update(outcome_artifact_sha256=ART,outcome_artifact_size_bytes=123,outcome_source_lineage=C,
                       outcome_source_generation=5,outcome_smart_routing=1)
        native.append(row)
    old=dict.fromkeys(HOST.HOST_COMMANDS_COLUMNS)
    old.update(logical_id='synthetic-original-command',operation='OPERATION_STOP_TUNNEL',payload_fingerprint='sha256:'+'1'*64,canonical_payload='{}',
               phase='settled',state='committed',created_unix_ms=1,updated_unix_ms=2,expires_unix_ms=3,terminal_unix_ms=2,result_json='{}')
    rows_before={'host_commands':[old],'host_command_effects':[], 'host_command_effect_manifests':[],
        'tunnel_session':[],'host_lifecycle_ownership':[dict.fromkeys(HOST.HOST_LIFECYCLE_OWNERSHIP_COLUMNS)],
        'host_history_cardinality':[{'singleton':1,'command_count':1,'effect_count':0,'mutation_revision':10,'sealed_revision':10}],
        'native_runtime_receipts':[],'native_runtime_state':[]}
    rows_before['host_lifecycle_ownership'][0]['singleton']=1
    def stopped_row(value,source):
        row=dict.fromkeys(HOST.TUNNEL_SESSION_COLUMNS);row.update(singleton=1,phase='stopped',token=value['ref']['opaque_id'],
            generation=value['ref']['generation'],revision=1,updated_unix_ms=value['updated_unix_ms'],runtime_apply_state='not_required',runtime_error='',runtime_recovery_required=0,
            runtime_target_lineage=source['lineage'],runtime_target_generation=source['generation']);return row
    if previous:rows_before['tunnel_session']=[stopped_row(previous,version(C,1))]
    rows_after=copy.deepcopy(rows_before)
    rows_after['host_commands']+=[command_row(start_ref,start,payload),command_row(stop_ref,stop,stop_payload)]
    rows_after['host_command_effects']=effects
    rows_after['tunnel_session']=[stopped_row(stopped_cursor,version(C,5))]
    rows_after['host_history_cardinality']=[{'singleton':1,'command_count':3,'effect_count':3,'mutation_revision':30,'sealed_revision':30}]
    for reference,count in ((start_ref,2),(stop_ref,1)):
        rows_after['host_command_effect_manifests'].append({'command_logical_id':reference['logical_id'],
            'command_operation':{212:'OPERATION_START_TUNNEL',213:'OPERATION_STOP_TUNNEL'}[reference['operation']],'command_payload_fingerprint':reference['payload_fingerprint'],
            'command_created_unix_ms':reference['created_unix_ms'],'command_expires_unix_ms':reference['expires_unix_ms'],'effect_count':count,'last_ordinal':count})
    rows_after['native_runtime_receipts']=native
    state=dict.fromkeys(HOST.NATIVE_RUNTIME_STATE_COLUMNS);state.update(singleton=1,process_epoch=PROCESS,process_started_unix_ms=1000,
        lifecycle='detached',resource_revision=6,updated_unix_ms=30350,external_witness_id='native:detached')
    rows_after['native_runtime_state']=[state]
    paths=[]
    for index,rows in enumerate((rows_before,rows_after)):
        root=Path(folder)/('before' if index==0 else 'after');dbpath=root/'no_backup/netpilot-platform-state-v1.db';dbpath.parent.mkdir(parents=True)
        with sqlite3.connect(dbpath) as db:
            db.execute('CREATE TABLE platform_meta(singleton INTEGER,host_lineage TEXT,host_generation INTEGER)')
            db.execute('INSERT INTO platform_meta VALUES(1,?,?)',(H,10 if index==0 else 30))
            for name,values in rows.items():
                cols=getattr(HOST,name.upper()+'_COLUMNS')
                integer_names={'singleton','authority_singleton','generation','revision','attempt','error_retryable','outcome_smart_routing','smart_routing','runtime_recovery_required'}
                def typ(k):return 'INTEGER' if k in integer_names or k.endswith(('_unix_ms','_generation','_revision','_ordinal','_count','_bytes','_smart_routing','_permission_result')) else 'TEXT'
                db.execute('CREATE TABLE '+name+'('+','.join(k+' '+typ(k) for k in cols)+')')
                for row in values:db.execute('INSERT INTO '+name+' VALUES('+','.join('?' for _ in cols)+')',tuple(row[k] for k in cols))
        paths.append(root)
    report={'run_id':LAB,'temporary_profile_id':PROFILE,'configuration_revision':CONFIG,'profile_yaml_sha256':CONTENT[7:],
            'owner_epoch':OWNER,'applied_artifact_sha256':ART,'session_generation':running_cursor['ref']['generation'],'session_revision':1}
    for key,name,value in [('owned_start_baseline_protobuf_base64','TunnelStatusResponse',base),('owned_start_terminal_protobuf_base64','HostCommandReceipt',start),
         ('owned_stop_expected_protobuf_base64','TunnelStatusResponse',running),('owned_stop_terminal_protobuf_base64','HostCommandReceipt',stop),
         ('owned_stop_successor_protobuf_base64','TunnelSessionCursor',stopped_cursor)]:report[key]=base64.b64encode(encode(name,value)).decode()
    config={'profile_id':PROFILE,'configuration_revision':CONFIG,'state_version':version(C,5)}
    args={'protocol':PROTOCOL,'before_root':paths[0],'after_root':paths[1],'outer_report':report,'profile_id':PROFILE,
          'fixture_content_sha256':CONTENT,'runtime_config':config,'preferences':{'smart_routing':True},'target_lab_run':LAB,
          'core_facts':{'Core_census_validated':True,'mutations':{},'runtime_config':config,'fixture_content_sha256':CONTENT}}
    return args,start_ref,stop_ref,effects

class HostCensusTest(unittest.TestCase):
    def test_complete_synthetic_SQL_delta_binds_new_Stop_successor_and_source_without_whole_claim(self):
        for absent in (False,True):
            with self.subTest(absent=absent),tempfile.TemporaryDirectory() as folder:
                args,start,stop,_=make_case(folder,absent);original=copy.deepcopy(args['outer_report'])
                result=HOST.validate_target_repair_host(**args)
                self.assertTrue(result['Host_census_validated']);self.assertFalse(result['whole_retention_pass'])
                self.assertTrue(result['NativeReceiptSQL_checked']);self.assertTrue(result['currentNativeState_bound'])
                self.assertEqual(PROFILE,result['expected_native_owner']['profile_id'])
                self.assertNotEqual(start['logical_id'],stop['logical_id']);self.assertEqual(original,args['outer_report'])

    def sql_negative(self,statement,parameters=()):
        with tempfile.TemporaryDirectory() as folder:
            args,_,_,_=make_case(folder)
            with sqlite3.connect(args['after_root']/'no_backup/netpilot-platform-state-v1.db') as db:db.execute(statement,parameters)
            with self.assertRaises(HOST.TargetRepairHostError):HOST.validate_target_repair_host(**args)

    def test_original_rows_cannot_change_type_content_or_disappear(self):
        self.sql_negative("UPDATE host_commands SET result_json=? WHERE logical_id='synthetic-original-command'",(b'{}',))
        self.sql_negative("DELETE FROM host_commands WHERE logical_id='synthetic-original-command'")

    def test_unknown_missing_duplicate_command_or_effect_is_rejected(self):
        for sql in ["INSERT INTO host_commands SELECT * FROM host_commands WHERE logical_id='synthetic-original-command'",
            "UPDATE host_commands SET logical_id='foreign' WHERE operation='OPERATION_START_TUNNEL'",
            "DELETE FROM host_command_effects WHERE kind='stop_native_tunnel'",
            "INSERT INTO host_command_effects SELECT * FROM host_command_effects WHERE kind='stop_native_tunnel'",
            "UPDATE host_command_effects SET command_logical_id='foreign' WHERE kind='stop_native_tunnel'",
            "UPDATE host_command_effect_manifests SET effect_count=3 WHERE command_operation='OPERATION_START_TUNNEL'"]:
            with self.subTest(sql=sql):self.sql_negative(sql)

    def test_canonical_ref_terminal_full_cursor_and_successor_tampering_is_rejected(self):
        for sql in ["UPDATE host_commands SET canonical_payload='{}' WHERE operation='OPERATION_START_TUNNEL'",
            "UPDATE host_commands SET payload_fingerprint='sha256:foreign' WHERE operation='OPERATION_STOP_TUNNEL'",
            "UPDATE host_commands SET state='unknown' WHERE operation='OPERATION_STOP_TUNNEL'",
            "UPDATE host_commands SET target_revision=2 WHERE operation='OPERATION_STOP_TUNNEL'",
            "UPDATE host_command_effects SET desired_token=target_token WHERE kind='stop_native_tunnel'",
            "UPDATE host_command_effects SET desired_updated_unix_ms=desired_updated_unix_ms+1 WHERE kind='stop_native_tunnel'"]:
            with self.subTest(sql=sql):self.sql_negative(sql)

    def test_artifact_Core_source_claim_proof_and_native_receipt_mismatches_are_rejected(self):
        for sql in ["UPDATE host_command_effects SET applied_artifact_source_generation=6 WHERE kind='stop_native_tunnel'",
            "UPDATE host_command_effects SET last_proof_claim_fingerprint='sha256:foreign' WHERE kind='start_native_tunnel'",
            "UPDATE host_command_effects SET last_proof_id='p1:foreign' WHERE kind='stop_native_tunnel'",
            "UPDATE host_command_effects SET last_proof_native_runtime_fence_fingerprint=NULL WHERE kind='start_native_tunnel'",
            "UPDATE native_runtime_receipts SET external_witness_id='foreign' WHERE kind='start_native_tunnel'",
            "UPDATE native_runtime_receipts SET outcome_revision=2 WHERE kind='start_native_tunnel'",
            "UPDATE native_runtime_receipts SET phase='unknown' WHERE kind='stop_native_tunnel'",
            "DELETE FROM native_runtime_receipts WHERE kind='stop_native_tunnel'",
            "INSERT INTO native_runtime_receipts SELECT * FROM native_runtime_receipts WHERE kind='stop_native_tunnel'",
            "UPDATE native_runtime_receipts SET service_generation=8 WHERE kind='stop_native_tunnel'",
            "UPDATE native_runtime_state SET active_effect_id='unowned'",
            "UPDATE native_runtime_state SET observed_token='unowned'",
            "UPDATE host_history_cardinality SET sealed_revision=sealed_revision-1",
            "UPDATE host_lifecycle_ownership SET execution_owner_logical_id='foreign'"]:
            with self.subTest(sql=sql):self.sql_negative(sql)

    def test_all_successful_stopped_runtime_projection_fields_are_bound(self):
        for key,value in [('runtime_apply_state','failed'),('runtime_target_lineage',H),('runtime_target_generation',6),
            ('runtime_applied_lineage',C),('runtime_applied_generation',5),('runtime_error','foreign'),('runtime_recovery_required',1)]:
            with self.subTest(key=key):self.sql_negative('UPDATE tunnel_session SET '+key+'=?',(value,))

    def test_Host_and_Core_authority_domains_cannot_be_interchanged(self):
        self.sql_negative('UPDATE platform_meta SET host_lineage=?',(C,))
        self.sql_negative("UPDATE host_command_effects SET desired_artifact_source_lineage=? WHERE kind='start_native_tunnel'",(H,))

    def test_consistently_forged_terminal_cannot_precede_original_ref_or_effects(self):
        for symbol,key,created in [('OPERATION_START_TUNNEL','owned_start_terminal_protobuf_base64',20000),
                                   ('OPERATION_STOP_TUNNEL','owned_stop_terminal_protobuf_base64',30000)]:
            for forged in (created-1,created+1):
                with self.subTest(symbol=symbol,forged=forged),tempfile.TemporaryDirectory() as folder:
                    args,_,_,_=make_case(folder)
                    terminal=PROTOCOL.decode('HostCommandReceipt',base64.b64decode(args['outer_report'][key]))
                    terminal['terminal_unix_ms']=terminal['updated_unix_ms']=forged
                    args['outer_report'][key]=base64.b64encode(encode('HostCommandReceipt',terminal)).decode()
                    with sqlite3.connect(args['after_root']/'no_backup/netpilot-platform-state-v1.db') as db:
                        db.execute('UPDATE host_commands SET updated_unix_ms=?,terminal_unix_ms=? WHERE logical_id=?',(forged,forged,terminal['ref']['logical_id']))
                    with self.assertRaisesRegex(HOST.TargetRepairHostError,'Host_terminal_precedes_'):
                        HOST.validate_target_repair_host(**args)

    def test_persisted_command_operation_requires_real_protoSymbol_not_slug(self):
        self.sql_negative("UPDATE host_commands SET operation='start_tunnel' WHERE operation='OPERATION_START_TUNNEL'")
        self.sql_negative("UPDATE host_command_effects SET command_operation='stop_tunnel' WHERE kind='stop_native_tunnel'")
        self.sql_negative("UPDATE host_command_effect_manifests SET command_operation='start_tunnel' WHERE command_operation='OPERATION_START_TUNNEL'")

    def test_native_process_epoch_is_the_original_claim_lease_domain(self):
        self.sql_negative("UPDATE native_runtime_receipts SET process_epoch='foreign'")
        self.sql_negative("UPDATE native_runtime_state SET process_epoch='foreign'")
        self.sql_negative("UPDATE native_runtime_state SET detail='foreign'")

    def test_missing_or_foreign_typed_originals_do_not_become_allowlists(self):
        for key in ('owned_start_baseline_protobuf_base64','owned_start_terminal_protobuf_base64','owned_stop_expected_protobuf_base64',
                    'owned_stop_terminal_protobuf_base64','owned_stop_successor_protobuf_base64'):
            with self.subTest(key=key),tempfile.TemporaryDirectory() as folder:
                args,_,_,_=make_case(folder);args['outer_report'].pop(key)
                with self.assertRaises(HOST.TargetRepairHostError):HOST.validate_target_repair_host(**args)
        with tempfile.TemporaryDirectory() as folder:
            args,_,_,_=make_case(folder);args['core_facts']['Core_census_validated']=False
            with self.assertRaises(HOST.TargetRepairHostError):HOST.validate_target_repair_host(**args)

if __name__=='__main__':unittest.main()
