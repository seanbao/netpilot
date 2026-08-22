"""Synthetic complete-case evidence only: real descriptor, no phone/native/network."""
import base64
import copy
from datetime import datetime, timezone
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import unittest

from scripts.targetlab.verify_scoped_authority_fair20_report import Protocol

ROOT = Path(os.environ.get('NETPILOT_NATIVE_LEAF_REPO', Path(__file__).resolve().parents[2]))
SPEC = importlib.util.spec_from_file_location('native_leaf_under_test', Path(__file__).resolve().parents[1]/'android_preserved_target_repair_native.py')
LEAF = importlib.util.module_from_spec(SPEC); SPEC.loader.exec_module(LEAF)
P = Protocol((ROOT/'contracts/netpilot/v1/schema.pb').read_bytes())
H = 'a'*64
TARGET = {'kind':'domain','value':'www.baidu.com','port':443,'protocol':'tcp','family':'any'}


def vi(value):
    out=bytearray()
    while value>127: out.append(value&127|128); value>>=7
    out.append(value); return bytes(out)


def encode(name,value):
    name=name if name.startswith('netpilot.') else 'netpilot.v1.'+name
    result=b''
    for number,f in sorted(P.messages[name].items()):
        if f['name'] not in value: continue
        item=value[f['name']]
        for entry in item if f['label']==3 else [item]:
            if f['type']==11: entry=encode(f['target'],entry)
            if isinstance(entry,(int,bool)): result+=vi(number<<3)+vi(int(entry))
            else:
                if isinstance(entry,str): entry=entry.encode()
                result+=vi(number<<3|2)+vi(len(entry))+entry
    return result


def b64(name,value): return base64.b64encode(encode(name,value)).decode()


def params(mode='temporary_ui'):
    body=hashlib.sha256(b'ok').hexdigest()
    owner={'profile_id':'synthetic-owned','profile_content_sha256':'sha256:'+H,'artifact_sha256':H,'owner_epoch':'rm1:'+'b'*32+':1',
           'source_state_version':{'lineage':'s1:'+'c'*32,'generation':2},'host_lineage':'h1:'+'d'*32,
           'session_cursor':{'ref':{'opaque_id':'synthetic-session','generation':1},'revision':1,'updated_unix_ms':1},
           'configuration_revision':'synthetic-config','run_id':'1'*16}
    fixture={'synthetic_fixture_only':True,'manifest':{'run_id':'1'*16},'proxy_name':'TargetLabProxy',
             'public_probe':{'host':'www.baidu.com','path':'/favicon.ico','address':'8.8.8.8','body_sha256':body,'body_bytes':2}}
    outer={'run_id':'1'*16,'owner_epoch':owner['owner_epoch'],'temporary_profile_id':owner['profile_id'],'applied_artifact_sha256':H,
           'profile_yaml_sha256':H,'configuration_revision':owner['configuration_revision'],'policy_sha256':'sha256:'+H,
           'initial_native_snapshot':{'installed':True,'enforcement_mode':'enforce','owner_epoch':owner['owner_epoch'],'profile_id':owner['profile_id'],
                                      'profile_content_sha256':'sha256:'+H,'policy_sha256':'sha256:'+H,'catalog_identity_sha256':'sha256:'+H,'default_entry_absent':True,'default_plan':None}}
    return dict(protocol=P,mode=mode,profile_id=owner['profile_id'],target=copy.deepcopy(TARGET),fixture=fixture,outer_report=outer,
                flow_report={'requests':[],'exchanges':[],'scoped_preparation_exchanges':[]},typed_intents=[],expected_native_owner=owner)


def publication(args): return {'owner_epoch':args['expected_native_owner']['owner_epoch'],'artifact_sha256':'sha256:'+H,'native_epoch':7,'rule_revision':'rule-v1','proxy_revision':'proxy-v1'}


def context(args,root='DIRECT',observed=1010000):
    selected={'candidate_reference':'candidate-'+root,'direction':'direct' if root=='DIRECT' else 'proxy','root_name':root,'adapter_chain':[root]}
    grant={'profile_id':args['profile_id'],'profile_content_sha256':'sha256:'+H,'configuration_revision':'synthetic-config','record_id':'synthetic-grant','record_revision':1,'record_sha256':'sha256:'+H}
    return {'grant':grant,'target':copy.deepcopy(TARGET),'capture_reference':'synthetic-capture','observation_reference':'synthetic-observation',
            'rule_space':'main','actual_rule_index':0,'rule_fingerprint':'synthetic-rule-fp','original_adapter':'TargetLabProxy',
            'publication':publication(args),'selected_candidate':selected,'candidates':[selected],
            'network_context_id':'synthetic-network','dns_context_id':'synthetic-dns',
            'original_candidate_reference':'candidate-TargetLabProxy',
            'observation':{'attempt_reference':'synthetic-attempt','started_at_unix_ms':observed,'settled_at_unix_ms':observed+5,'dial_outcome':'returned_connection'},
            'verified_addresses':[{'address':'8.8.8.8','verification_identity_sha256':'sha256:'+H}]}


def request(args,label,start,winner='DIRECT',success=True,live=True):
    index=len(args['flow_report']['requests'])+1
    row={'request_id':'req-'+f'{index:032x}','label':label,'hostname':'www.baidu.com','port':443,'protocol':'tcp',
         'expected_body_sha256':args['fixture']['public_probe']['body_sha256'],'expected_body_bytes':2,'started_unix_ms':start,'ended_unix_ms':start+10,
         'elapsed_ms':10,'success':success,'application_tcp_connected':True,'application_local_port':32000+index,
         'http_request_state':'sent' if success else 'not_started'}
    if success: row.update(tls_identity_verified=True,tls_identity_status='verified',tls_trust='platform_default_trust_store_and_https_hostname',
                           tls_leaf_sha256=H,http_status=200,observed_http_status=200,observed_content_length=2,complete_response_bytes=2,observed_body_bytes=2,
                           response_body_sha256=args['fixture']['public_probe']['body_sha256'],observed_body_sha256=args['fixture']['public_probe']['body_sha256'])
    else: row.update(failure_phase='tls_identity')
    if live:
        row['native_flow']={'id':'synthetic-flow-'+str(index),'state':'active','start':datetime.fromtimestamp(start/1000,timezone.utc).isoformat(),
                            'chains':[winner],'metadata':{'sourcePort':str(row['application_local_port']),'host':'www.baidu.com','destinationPort':'443','destinationIP':'8.8.8.8',
                            'routeOwnerEpoch':args['expected_native_owner']['owner_epoch'],'routeCatalogIdentitySha256':'sha256:'+H,
                            'routeResolutionKind':'concrete_rule','routeResolutionMode':'rule','routeOriginalAdapter':'TargetLabProxy','routeMatchedAdapter':'TargetLabProxy',
                            'routeRuleSpace':'main','routeRuleIndexKnown':True,'routeRuleIndex':0,'routeRuleFingerprint':'synthetic-rule-fp',
                            'routeAuthorityEpoch':7,'routeAuthorityRuleRevision':'rule-v1','routeAuthorityProxyRevision':'proxy-v1'}}
    args['flow_report']['requests'].append(row); return row


def exchange(args,operation,command,result,completed,ref=None):
    q={'protocol_version':1,'schema_fingerprint':P.fingerprint,'request_id':'synthetic-rpc-'+str(len(args['flow_report']['exchanges'])),'execute':{operation:command}}
    if ref: q['mutation_ref']=ref
    a={'protocol_version':1,'schema_fingerprint':P.fingerprint,'request_id':q['request_id'],'completed_unix_ms':completed,'execute':{operation:result}}
    args['flow_report']['exchanges'].append({'label':'synthetic-original','request_base64':b64('RequestEnvelope',q),'response_base64':b64('ResponseEnvelope',a)})


def temporary(args,rid,root='DIRECT',created=1020100,state=1,observed=1030020,use=None):
    source=context(args,root)
    record={'record_id':rid,'record_revision':1 if state==1 else 2,'record_sha256':'sha256:'+H,'state':state,
            'created_at_unix_ms':created,'expires_at_unix_ms':created+300000,'scoped':{'record_id':rid,'revision':1,'identity_sha256':'sha256:'+H,
            'profile_id':args['profile_id'],'created_at_unix_ms':created,'expires_at_unix_ms':created+300000,'source':source},
            'execution_status':{'state':3 if state==1 else 4,'record_id':rid,'record_revision':1,'record_identity_sha256':'sha256:'+H,
            'owner_epoch':args['expected_native_owner']['owner_epoch'],'installation_reference':'synthetic-install-'+rid,'observed_at_unix_ms':observed}}
    if use:
        record['scoped_recent_uses']=[{'record_id':rid,'record_revision':1,'record_sha256':'sha256:'+H,'candidate_reference':source['selected_candidate']['candidate_reference'],
            'adapter_chain':[root],'original_destination_ip':'8.8.8.8','destination_ip':'8.8.8.8','dial_outcome':'returned_connection','upload_bytes':1,'download_bytes':2,
            'started_at_unix_ms':use['started_unix_ms'],'settled_at_unix_ms':use['ended_unix_ms']}]
    return record


def read_temp(args,records,completed):
    result={'profile_id':args['profile_id'],'configuration_revision':'synthetic-config','complete':True,'source_state_version':{'lineage':'s1:'+'c'*32,'generation':3},'records':records}
    command={'target_slot':{'profile_id':args['profile_id'],'target':TARGET}}
    exchange(args,'read_runtime_temporary_target_route',command,result,completed)


def comparison(args):
    ticket={'verification_id':'synthetic-actual-native-ticket','source':{'capture_id':'synthetic-capture','owner_epoch':args['expected_native_owner']['owner_epoch'],
            'artifact_sha256':'sha256:'+H,'android_network_generation':1,'network_generation':1,'dns_epoch':1,'network_context_id':'synthetic-network','dns_context_id':'synthetic-dns'}}
    contract={'path':'/favicon.ico','status_code':200,'body_sha256':args['fixture']['public_probe']['body_sha256'],'body_limit':2}
    begin={'ticket':ticket,'profile_id':args['profile_id'],'target':TARGET,'timeout_ms':12000,'deadline_unix_ms':1030000,'http_contract':contract,
           'scoped_capture_reference':'synthetic-capture','scoped_selected_candidate_reference':'candidate-DIRECT'}
    contract_id=hashlib.sha256(json.dumps({'Target':TARGET,'Method':'GET','Contract':{'id':'',**contract}},separators=(',',':')).encode()).hexdigest()
    original={'path':'candidate-TargetLabProxy','target':TARGET,'context_valid':True,'elapsed_ms':3,'actual_adapter':'TargetLabProxy','actual_chain':['TargetLabProxy'],
              'layers':[{'name':'adapter','outcome':'returned_connection'},{'name':'tls','outcome':'failed'}]}
    selected={'path':'candidate-DIRECT','target':TARGET,'context_valid':True,'elapsed_ms':3,'actual_adapter':'DIRECT','actual_chain':['DIRECT'],'certificate_sha256':H,
              'http_contract_id':contract_id,'http_status':200,'body_bytes':2,'body_complete':True,'body_sha256':contract['body_sha256'],
              'layers':[{'name':'adapter','outcome':'returned_connection'},{'name':'tls','outcome':'verified'},{'name':'http','outcome':'verified'}]}
    answer={'ticket':ticket,'profile_id':args['profile_id'],'target':TARGET,'fixed_destination_ip':'8.8.8.8','disposition':'completed','reason_code':'checks_finished',
            'manual_scope':'manual_target_observed_native_context','comparison_identity_sha256':'sha256:'+H,'rule_fingerprint':'synthetic-rule-fp',
            'started_unix_ns':1020000000000,'ended_unix_ns':1020010000000,'results':[original,selected]}
    return begin,answer


def ui(mode='temporary_ui'):
    args=params(mode); flow=args['flow_report']; begin,answer=comparison(args)
    history=request(args,'history-first-tls-failure',1000000,'TargetLabProxy',False)
    fresh=request(args,'original-tls-failure',1010000,'TargetLabProxy',False)
    flow.update(history_request_id=history['request_id'],fresh_source_request_id=fresh['request_id'],
                ui_scoped_verification_request_protobuf_base64=b64('VerifyRuntimeTargetRequest',{'query':begin['ticket']}),
                ui_scoped_verification_response_protobuf_base64=b64('VerifyRuntimeTargetResponse',answer),ui_native_comparison_json_raw=json.dumps(answer))
    if mode=='persistent_ui': return persistent(args,begin,answer)
    future=request(args,'temporary-direct',1030000)
    restored=request(args,'automatic-after-revoke',1050000)
    record=temporary(args,'synthetic-record',use=future)
    final=copy.deepcopy(record);final.update(state=2,record_revision=2);final['execution_status'].update(state=4,observed_at_unix_ms=1040000)
    read_temp(args,[record],1030020);read_temp(args,[final],1050020)
    args['typed_intents']=[{'verification':begin},{'temporary_route_apply':{'reviewed_scoped_context':record['scoped']['source']}},
                           {'temporary_route_revoke':{'command':{'record_id':record['record_id']}}}]
    for index,intent in enumerate(args['typed_intents']): intent.update(intent_id='toi1_'+f'{index+1:032x}',created_unix_ms=1019900+index)
    return args


def persistent(args,begin,answer):
    flow=args['flow_report']; future=request(args,'persistent-UI-independent-future-complete-http',1030000)
    restored=request(args,'persistent-UI-after-Rules-revoke-original-path',1050000,'TargetLabProxy',False)
    detached=lambda r:{k:copy.deepcopy(v) for k,v in r.items() if k not in ('actual_adapter','actual_chain')}
    reviewed={'profile_id':args['profile_id'],'profile_content_sha256':'sha256:'+H,'configuration_revision':'synthetic-config','new_connections_only':True,'business_completion':'unconfirmed',
              'scope':{'domains':['www.baidu.com'],'address_prefixes':['8.8.8.8/32']},'recipe':{'original_root':{'name':'TargetLabProxy'},'selected_root':{'name':'DIRECT'},'original_direction':'proxy','selected_direction':'direct'},
              'permissions':{'allow_selected_other_root':True,'proxy_to_direct':True},'rule':{'original_adapter':'TargetLabProxy','rule_space':'main','rule_fingerprint':'synthetic-rule-fp'},
              'created_at_unix_ms':1020011,'review_until_unix_ms':1029000,'evidence':{'target':TARGET,'destination_ip':'8.8.8.8','http_contract':begin['http_contract'],
              'comparison_reference':begin['ticket']['verification_id'],'selected_candidate_reference':'candidate-DIRECT','original':detached(answer['results'][0]),'selected':detached(answer['results'][1]),
              'verified_at_unix_ms':1020010,'valid_until_unix_ms':1100000}}
    active={'record_id':'synthetic-persistent','record_revision':1,'record_sha256':'sha256:'+H,'saved_record_revision':1,'state':1,'scoped':{'record_id':'synthetic-persistent','reviewed':reviewed},
            'execution_status':{'state':'confirmed_active','record_id':'synthetic-persistent','record_revision':1,'record_sha256':'sha256:'+H,'owner_epoch':args['expected_native_owner']['owner_epoch'],'collection_epoch':1}}
    used=copy.deepcopy(active);used['scoped_recent_uses']=[{'record_id':active['record_id'],'record_sha256':'sha256:'+H,'saved_record_revision':1,'activation_revision':1,'collection_epoch':1,
         'target':TARGET,'rule':reviewed['rule'],'destination_ip':'8.8.8.8','adapter_chain':['DIRECT'],'outcome':'stream_complete','upload_bytes':1,'download_bytes':2,'started_at_unix_ms':1030000,'ended_at_unix_ms':1030010}]
    final=copy.deepcopy(used);final.update(state=4,record_revision=2);final['execution_status'].update(state='confirmed_inactive',record_revision=2,observed_at_unix_ms=1040000)
    for role,record,at in [('installed',active,1030020),('future_use',used,1030030),('revoked',final,1050020)]:
        flow['ui_persistent_'+role+'_record_protobuf_base64']=b64('RuntimePersistentRepairRecord',record)
        result={'profile_id':args['profile_id'],'configuration_revision':'synthetic-config','source_state_version':{'lineage':'s1:'+'c'*32,'generation':3},'records':[record]}
        exchange(args,'read_runtime_persistent_repairs',{'profile_id':args['profile_id']},result,at)
    args['typed_intents']=[{'verification':begin},{'persistent_repair_apply':{'command':{'acknowledge_expanded_scope':False,'acknowledge_priority':False,'acknowledge_persistent':True},'scoped':reviewed}},
                           {'persistent_repair_revoke':{'command':{'record_id':active['record_id'],'expected_record_sha256':'sha256:'+H},'scoped':reviewed}}]
    for index,intent in enumerate(args['typed_intents']): intent.update(intent_id='toi1_'+f'{index+1:032x}',created_unix_ms=1019900+index)
    return args


def api():
    args=params('temporary_api_expiry');flow=args['flow_report']
    request(args,'temporary-scoped-source',1000000,success=False,live=False)
    direct=request(args,'temporary-direct',1010000)
    request(args,'automatic-after-revoke',1020000)
    failure=request(args,'exclusive-proxy-no-hidden-fallback',1030000,success=False,live=False)
    request(args,'automatic-after-failed-preference',1040000)
    before=request(args,'temporary-before-expiry',1060000)
    after=request(args,'automatic-after-expiry',1350000)
    records=[temporary(args,'direct',created=1005000,state=2,observed=1015000,use=direct),
             temporary(args,'exclusive','TargetLabProxy',created=1025000,state=2,observed=1035000),
             temporary(args,'expiring',created=1049000,state=3,observed=1349225,use=before)]
    for i,record in enumerate(records):
        command={'profile_id':args['profile_id'],'preview_id':'preview-'+str(i),'preview_sha256':'sha256:'+H,'expected_slot_revision':'slot-'+str(i)}
        ref={'logical_id':'synthetic-apply-'+str(i),'operation':148,'payload_fingerprint':'sha256:'+H,'created_unix_ms':1000000,'expires_unix_ms':2000000}
        result={'profile_id':args['profile_id'],'mutation':{'ref':ref,'state':3},'result':{'profile_id':args['profile_id'],'record_id':record['record_id'],
                'record_sha256':record['record_sha256'],'record_revision':1,'expires_at_unix_ms':record['expires_at_unix_ms'],'state':1,'applies_to_new_connections':True}}
        exchange(args,'apply_runtime_temporary_target_route',command,result,1061000,ref)
        exchange(args,'apply_runtime_temporary_target_route',command,result,1061001,ref)
        installed=copy.deepcopy(record);installed.update(state=1,record_revision=1);installed.pop('scoped_recent_uses',None)
        installed['execution_status'].update(state=3,observed_at_unix_ms=record['created_at_unix_ms']+10)
        read_temp(args,[installed],record['created_at_unix_ms']+20)
        if i<2:
            q={'profile_id':args['profile_id'],'record_id':record['record_id'],'expected_record_revision':1,'expected_record_sha256':'sha256:'+H}
            ref={'logical_id':'synthetic-revoke-'+str(i),'operation':149,'payload_fingerprint':'sha256:'+H,'created_unix_ms':1000000,'expires_unix_ms':2000000}
            exchange(args,'revoke_runtime_temporary_target_route',q,{'profile_id':args['profile_id'],'mutation':{'ref':ref,'state':3},
                'result':{'profile_id':args['profile_id'],'record_id':record['record_id'],'record_sha256':record['record_sha256'],'record_revision':2,'state':2}},1061002,ref)
    read_temp(args,records,1350020)
    begin,answer=comparison(args)
    exchange(args,'verify_runtime_target',{'begin':begin},answer,1020020)
    flow['expiry_timing']={'record_id':'expiring','record_sha256':'sha256:'+H,'profile_id':args['profile_id'],'owner_epoch':args['expected_native_owner']['owner_epoch'],'expires_at_unix_ms':1349000}
    for key,wall in [('before_apply',1048990),('after_apply',1049020),('before_wait',1060020),('after_wait',1349220),('after_inactive',1349230)]:
        flow['expiry_timing'][key]={'wall_unix_ms':wall,'elapsed_realtime_ns':wall*1000000}
    pub=publication(args);start={'capture_token':'rsdc1:'+'e'*32,'begin_source':pub}
    common={'source_port':failure['application_local_port'],'destination_port':443,'network':'tcp','rule_fingerprint':'synthetic-rule-fp','rule_index':0,
            'source_matches_begin':True,'owner_same_at_observation':True,'source':pub,'started_unix_ns':1030000000000,'finished_unix_ns':1030010000000,'candidate_sha256':'sha256:'+H}
    selection={**common,'event_kind':'selection_return','reason':'scoped_single_primary_selected','selector_scoped':True,'metadata_scoped':True,'original_retained':False,'apply_stage':'scoped_apply_applied','plan_reason':'confirmed_temporary_scoped_native_branch'}
    attempt={**common,'event_kind':'scoped_attempt_return','candidate_direction_known':True,'candidate_direct':False,'adapter_invoked_known':True,'adapter_invoked':True,
             'guard_current_known':True,'guard_current':True,'adapter_error_known':True,'returned_connection':False,'outcome_stage':'actor_adapter_error','adapter_error_code':'proxy_connect_rejected'}
    whole={**common,'event_kind':'scoped_whole_dial_return','candidate_direction_known':True,'candidate_direct':False,'returned_connection':False,'attempt_count':1}
    end={**start,'closed':True,'owner_epoch':args['expected_native_owner']['owner_epoch'],'artifact_sha256':'sha256:'+H,'close_reason':'ended','observer_released':True,'timer_released':True,
         'callbacks_in_flight':0,'dropped_count':0,'filtered_count':0,'rows':[selection,attempt,whole]}
    flow['exclusive_failure_selection_begin_json_raw']=json.dumps(start);flow['exclusive_failure_selection_end_json_raw']=json.dumps(end)
    return args


def change_records(args, mutate):
    for row in args['flow_report']['exchanges']:
        response=P.decode('ResponseEnvelope',base64.b64decode(row['response_base64']))
        for key in ('read_runtime_temporary_target_route','read_runtime_persistent_repairs'):
            page=response.get('execute',{}).get(key)
            if page:
                for record in page.get('records',[]): mutate(record)
        row['response_base64']=b64('ResponseEnvelope',response)


def change_comparison(args, mutate):
    flow=args['flow_report'];response=P.decode('VerifyRuntimeTargetResponse',base64.b64decode(flow['ui_scoped_verification_response_protobuf_base64']))
    mutate(response);flow['ui_scoped_verification_response_protobuf_base64']=b64('VerifyRuntimeTargetResponse',response)
    flow['ui_native_comparison_json_raw']=json.dumps(response)


def api_revisions(args, rid, original, current, *, change_original_terminal=True, change_revoke_terminal=True):
    """Rewrite an actual synthetic transcript coherently, keeping the selected terminal independently fixed when requested."""
    for row in args['flow_report']['exchanges']:
        q=P.decode('RequestEnvelope',base64.b64decode(row['request_base64']))
        a=P.decode('ResponseEnvelope',base64.b64decode(row['response_base64']))
        for r in a.get('execute',{}).get('read_runtime_temporary_target_route',{}).get('records',[]):
            if r['record_id']!=rid:continue
            r['scoped']['revision']=original;r['record_revision']=original if r['state']==1 else current
            r['execution_status']['record_revision']=original
            for event in r.get('scoped_recent_uses',[]):event['record_revision']=original
        result=a.get('execute',{}).get('apply_runtime_temporary_target_route',{}).get('result')
        if result and result['record_id']==rid and change_original_terminal:result['record_revision']=original
        result=a.get('execute',{}).get('revoke_runtime_temporary_target_route',{}).get('result')
        if result and result['record_id']==rid:
            q['execute']['revoke_runtime_temporary_target_route']['expected_record_revision']=original
            if change_revoke_terminal:result['record_revision']=current
        row['request_base64']=b64('RequestEnvelope',q);row['response_base64']=b64('ResponseEnvelope',a)


class NativeBusinessLeafTest(unittest.TestCase):
    def accept(self,args): return LEAF.validate_target_repair_native(**args)
    def reject(self,args):
        with self.assertRaises(LEAF.TargetRepairNativeError): self.accept(args)

    def test_synthetic_full_temporary_UI(self): self.assertFalse(self.accept(ui())['whole_retention_pass'])
    def test_synthetic_full_persistent_UI(self): self.assertEqual(self.accept(ui('persistent_ui'))['mode'],'persistent_ui')
    def test_synthetic_full_API_real_monotonic_window(self): self.assertEqual(len(self.accept(api())['records']),3)
    def test_foreign_ticket(self):
        a=ui();a['typed_intents'][0]['verification']['ticket']['verification_id']='foreign';self.reject(a)
    def test_foreign_native_owner(self):
        a=ui();a['expected_native_owner']['owner_epoch']='rm1:'+'f'*32+':1';self.reject(a)
    def test_foreign_artifact(self):
        a=ui();a['expected_native_owner']['artifact_sha256']='f'*64;self.reject(a)
    def test_old_run(self):
        a=ui();a['expected_native_owner']['run_id']='f'*16;self.reject(a)
    def test_wrong_actual_native_JSON(self):
        a=ui();raw=json.loads(a['flow_report']['ui_native_comparison_json_raw']);raw['native_calls_pending']=True;a['flow_report']['ui_native_comparison_json_raw']=json.dumps(raw);self.reject(a)
    def test_bidirectional_bytes_without_TLS_content_is_not_success(self):
        a=ui();del a['flow_report']['requests'][2]['response_body_sha256'];self.reject(a)
    def test_reused_live_flow(self):
        a=ui();a['flow_report']['requests'][2]['native_flow']['id']=a['flow_report']['requests'][0]['native_flow']['id'];self.reject(a)
    def test_omitted_UI_new_business(self):
        a=ui();a['flow_report']['requests'].pop(2);self.reject(a)
    def test_wall_clock_forward_jump_cannot_replace_real_300_seconds(self):
        a=api();t=a['flow_report']['expiry_timing'];t['before_wait']['elapsed_realtime_ns']=t['after_apply']['elapsed_realtime_ns']+1000000000;t['after_wait']['elapsed_realtime_ns']=t['after_apply']['elapsed_realtime_ns']+5000000000;t['after_inactive']['elapsed_realtime_ns']=t['after_apply']['elapsed_realtime_ns']+6000000000;self.reject(a)
    def test_self_reported_elapsed_is_not_a_substitute_for_samples(self):
        a=api();del a['flow_report']['expiry_timing'];a['flow_report']['elapsed_ms']=300000;self.reject(a)
    def test_layered_comparison_cannot_replace_full_expiry(self):
        a=api();a['flow_report']['requests']=a['flow_report']['requests'][:3];self.reject(a)
    def test_hidden_DIRECT_in_exclusive_whole_dial(self):
        a=api();raw=json.loads(a['flow_report']['exclusive_failure_selection_end_json_raw']);raw['rows'][2]['candidate_direct']=True;a['flow_report']['exclusive_failure_selection_end_json_raw']=json.dumps(raw);self.reject(a)
    def test_dropped_exclusive_diagnostics(self):
        a=api();raw=json.loads(a['flow_report']['exclusive_failure_selection_end_json_raw']);raw['dropped_count']=1;a['flow_report']['exclusive_failure_selection_end_json_raw']=json.dumps(raw);self.reject(a)
    def test_persistent_revoke_is_required(self):
        a=ui('persistent_ui');del a['flow_report']['ui_persistent_revoked_record_protobuf_base64'];self.reject(a)
    def test_persistent_durable_consent_not_inferred(self):
        a=ui('persistent_ui');a['typed_intents'][1]['persistent_repair_apply']['command']['acknowledge_persistent']=False;self.reject(a)
    def test_actual_native_use_is_required_beyond_good_HTTP(self):
        a=ui();change_records(a,lambda r:r.pop('scoped_recent_uses',None));self.reject(a)
    def test_record_artifact_is_bound_to_original_Start(self):
        a=ui();change_records(a,lambda r:r['scoped']['source']['publication'].update(artifact_sha256='sha256:'+'f'*64));self.reject(a)
    def test_pending_native_installation_is_not_active(self):
        a=ui();change_records(a,lambda r:r['execution_status'].update(state=2));self.reject(a)
    def test_expired_lease_must_be_original_300000ms(self):
        a=api();change_records(a,lambda r:r.update(expires_at_unix_ms=r['created_at_unix_ms']+299999));self.reject(a)
    def test_declared_TLS_adapter_cannot_hide_another_actual_chain(self):
        a=ui();change_comparison(a,lambda r:r['results'][1].update(actual_chain=['DIRECT','foreign-proxy']));self.reject(a)
    def test_true_typed_and_JSON_still_reject_pending_native_calls(self):
        a=ui();change_comparison(a,lambda r:r.update(native_calls_pending=True));self.reject(a)
    def test_false_numeric_JSON_boolean_is_rejected(self):
        a=ui();raw=json.loads(a['flow_report']['ui_native_comparison_json_raw']);raw['native_calls_pending']=0;a['flow_report']['ui_native_comparison_json_raw']=json.dumps(raw);self.reject(a)
    def test_one_nanosecond_short_is_not_extended_to_pass(self):
        a=api();t=a['flow_report']['expiry_timing'];t['after_inactive']['elapsed_realtime_ns']=t['after_apply']['elapsed_realtime_ns']+299999999999;t['after_wait']['elapsed_realtime_ns']=t['after_inactive']['elapsed_realtime_ns']-1000;self.reject(a)
    def test_good_passed_flags_without_the_original_receipt_do_not_pass(self):
        a=ui();del a['flow_report']['ui_scoped_verification_response_protobuf_base64'];a['flow_report'].update(passed=True,native_business_checked=True);self.reject(a)
    def test_desired_record_and_later_inactive_are_not_an_active_installation_receipt(self):
        a=ui();change_records(a,lambda r:r.update(state=2) if r['state']==1 else None);self.reject(a)
    def test_legal_temporary_revoke_keeps_original_and_current_revision_distinct(self):
        record=self.accept(ui())['records'][0]
        self.assertEqual(record['original_record_revision'],1);self.assertEqual(record['record_revision'],2)
    def test_legal_persistent_revoke_uses_actual_saved_revision(self):
        record=self.accept(ui('persistent_ui'))['records'][0]
        self.assertEqual(record['original_record_revision'],1);self.assertEqual(record['record_revision'],2)
    def test_complete_API_can_join_three_different_actual_original_revisions(self):
        a=api();api_revisions(a,'exclusive',3,4);api_revisions(a,'expiring',5,6)
        records={r['record_id']:r for r in self.accept(a)['records']}
        self.assertEqual([(records[k]['original_record_revision'],records[k]['record_revision']) for k in ('direct','exclusive','expiring')],[(1,2),(3,4),(5,6)])
    def test_wrong_original_revision_cannot_match_unchanged_Apply_terminal(self):
        a=api();api_revisions(a,'direct',3,4,change_original_terminal=False);self.reject(a)
    def test_wrong_final_revision_cannot_match_unchanged_Revoke_terminal(self):
        a=api();api_revisions(a,'direct',1,3,change_revoke_terminal=False);self.reject(a)


if __name__=='__main__': unittest.main()
