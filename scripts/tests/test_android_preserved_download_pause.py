"""Synthetic actual descriptor/envelope bytes; no Android/SDK/device execution."""
from pathlib import Path
import copy,hashlib,importlib.util,json,struct,sys,tempfile,unittest
ROOT=next(p for p in Path(__file__).resolve().parents if (p/'contracts/netpilot/v1/schema.pb').is_file())
sys.path.insert(0,str(ROOT))
from scripts.targetlab.verify_scoped_authority_fair20_report import Protocol
P=Protocol((ROOT/'contracts/netpilot/v1/schema.pb').read_bytes())
SOURCE=Path(__file__).resolve().parents[1]/'android_preserved_download_pause.py'
spec=importlib.util.spec_from_file_location('download_pause_leaf_under_test',SOURCE);M=importlib.util.module_from_spec(spec);spec.loader.exec_module(M)

def varint(n):
    value=bytearray()
    while n>127:value.append((n&127)|128);n>>=7
    return bytes(value)+bytes([n])

def message(name,value):
    if not name.startswith('netpilot.'):name='netpilot.v1.'+name
    result=b''
    for number,field in sorted(P.messages[name].items()):
        key=field['name']
        if key not in value:continue
        item=value[key];kind=field['type']
        if not field['optional'] and field['oneof'] is None and item in ('',b'',0,False):continue
        if kind==11:body=message(field['target'],item)
        elif kind==9:body=item.encode()
        elif kind==12:body=item
        else:result+=varint(number<<3)+varint(int(item));continue
        result+=varint((number<<3)|2)+varint(len(body))+body
    return result

def envelope(value):
    raw=message('TargetOperationIntentDiskRecord',value)
    return struct.pack('>II',0x4e505431,len(raw))+hashlib.sha256(raw).digest()+raw

def fixture(control=0):
    target={'kind':'domain','value':'download.example','port':443,'protocol':'tcp','family':'any'}
    config='sha256:'+'c'*64
    command={'profile_id':'owned','target':target,'expected_configuration_revision':config,'expected_control_revision':control,'paused':True}
    canonical=('{"expected_configuration_revision":"'+config+'","expected_control_revision":'+str(control)+',"paused":true,"profile_id":"owned",'
        '"target":{"family":"any","kind":"domain","port":443,"protocol":"tcp","value":"download.example"}}').encode()
    ref={'logical_id':'m1:100:200:'+'a'*32,'operation':165,'payload_fingerprint':'sha256:'+hashlib.sha256(canonical).hexdigest(),'created_unix_ms':100,'expires_unix_ms':200}
    intent={'intent_id':'toi1_'+'b'*32,'created_unix_ms':100,'profile_display_name':'owned','target_transfer_control':{'command':command,'mutation_ref':ref}}
    initial={'revision':'pti1_empty'};pending={'revision':'pti1_'+'1'*32,'intent':intent};after={'revision':'pti1_'+'2'*32}
    typed=message('TargetOperationIntent',intent)
    create={'schema_version':1,'snapshot':pending,'previous_revision':initial['revision']}
    delete={'schema_version':1,'snapshot':after,'previous_revision':pending['revision'],'deleted_intent_id':intent['intent_id'],'deleted_intent_sha256':'sha256:'+hashlib.sha256(typed).hexdigest()}
    query={'receipt':{'ref':ref,'state':3,'terminal_unix_ms':150,'state_version':{'lineage':'core-original','generation':10}},'committed_profile_id':'owned',
        'target_transfer_control':{'configuration_revision':config,'previous_control_revision':control,'control_revision':control+1,'target':target,'paused':True,'applies_to_new_connections':True}}
    raw=[envelope(create),envelope(delete)]
    args={'protocol':P,'profile_id':'owned','target':target,'configuration_revision':config,'control_revision':control,'core_lineage':'core-original',
        'before_snapshot':message('TargetOperationIntentSnapshot',initial),'before_file':None,'typed_pending_snapshot':message('TargetOperationIntentSnapshot',pending),
        'typed_original_intent':typed,'captures':raw,'after_snapshot':message('TargetOperationIntentSnapshot',after),'after_file':raw[-1],
        'query_response':message('QueryMutationResponse',query)}
    return args,{'initial':initial,'pending':pending,'after':after,'intent':intent,'create':create,'delete':delete,'query':query}

class DownloadPauseTest(unittest.TestCase):
    def test_actual_proto3_zero_and_nonzero_control_create_delete_queries_are_owned_not_wholepass(self):
        for revision in (0,7):
            with self.subTest(revision=revision):
                args,_=fixture(revision);result=M.validate_pause_intent_chain(**args)
                self.assertTrue(result['original_pause_intent_chain_validated']);self.assertFalse(result['raw_strict_runtime_retention_passed']);self.assertFalse(result['whole_retention_pass'])
    def test_foreign_profile_target_config_control_or_lineage_does_not_gain_cleanup(self):
        for key,value in [('profile_id','foreign'),('target',{'kind':'domain','value':'other.example','port':443,'protocol':'tcp','family':'any'}),
            ('configuration_revision','sha256:'+'f'*64),('control_revision',8),('core_lineage','foreign-core')]:
            args,_=fixture();args[key]=value
            with self.subTest(key=key),self.assertRaises(M.DownloadPauseIntentError):M.validate_pause_intent_chain(**args)
    def test_missing_reordered_extra_or_corrupt_raw_records_are_not_a_rawsix_exception(self):
        args,_=fixture();good=args['captures']
        for rows in (good[:1],good[::-1],good*3,[good[0][:-1]+bytes([good[0][-1]^1]),good[1]]):
            with self.subTest(rows=len(rows)),self.assertRaises(Exception):M.validate_pause_intent_chain(**{**args,'captures':rows})
    def test_typed_store_original_cannot_be_reconstructed_from_another_snapshot(self):
        args,records=fixture();changed=copy.deepcopy(records['pending']);changed['revision']='pti1_'+'f'*32
        with self.assertRaises(M.DownloadPauseIntentError):M.validate_pause_intent_chain(**{**args,'typed_pending_snapshot':message('TargetOperationIntentSnapshot',changed)})
    def test_tombstone_must_delete_exact_original_ID_and_intent_SHA(self):
        for key in ('deleted_intent_id','deleted_intent_sha256','previous_revision'):
            args,r=fixture();bad=copy.deepcopy(r['delete']);bad[key]='foreign';raw=envelope(bad)
            with self.subTest(key=key),self.assertRaises(M.DownloadPauseIntentError):M.validate_pause_intent_chain(**{**args,'captures':[args['captures'][0],raw],'after_file':raw})
    def test_wrong_canonical_fingerprint_or_original_ref_is_rejected(self):
        args,r=fixture();intent=copy.deepcopy(r['intent']);intent['target_transfer_control']['mutation_ref']['payload_fingerprint']='sha256:'+'f'*64
        pending={**r['pending'],'intent':intent};create={**r['create'],'snapshot':pending};typed=message('TargetOperationIntent',intent)
        deleted={**r['delete'],'deleted_intent_sha256':'sha256:'+hashlib.sha256(typed).hexdigest()};raw=envelope(deleted)
        with self.assertRaisesRegex(M.DownloadPauseIntentError,'fingerprint'):M.validate_pause_intent_chain(**{**args,'typed_pending_snapshot':message('TargetOperationIntentSnapshot',pending),
            'typed_original_intent':typed,'captures':[envelope(create),raw],'after_file':raw})
    def test_unknown_or_foreign_original_query_receipt_does_not_authorize_cleanup(self):
        for changed in ('unknown','reserved','foreign_ref','foreign_result'):
            args,r=fixture();q=copy.deepcopy(r['query'])
            if changed=='unknown':q['receipt']['state']=5
            elif changed=='reserved':q['receipt']['state']=1
            elif changed=='foreign_ref':q['receipt']['ref']['logical_id']='m1:100:200:'+'f'*32
            else:q['target_transfer_control']['paused']=False
            with self.subTest(changed=changed),self.assertRaises(M.DownloadPauseIntentError):M.validate_pause_intent_chain(**{**args,'query_response':message('QueryMutationResponse',q)})
    def test_original_final_disk_and_snapshot_are_frozen_not_later_empty_adoption(self):
        args,r=fixture();later={**r['after'],'revision':'pti1_'+'f'*32}
        with self.assertRaises(M.DownloadPauseIntentError):M.validate_pause_intent_chain(**{**args,'after_snapshot':message('TargetOperationIntentSnapshot',later)})
        with self.assertRaises(M.DownloadPauseIntentError):M.validate_pause_intent_chain(**{**args,'after_file':args['captures'][0]})

    def test_original_raw_strict_failure_is_retained_and_archive_leaf_only_validates_owned_chain(self):
        from scripts.tests import test_android_upgrade_retention as F
        from scripts.android_upgrade_retention import verify_runtime_retention,RetentionError
        args,r=fixture();run='d'*16
        with tempfile.TemporaryDirectory() as temporary:
            before=Path(temporary)/'before';after=Path(temporary)/'after';before.mkdir();after.mkdir()
            F.create_snapshot(before);F.create_snapshot(after)
            for root in (before,after):
                f=root/'no_backup/netpilot-target-intent/intent.pb'
                if f.exists():f.unlink() # Synthetic setup only; no device/product file is ever deleted.
            pending=after/'no_backup/netpilot-target-intent/intent.pb';pending.parent.mkdir(parents=True,exist_ok=True);pending.write_bytes(args['after_file'])
            own=after/'no_backup/preserved-download-pause'/run;own.mkdir(parents=True)
            def record(name,body):
                (own/name).write_bytes(body);return {'name':name,'sha256':hashlib.sha256(body).hexdigest(),'bytes':len(body),'origin':'synthetic-production-shape-original'}
            draft=before/'no_backup/netpilot-rule-drafts/documents.pb';draft_sha=hashlib.sha256(draft.read_bytes()).hexdigest() if draft.exists() else 'absent'
            m={'schema':'netpilot.preserved-download-pause.manifest.v1','run':run,'controlSchemaFingerprint':P.fingerprint,'profileId':'owned',
                'configurationRevision':args['configuration_revision'],'originalCoreLineage':'core-original','controlRevisionUnsigned':'0','rawCaptureValidated':True,
                'captureCount':2,'typedOriginalCount':1,'rawCaptureFailureObserved':False,'finalDiskObservedBeforeClose':True,'originalRuleDraftSHA256OrAbsent':draft_sha,
                'target':record('target.pb',message('RuntimeTargetIdentity',args['target'])),'beforeSnapshot':record('before-snapshot.pb',args['before_snapshot']),
                'beforeDisk':{'state':'absent'},'afterDisk':{**record('after-disk.pb',args['after_file']),'state':'present'},
                'typedPendingSnapshot':record('typed-pending-snapshot.pb',args['typed_pending_snapshot']),
                'typedOriginalIntent':record('typed-original-intent.pb',args['typed_original_intent']),
                'afterSnapshot':record('after-snapshot.pb',args['after_snapshot']),
                'originalQueryMutationResponse':record('query-mutation-response.pb',args['query_response']),
                'intentCaptureRecords':[{**record('capture-'+str(i)+'.pb',raw),'ordinal':i} for i,raw in enumerate(args['captures'])]}
            raw=json.dumps(m).encode();(own/'manifest.json').write_bytes(raw)
            report={'run_id':run,'owned_pause_intent_evidence':{'relativeManifest':'preserved-download-pause/'+run+'/manifest.json','manifestSHA256':hashlib.sha256(raw).hexdigest()}}
            old=F.evidence(before,'same');new=F.evidence(after,'same')
            with self.assertRaises(RetentionError):verify_runtime_retention(old,new,'same')
            facts=M.verify_captured_pause(protocol=P,before_root=before,after_root=after,report=report,profile_id='owned',target=args['target'],
                configuration_revision=args['configuration_revision'],control_revision=0,core_lineage='core-original')
            self.assertTrue(facts['original_pause_intent_chain_validated']);self.assertFalse(facts['raw_strict_runtime_retention_passed']);self.assertFalse(facts['whole_retention_pass'])
            (after/'no_backup/netpilot-rule-drafts/documents.pb').write_bytes(b'foreign user document')
            with self.assertRaises(M.DownloadPauseIntentError):M.verify_captured_pause(protocol=P,before_root=before,after_root=after,report=report,profile_id='owned',target=args['target'],
                configuration_revision=args['configuration_revision'],control_revision=0,core_lineage='core-original')

if __name__=='__main__':unittest.main(verbosity=2)
