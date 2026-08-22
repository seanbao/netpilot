"""Exact hash-only Core terminal-GC joins for fresh format-4 archive evidence.

A captured SQLite witness is local evidence, not cryptographic attestation. The
production writer must commit it with its exact deletes; no floor/count exemption
or retroactive synthetic event can replace the original before-row projection.
"""
from __future__ import annotations
import hashlib,json,math,re,sqlite3,struct
from typing import Any,Callable
TABLE='core_mutation_gc_witnesses'
WINDOW_MS=604800000
MAX_ROWS,MAX_EVENTS,MAX_EVENT_BYTES,MAX_BYTES=8192,4096,8388608,67108864
TERMINAL={'committed','rejected_terminal','outcome_evicted','expired'}
IDENTITY=('logical_id','operation','fingerprint','payload_sha256','payload','created_unix_ms','expires_unix_ms','dedupe_until_unix_ms','reservation_lineage','reservation_generation')
ROW_FIELDS={'source_table','logical_id','operation','state','created_unix_ms','expires_unix_ms','dedupe_until_unix_ms','completed_unix_ms','terminal_lineage','terminal_generation','immutable_sha256','receipt_sha256','receipt_absent_after_commit'}
EVENT_FIELDS={'format_version','recorded_unix_ms','retain_until_unix_ms','lineage','predecessor_generation','candidate_generation','before_journal_generation','after_journal_generation','before_floor_unix_ms','after_floor_unix_ms','rows'}
HASH=re.compile('[0-9a-f]{64}\\Z')
class CoreGCError(ValueError):pass

def require(value:bool)->None:
    if not value:raise CoreGCError('Core GC witness or original terminal receipt evidence is invalid')
def integer(value:Any,minimum:int=0)->bool:return type(value) is int and minimum<=value<=9223372036854775807

def row_digest(domain:str,row:dict[str,Any])->str:
    md=hashlib.sha256()
    def field(value:bytes)->None:md.update(struct.pack('>I',len(value)));md.update(value)
    field(b'netpilot-core-mutation-row-v1');field(domain.encode())
    for name in sorted(row):
        field(name.encode());value=row[name]
        if value is None:kind,body=0,b''
        elif type(value) is int:kind,body=1,struct.pack('>q',value)
        elif type(value) is float:require(math.isfinite(value));kind,body=2,struct.pack('>d',value)
        elif type(value) is str:kind,body=3,value.encode()
        elif type(value) is bytes:kind,body=4,value
        else:raise CoreGCError('Core GC unsupported SQLite type')
        md.update(bytes([kind]));field(body)
    return md.hexdigest()
def identity(row):return {key:row[key] for key in IDENTITY}
def receipt(row):return {key:value for key,value in row.items() if key not in ('installed_generation','superseded_generation')}
def _rows(db,table):
    columns=[x[1] for x in db.execute('PRAGMA table_info("'+table+'")')]
    return [dict(zip(columns,x)) for x in db.execute('SELECT * FROM "'+table+'"')]
def _unique(pairs):
    result={}
    for key,value in pairs:require(key not in result);result[key]=value
    return result

def validate_event(event):
    require(type(event) is dict and event.keys()==EVENT_FIELDS and type(event['format_version']) is int and event['format_version']==1)
    for key in EVENT_FIELDS-{'format_version','lineage','rows'}:require(integer(event[key]))
    require(type(event['lineage']) is str and bool(event['lineage']) and event['predecessor_generation']>0 and event['candidate_generation']==event['predecessor_generation']+1)
    require(event['recorded_unix_ms']>0 and event['retain_until_unix_ms']==event['recorded_unix_ms']+WINDOW_MS)
    require(event['before_journal_generation']>0 and event['after_journal_generation'] in (event['before_journal_generation'],event['before_journal_generation']+1))
    require(event['before_floor_unix_ms']<=event['after_floor_unix_ms'])
    rows=event['rows'];require(type(rows) is list and 1<=len(rows)<=MAX_ROWS);seen=set()
    for row in rows:
        require(type(row) is dict and row.keys()==ROW_FIELDS and row['source_table'] in ('core_mutation_journal','core_mutation_journal_history'))
        require(type(row['logical_id']) is str and bool(row['logical_id']) and (row['source_table'],row['logical_id']) not in seen);seen.add((row['source_table'],row['logical_id']))
        require(type(row['operation']) is str and bool(row['operation']) and row['state'] in TERMINAL and type(row['receipt_absent_after_commit']) is bool)
        for name in ['created_unix_ms','expires_unix_ms','dedupe_until_unix_ms','completed_unix_ms','terminal_generation']:require(integer(row[name],1))
        require(row['created_unix_ms']<row['expires_unix_ms']<=row['dedupe_until_unix_ms']<=event['recorded_unix_ms'])
        require(row['created_unix_ms']<=row['completed_unix_ms']<=event['recorded_unix_ms'])
        require(type(row['terminal_lineage']) is str and bool(row['terminal_lineage']))
        if row['terminal_lineage']==event['lineage']:require(row['terminal_generation']<=event['predecessor_generation'])
        require(all(type(row[k]) is str and HASH.fullmatch(row[k]) for k in ('immutable_sha256','receipt_sha256')))
        if row['source_table']=='core_mutation_journal':require(row['created_unix_ms']<=event['after_floor_unix_ms'])

def projection(db:sqlite3.Connection,identity_key:Callable,receipt_key:Callable)->dict:
    physical=db.execute('PRAGMA user_version').fetchone()[0]
    meta=dict(zip(('lineage','generation','journal_generation','floor_unix_ms'),db.execute('SELECT lineage,generation,mutation_journal_generation,mutation_dedupe_floor_unix_ms FROM core_state_meta WHERE singleton=1').fetchone()))
    records={}
    for table in ('core_mutation_journal','core_mutation_journal_history'):
        for raw in _rows(db,table):
            key=identity_key(raw['logical_id']);immutable=row_digest('identity',identity(raw));record=records.setdefault(key,{'logical_id_sha256':hashlib.sha256(raw['logical_id'].encode()).hexdigest(),'immutable_sha256':immutable,'receipts':{}})
            require(record['immutable_sha256']==immutable)
            if raw['state'] in TERMINAL:
                projected=receipt_key(receipt(raw));value={k:raw[k] for k in ('operation','state','created_unix_ms','expires_unix_ms','dedupe_until_unix_ms','completed_unix_ms','terminal_lineage','terminal_generation')};value['receipt_sha256']=row_digest('receipt',receipt(raw));record['receipts'][projected]=value
    present=db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?",(TABLE,)).fetchone() is not None
    witnesses={};total=0
    if present:
        for stored in _rows(db,TABLE):
            require(len(witnesses)<MAX_EVENTS and type(stored['payload']) is bytes and integer(stored['payload_bytes'],1) and stored['payload_bytes']==len(stored['payload'])<=MAX_EVENT_BYTES)
            total+=stored['payload_bytes'];require(total<=MAX_BYTES and hashlib.sha256(stored['payload']).hexdigest()==stored['payload_sha256'])
            try:event=json.loads(stored['payload'],object_pairs_hook=_unique)
            except (UnicodeError,ValueError,TypeError):raise CoreGCError('Core GC witness payload is invalid') from None
            validate_event(event)
            for key in ('format_version','recorded_unix_ms','retain_until_unix_ms','lineage','predecessor_generation','candidate_generation'):require(type(stored[key]) is type(event[key]) and stored[key]==event[key])
            key=hashlib.sha256(event['lineage'].encode()).hexdigest()+':'+str(event['candidate_generation']);require(key not in witnesses)
            witnesses[key]={'row_sha256':row_digest(TABLE,stored),'event':event}
    return {'format_version':1,'physical_database_version':physical,'metadata':meta,'witness_table_present':present,'records':records,'witnesses':witnesses}

def allowed_gc(before,after)->dict[str,set[str]]:
    old,new=before['core_gc'],after['core_gc'];require(old['format_version']==new['format_version']==1)
    require(integer(old['physical_database_version']) and integer(new['physical_database_version']) and new['physical_database_version']>=old['physical_database_version'])
    m,n=old['metadata'],new['metadata'];require(m['lineage']==n['lineage'] and m['generation']<=n['generation'] and m['journal_generation']<=n['journal_generation'] and m['floor_unix_ms']<=n['floor_unix_ms'])
    if old['witness_table_present']:require(new['witness_table_present'])
    for key,witness in old['witnesses'].items():
        if key in new['witnesses']:require(new['witnesses'][key]==witness)
        else:require(witness['event']['retain_until_unix_ms']<after['captured_unix_ms'])
    original=before['core_history']['core_mutation_journal']['rows'];current=after['core_history']['core_mutation_journal']['rows'];allowed={}
    for key,row in original.items():
        missing=set(row['receipt'])-set(current.get(key,{}).get('receipt',{}))
        if key not in current:require(bool(row['receipt'])) # No expiry exemption for pending/unknown identity.
        if not missing:continue
        require(new['witness_table_present'] and new['physical_database_version']>=6 and key in old['records'])
        base=old['records'][key]
        for receipt_id in missing:
            require(receipt_id in base['receipts']);facts=base['receipts'][receipt_id];matched=False
            for witness in new['witnesses'].values():
                event=witness['event'];validate_event(event)
                if not (event['lineage']==m['lineage'] and m['generation']<=event['predecessor_generation']<event['candidate_generation']<=n['generation']):continue
                if not (before['captured_unix_ms']<=event['recorded_unix_ms']<=after['captured_unix_ms']<=event['retain_until_unix_ms']):continue
                require(m['journal_generation']<=event['before_journal_generation']<=event['after_journal_generation']<=n['journal_generation'] and m['floor_unix_ms']<=event['before_floor_unix_ms']<=event['after_floor_unix_ms']<=n['floor_unix_ms'])
                if event['predecessor_generation']==m['generation']:require(event['before_journal_generation']==m['journal_generation'] and event['before_floor_unix_ms']==m['floor_unix_ms'])
                if event['candidate_generation']==n['generation']:require(event['after_journal_generation']==n['journal_generation'] and event['after_floor_unix_ms']==n['floor_unix_ms'])
                for gone in event['rows']:
                    if hashlib.sha256(gone['logical_id'].encode()).hexdigest()!=base['logical_id_sha256']:continue
                    if not gone['receipt_absent_after_commit'] or gone['receipt_sha256']!=facts['receipt_sha256']:continue
                    require(gone['immutable_sha256']==base['immutable_sha256'] and all(gone[k]==v for k,v in facts.items()))
                    # The same protected terminal version must remain absent in the actual final SQL projection.
                    require(not any(v['receipt_sha256']==gone['receipt_sha256'] for v in new['records'].get(key,{}).get('receipts',{}).values()))
                    matched=True
            require(matched);allowed.setdefault(key,set()).add(receipt_id)
    return allowed
