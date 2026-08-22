"""Complete synthetic data fixture, real descriptor/SQLite; no phone or build claim.

The host-gate file below is explicitly a unit metadata double. Real production
use must supply Root's independently closed actual source/host binding.
"""
import base64
import copy
import hashlib
import json
from pathlib import Path
import sqlite3
import tarfile
from unittest.mock import patch

from scripts import android_preserved_target_repair_retention as WHOLE
from scripts.tests import test_android_preserved_target_repair_core as C
from scripts.tests import test_android_preserved_target_repair_intent_chain as R
from scripts.tests import test_android_preserved_target_repair_native as N
from scripts.tests import test_android_preserved_target_repair_host as H
from scripts.android_upgrade_retention import read_projection, archive_identity


def js(value):
    return json.dumps(value, sort_keys=True, separators=(',', ':'), allow_nan=False).encode()


def bid(raw):
    return {'sha256': hashlib.sha256(raw).hexdigest(), 'size_bytes': len(raw)}


def put(path, raw):
    path.parent.mkdir(parents=True, exist_ok=True); path.write_bytes(raw)
    return {'path': str(path), 'sha256': hashlib.sha256(raw).hexdigest()}


def create(root, mode):
    root=Path(root).resolve(); root.mkdir(parents=True,exist_ok=True)
    yaml=b'mode: rule\nrules: [MATCH,DIRECT]\n'; digest=hashlib.sha256(yaml).hexdigest()
    with patch.object(N,'H',digest):
        native=N.api() if mode=='temporary_api_expiry' else N.ui(mode)
        setup_context=N.context(native)
    config_revision='sha256:'+'c'*64
    def normalized_fixture(value, key=''):
        if isinstance(value,dict):return {k:normalized_fixture(v,k) for k,v in value.items()}
        if isinstance(value,list):return [normalized_fixture(v,key) for v in value]
        if value=='synthetic-config':return config_revision
        if isinstance(value,str) and key.endswith('_base64'):
            type_name=('RequestEnvelope' if key=='request_base64' else 'ResponseEnvelope' if key=='response_base64' else
                       'RuntimePersistentRepairRecord' if key.startswith('ui_persistent_') else
                       'VerifyRuntimeTargetRequest' if key=='ui_scoped_verification_request_protobuf_base64' else
                       'VerifyRuntimeTargetResponse' if key=='ui_scoped_verification_response_protobuf_base64' else None)
            if type_name:
                decoded=C.PROTOCOL.decode(type_name,base64.b64decode(value));return N.b64(type_name,normalized_fixture(decoded))
        if isinstance(value,str) and key.endswith('_json_raw'):
            return json.dumps(normalized_fixture(json.loads(value)))
        return value
    native=normalized_fixture(native);setup_context=normalized_fixture(setup_context)
    profile=native['profile_id']; run='2'*32; lab='1'*16
    lineage=native['expected_native_owner']['source_state_version']['lineage']
    real_ref=C.ref
    real_insert=C.insert
    def insert(root,operation,command,reference,result,generation):
        real_insert(root,operation,command,reference,result,generation)
        with sqlite3.connect(root/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
            db.execute('UPDATE core_mutation_journal SET reservation_lineage=?,terminal_lineage=? WHERE logical_id=?',
                       (lineage,lineage,reference['logical_id']))
    def fixed_ref(operation, command, tick):
        return real_ref(operation, command, {100:16000,200:17000,3000:1450000}.get(tick,tick))
    with patch.object(C,'PROFILE',profile),patch.object(R,'PROFILE',profile),patch.object(R,'TARGET',native['target']),patch.object(C,'ref',fixed_ref),patch.object(C,'state',lambda gen:{'lineage':lineage,'generation':gen}),patch.object(C,'insert',insert):
        core,files,fixed_refs=C.make(root/'core', 'persistent_ui' if mode=='persistent_ui' else 'temporary_ui')
    before,after=core['before_root'],core['after_root']
    fixture=core['manifest']['ownedFixture']; fixture['yaml']=C.identity('owned-fixture.yaml',yaml,'actual-test-fixture-input');files['owned-fixture.yaml']=yaml
    config=C.PROTOCOL.decode('RuntimeConfigResponse',files['runtime.pb']);config['configuration_revision']=config_revision
    config['adaptive_routing_policy']={'canonical_policy_sha256':'sha256:'+digest}
    files['runtime.pb']=R.encode('RuntimeConfigResponse',config);fixture['runtimeConfigSnapshot']=C.identity('runtime.pb',files['runtime.pb'],'production-typed-runtime-config-read')
    policy=C.PROTOCOL.decode('RoutingPolicyBundle',files['snapshot.pb'])
    with sqlite3.connect(after/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
        db.execute("DELETE FROM core_mutation_journal WHERE operation IN ('apply_runtime_temporary_target_route','revoke_runtime_temporary_target_route','apply_runtime_persistent_repair','revoke_runtime_persistent_repair')")
    operations=[]; events=[]
    def add_core(operation,command,tick,generation,result):
        reference=real_ref(operation,command,tick);observed=C.receipt(reference,generation)
        observed['state_version']['lineage']=lineage
        insert(after,operation,command,reference,result,generation);events.append((tick+1,generation))
        operations.append((operation,command,reference,result,observed));return reference,observed
    if mode!='temporary_api_expiry':
        for index,intent in enumerate(native['typed_intents'][1:]):
            name=next(k for k in intent if k.endswith(('_apply','_revoke')));pending=intent[name]
            persistent=mode=='persistent_ui'; operation=('apply_' if index==0 else 'revoke_')+'runtime_'+('persistent_repair' if persistent else 'temporary_target_route')
            if index==0:
                command={'profile_id':profile,'preview_id':'synthetic-preview','preview_sha256':'sha256:'+digest,
                    'expected_collection_revision' if persistent else 'expected_slot_revision':'synthetic-before-slot'}
                if persistent:command.update(acknowledge_expanded_scope=False,acknowledge_priority=False,acknowledge_persistent=True)
                tick=1020100;rid='synthetic-persistent' if persistent else 'synthetic-record'
            else:
                command={'profile_id':profile,'record_id':'synthetic-persistent' if persistent else 'synthetic-record',
                    'expected_record_revision':1,'expected_record_sha256':'sha256:'+digest,
                    'expected_collection_revision' if persistent else 'expected_slot_revision':'synthetic-after-slot'}
                tick=1039901;rid=command['record_id']
                if not persistent:
                    pending['reviewed_scoped_context']=copy.deepcopy(native['typed_intents'][1]['temporary_route_apply']['reviewed_scoped_context'])
            result={'profile_id':profile,'record_id':rid,'record_sha256':'sha256:'+digest,'record_revision':1+index}
            reference,_=add_core(operation,command,tick,7 if index==0 else 9,result)
            pending['command']=command;pending['mutation_ref']=reference;intent['created_unix_ms']=tick-1
    else:
        changed={}
        for row in native['flow_report']['exchanges']:
            q=C.PROTOCOL.decode('RequestEnvelope',base64.b64decode(row['request_base64']));a=C.PROTOCOL.decode('ResponseEnvelope',base64.b64decode(row['response_base64']))
            if 'mutation_ref' not in q:continue
            operation,command=next(iter(q['execute'].items()));body=a['execute'][operation];result=body['result'];rid=result['record_id']
            old=q['mutation_ref']['logical_id']
            if old not in changed:
                tick={('direct',True):1005000,('direct',False):1014900,('exclusive',True):1025000,('exclusive',False):1034900,('expiring',True):1049000}[(rid,operation.startswith('apply'))]
                reference,observed=add_core(operation,command,tick,7+len(changed),result);changed[old]=(reference,observed)
            reference,observed=changed[old];q['mutation_ref']=reference;body['mutation']=observed
            a['completed_unix_ms']=observed['terminal_unix_ms']+1;q['deadline_unix_ms']=a['completed_unix_ms']+10000
            row['request_base64']=N.b64('RequestEnvelope',q);row['response_base64']=N.b64('ResponseEnvelope',a)
    # Actual setup-consent source family, not an after-journal ID allowlist.
    grant_command={'profile_id':profile,'review_id':'synthetic-grant-review','review_sha256':'sha256:'+digest,
                   'expected_collection_revision':'synthetic-grant-collection','expected_slot_revision':'synthetic-grant-slot'}
    grant_result={'profile_id':profile,'record_id':'synthetic-grant','record_sha256':'sha256:'+digest,'revision':1}
    grant_ref,grant_receipt=add_core('confirm_enhancement_grant',grant_command,900000,6,grant_result)
    revoke_grant={'profile_id':profile,'record_id':'synthetic-grant','expected_record_revision':1,'expected_record_sha256':'sha256:'+digest,
                  'expected_collection_revision':'synthetic-grant-collection2','expected_slot_revision':'synthetic-grant-slot2'}
    tick=1025000 if mode=='persistent_ui' else 1060000 if mode=='temporary_ui' else 1360000
    revoke_ref,revoke_receipt=add_core('revoke_enhancement_grant',revoke_grant,tick,8 if mode=='persistent_ui' else 12,dict(grant_result,revision=2))
    prep=[]
    for op,cmd,ref,rec,res in [('confirm_enhancement_grant',grant_command,grant_ref,grant_receipt,grant_result),
                             ('revoke_enhancement_grant',revoke_grant,revoke_ref,revoke_receipt,dict(grant_result,revision=2))]:
        q={'protocol_version':1,'schema_fingerprint':C.PROTOCOL.fingerprint,'request_id':'setup-'+op,'deadline_unix_ms':ref['expires_unix_ms'],
           'execute':{op:cmd},'mutation_ref':ref}
        a={'protocol_version':1,'schema_fingerprint':C.PROTOCOL.fingerprint,'request_id':q['request_id'],'completed_unix_ms':rec['terminal_unix_ms'],
           'execute':{op:{'mutation':rec,'result':res}}}
        prep.append({'label':'actual-setup-'+op,'request_base64':N.b64('RequestEnvelope',q),'response_base64':N.b64('ResponseEnvelope',a)})
    native['flow_report']['scoped_preparation_exchanges']=prep
    if mode=='persistent_ui':native['flow_report']['ui_original_scoped_context_protobuf_base64']=N.b64('RuntimeTemporaryTargetScopedContext',setup_context)
    # Correct synthetic readonly snapshot versions to the same actual Core namespace.
    for row in native['flow_report']['exchanges']:
        q=C.PROTOCOL.decode('RequestEnvelope',base64.b64decode(row['request_base64']));a=C.PROTOCOL.decode('ResponseEnvelope',base64.b64decode(row['response_base64']))
        for result in a.get('execute',{}).values():
            if 'source_state_version' in result:
                result['source_state_version']={'lineage':lineage,'generation':max([5]+[g for t,g in events if t<=a['completed_unix_ms']])}
        row['response_base64']=N.b64('ResponseEnvelope',a)
    # Place Host real-descriptor fixture tables next to the real Core fixture.
    original_ref=H.ref;original_effect=H.make_effect;original_command=H.command_row
    def host_ref(created,operation,payload):return original_ref(1400000 if operation==213 else created,operation,payload)
    def effect(*args):
        values=copy.deepcopy(list(args))
        if values[2]=='stop_native_tunnel':
            values[-2]+=1370000;values[-1]+=1370000
            values[4]['updated_unix_ms']+=1370000
        return original_effect(*values)
    def command(reference,rec,payload):
        value=copy.deepcopy(rec)
        if reference['operation']==213:value['terminal_unix_ms']+=1370000;value['updated_unix_ms']+=1370000
        return original_command(reference,value,payload)
    with patch.multiple(H,PROFILE=profile,C=lineage,CONFIG=config_revision,ART=digest,CONTENT='sha256:'+digest,OWNER=native['expected_native_owner']['owner_epoch']),patch.object(H,'ref',host_ref),patch.object(H,'make_effect',effect),patch.object(H,'command_row',command):
        host_args,_,_,_=H.make_case(root/'host')
    outer=copy.deepcopy(native['outer_report']);outer.update(host_args['outer_report'])
    stop=C.PROTOCOL.decode('HostCommandReceipt',base64.b64decode(outer['owned_stop_terminal_protobuf_base64']));stop['terminal_unix_ms']+=1370000;stop['updated_unix_ms']+=1370000
    successor=C.PROTOCOL.decode('TunnelSessionCursor',base64.b64decode(outer['owned_stop_successor_protobuf_base64']));successor['updated_unix_ms']+=1370000
    outer['owned_stop_terminal_protobuf_base64']=N.b64('HostCommandReceipt',stop);outer['owned_stop_successor_protobuf_base64']=N.b64('TunnelSessionCursor',successor)
    for tree,host_tree in zip((before,after),(host_args['before_root'],host_args['after_root'])):
        with sqlite3.connect(tree/'no_backup/netpilot-platform-state-v1.db') as dst,sqlite3.connect(host_tree/'no_backup/netpilot-platform-state-v1.db') as src:
            dst.execute('UPDATE platform_meta SET host_lineage=?,host_generation=?',(H.H,10 if tree==before else 30))
            for name,sql in src.execute("SELECT name,sql FROM sqlite_master WHERE type='table' AND name!='platform_meta'"):
                dst.execute('DROP TABLE IF EXISTS '+name);dst.execute(sql)
                records=src.execute('SELECT * FROM '+name).fetchall()
                if records:dst.executemany('INSERT INTO '+name+' VALUES('+','.join('?' for _ in records[0])+')',records)
        (tree/'no_backup/netpilot-rule-drafts/documents.pb').write_bytes(b'')
        (tree/'no_backup/netpilot-target-intent/intent.pb').unlink()
    # The stopped SQL projection uses the independently generated Stop effect's successor time.
    with sqlite3.connect(after/'no_backup/netpilot-platform-state-v1.db') as db:
        db.execute('UPDATE tunnel_session SET updated_unix_ms=?',(successor['updated_unix_ms'],))
        db.execute('UPDATE native_runtime_state SET updated_unix_ms=updated_unix_ms+1370000')
    for tree in (before,after):
        with sqlite3.connect(tree/'no_backup/netpilot/netpilot-runtime-history.sqlite3') as db:
            db.execute('UPDATE core_state_meta SET lineage=?',(lineage,))
            if tree==after:db.execute('UPDATE core_state_meta SET generation=30,mutation_journal_generation=30')
    flow=native['flow_report']; checkpoints={'temporary_ui':'physical_UI_comparison_repair_and_revoke_passed','persistent_ui':'physical_UI_persistent_independent_HTTP_and_Rules_revoke_passed','temporary_api_expiry':'apply_use_revoke_exclusive_failure_and_wall_clock_expiry_passed'}
    flow.update(passed=True,checkpoint=checkpoints[mode],owned_diagnostics_settled=True,owned_setup_grants_cleanup_complete=True,owned_route_mutations_cleanup_complete=True)
    engine={'temporary_ui':'netpilot_physical_comparison_ui','persistent_ui':'netpilot_physical_persistent_comparison_ui','temporary_api_expiry':'netpilot_explicit_scoped_temporary_route'}
    result_key='persistent_flutter_ui' if mode=='persistent_ui' else 'temporary_target_route'
    repo=root/'repo';(repo/'contracts/netpilot/v1').mkdir(parents=True);shutil_source=Path(WHOLE.__file__).resolve().parents[1]/'contracts/netpilot/v1/schema.pb'
    (repo/'contracts/netpilot/v1/schema.pb').write_bytes(shutil_source.read_bytes())
    meta=root/'metadata';meta.mkdir();source='a'*64
    candidate={key:put(meta/key,b'unit-'+key.encode()) for key in ('app','helper','aar','build')}
    freeze_raw=js({'actual_version_code':8191,'android_canonical_source_v2':source,'source_edits_frozen':True});candidate['freeze']=put(meta/'freeze',freeze_raw);candidate.update(version=8191,sourceV2=source)
    fixture_json=copy.deepcopy(native['fixture']);fixture_json.update(schema_version=1,physical_ui_driver='external' if mode=='temporary_api_expiry' else 'framework',public_fault_kind='' if mode=='temporary_api_expiry' else 'tls_identity',rule_shadow_check=mode!='temporary_api_expiry')
    fixture_raw=js(fixture_json);fixture_ref=put(meta/'fixture.json',fixture_raw)
    cases={mode:{'fixture':{k:fixture_json[k] for k in ('physical_ui_driver','public_fault_kind','rule_shadow_check')},'engine_condition':engine[mode],'result_key':result_key}}
    spec_ref=put(meta/'cases.json',js({'cases':cases}))
    peer=root/'peer';peer.mkdir();put(peer/'manifest.json',js(fixture_json['manifest']));put(peer/'calibration.json',js({'run_id':lab,'passed':True}));put(peer/'cleanup.json',js({'run_id':lab,'fixture_closed':True}))
    guard=put(meta/'host-guard.py',('def verify_host_success(expected):\n assert expected=="'+'f'*64+'"\n return '+repr({'source_sha256':source,'freeze_sha256':candidate['freeze']['sha256']})+'\n').encode())
    binding={'schema':'netpilot.preserved-target-case-binding.v1','run':run,'candidate':candidate,'fixture':fixture_ref,'sourceCases':spec_ref,
             'wholeVerifier':{'path':str(Path(WHOLE.__file__).resolve()),'sha256':hashlib.sha256(Path(WHOLE.__file__).read_bytes()).hexdigest()},
             'peerDirectory':str(peer),'host':{'guard':guard,'successSha256':'f'*64}}
    output=root/'output';private=output/'.private';private.mkdir(parents=True)
    folder=after/'no_backup/preserved-target-repair'/run;folder.mkdir(parents=True)
    def original(name,raw,origin):files[name]=raw;return C.identity(name,raw,origin)
    before_snapshot=R.encode('TargetOperationIntentSnapshot',{'revision':'pti1_empty'})
    catalog={'active_profile_id':'p','profiles':[{'id':'p'}]}
    prefs={'language_tag':'zh','smart_routing':True,'quick_settings_hint_acknowledged':True,'generation':2}
    manifest={'schema':'netpilot.preserved-target-repair.manifest.v1','run':run,'targetLabRun':lab,'mode':mode,'controlSchemaFingerprint':C.PROTOCOL.fingerprint,
        'baseline':{'catalog':original('catalog.pb',R.encode('ListProfilesResponse',catalog),'production-typed-catalog-read'),
                    'preferences':original('preferences.pb',R.encode('UiPreferences',prefs),'production-typed-preferences-read'),
                    'intentSnapshot':original('baseline-snapshot.pb',before_snapshot,'independent-intent-store-read'),
                    'intentFile':{'state':'absent'},'ruleDraftFile':{'state':'present','size_bytes':0,'content_sha256':hashlib.sha256(b'').hexdigest()}},
        'fixedCoreCalls':core['manifest']['fixedCoreCalls'],'ownedFixture':fixture,'typedTarget':original('target.pb',R.encode('RuntimeTargetIdentity',native['target']),'actual-fixture-target'),
        'flowObserverReport':original('flow.json',js(flow),'actual-flow-observer-report-not-original-wire'),
        'testClientRetainedExchanges':original('retained.json',js({k:flow.get(k,[]) for k in ('exchanges','scoped_preparation_exchanges')}),'actual-retained-test-client-exchanges'),
        'rawIntentCaptureRequired':mode!='temporary_api_expiry','afterIntentSnapshotKnown':True,'finalRuleDraftFile':{'state':'present','size_bytes':0,'content_sha256':hashlib.sha256(b'').hexdigest()},
        'uiOriginals':{},'intentCaptureRecords':[],'fixtureOriginal':original('fixture-original.json',fixture_raw,'actual-loaded-fixture-file-bytes')}
    revision='pti1_empty'
    if mode!='temporary_api_expiry':
        for i,intent in enumerate(native['typed_intents']):
            semantic=R.encode('TargetOperationIntent',intent);a='pti1_'+f'{2*i+1:032x}';b='pti1_'+f'{2*i+2:032x}'
            created=R.envelope({'schema_version':1,'snapshot':{'revision':a,'intent':intent},'previous_revision':revision})
            deleted=R.envelope(R.tombstone(b,a,intent['intent_id'],'sha256:'+hashlib.sha256(semantic).hexdigest()))
            manifest['uiOriginals'][('verification','apply','revoke')[i]]=original('typed-'+str(i)+'.pb',semantic,'independent-intent-store-read')
            for j,data in enumerate((created,deleted)):
                ordinal=2*i+j;name=f'intent-capture-{ordinal}-{hashlib.sha256(data).hexdigest()}.pb'
                manifest['intentCaptureRecords'].append(dict(original(name,data,'original-disk-envelope'),ordinal=ordinal))
            revision=b
        (after/'no_backup/netpilot-target-intent/intent.pb').write_bytes(deleted)
        manifest['afterIntentFile']=dict(original('after-disk.pb',deleted,'original-disk-envelope'),state='present')
    else:manifest['afterIntentFile']={'state':'absent'}
    manifest['afterIntentSnapshot']=original('after-snapshot.pb',R.encode('TargetOperationIntentSnapshot',{'revision':revision}),'independent-intent-store-read')
    outer.update(run_id=lab,fixture_sha256=hashlib.sha256(fixture_raw).hexdigest(),engine_condition=engine[mode],passed=True,temporary_profile_deleted=True,original_was_running=False)
    outer[result_key]=flow;outer['preserved_target_repair_capture']={'run':run,'targetLabRun':lab,'mode':mode}
    report_raw=js(outer);manifest['finalOuterReport']=original('final-report.json',report_raw,'actual-final-outer-report-file-bytes')
    for name,data in files.items():(folder/name).write_bytes(data)
    (folder/'manifest.json').write_bytes(js(manifest))
    put(output/'actual-report.json',report_raw)
    workload=('INSTRUMENTATION_STATUS: netpilot_target_report_sha256='+hashlib.sha256(report_raw).hexdigest()+'\nINSTRUMENTATION_STATUS: netpilot_target_report_path=targetlab/'+lab+'/android-report.json\nOK (1 test)\nINSTRUMENTATION_CODE: -1\n').encode();put(output/'workload.txt',workload)
    for phase,tree in (('before',before),('after',after)):
        archive=private/(phase+'-data.tar')
        with tarfile.open(archive,'w') as tar:tar.add(tree/'no_backup',arcname='no_backup')
        snapshot={'serial':'mock-device','installed_apk_sha256':candidate['app']['sha256'],**read_projection(tree),'private_archive':archive_identity(archive)}
        raw=js(snapshot);put(private/(phase+'-retention.json'),raw)
        index={'schema':'netpilot.preserved-target-capture-index.v1','phase':phase,'run':run,'case':mode,'sourceV2':source,'appApkSha256':candidate['app']['sha256'],'projection':bid(raw),'archive':archive_identity(archive)}
        if phase=='after':index['beforeIndex']=bid((private/'before-capture-index.json').read_bytes())
        put(private/(phase+'-capture-index.json'),js(index))
    return dict(case=mode,repo_root=repo,binding=binding,out_dir=output,before_projection=private/'before-retention.json',after_projection=private/'after-retention.json',before_archive=private/'before-data.tar',after_archive=private/'after-data.tar',workload_log=output/'workload.txt',actual_report=output/'actual-report.json',peer_directory=peer)


def after_tree(args):return Path(args['out_dir']).parent/'core/after'


def rebind_after_fixture(args):
    """Construct an internally bound negative fixture, never edit a real capture."""
    tree=after_tree(args);archive=Path(args['after_archive']);previous=json.loads(Path(args['after_projection']).read_bytes())
    with tarfile.open(archive,'w') as tar:tar.add(tree/'no_backup',arcname='no_backup')
    saved={'serial':previous['serial'],'installed_apk_sha256':previous['installed_apk_sha256'],**read_projection(tree),'private_archive':archive_identity(archive)}
    saved['captured_unix_ms']=previous['captured_unix_ms'];raw=js(saved);Path(args['after_projection']).write_bytes(raw)
    path=Path(args['out_dir'])/'.private/after-capture-index.json';index=json.loads(path.read_bytes());index.update(projection=bid(raw),archive=archive_identity(archive));path.write_bytes(js(index))


def mutate_bound_flow(args, change):
    directory=after_tree(args)/'no_backup/preserved-target-repair'/args['binding']['run'];manifest=json.loads((directory/'manifest.json').read_bytes())
    flow_path=directory/manifest['flowObserverReport']['name'];flow=json.loads(flow_path.read_bytes());change(flow);flow_raw=js(flow);flow_path.write_bytes(flow_raw)
    manifest['flowObserverReport'].update(sha256=hashlib.sha256(flow_raw).hexdigest(),bytes=len(flow_raw))
    report=json.loads(Path(args['actual_report']).read_bytes());key='persistent_flutter_ui' if args['case']=='persistent_ui' else 'temporary_target_route';report[key]=flow
    report_raw=js(report);Path(args['actual_report']).write_bytes(report_raw)
    final=directory/manifest['finalOuterReport']['name'];final.write_bytes(report_raw);manifest['finalOuterReport'].update(sha256=hashlib.sha256(report_raw).hexdigest(),bytes=len(report_raw));(directory/'manifest.json').write_bytes(js(manifest))
    text=Path(args['workload_log']).read_text();text=__import__('re').sub(r'netpilot_target_report_sha256=[0-9a-f]{64}','netpilot_target_report_sha256='+hashlib.sha256(report_raw).hexdigest(),text);Path(args['workload_log']).write_text(text)
    rebind_after_fixture(args)
