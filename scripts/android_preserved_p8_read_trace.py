"""P8 original checkpoint scalar/time leaf only; not UI/native/retention proof."""
import re

CHECKPOINTS=(
 'cold_before_input','cold_unsubmitted','cold_reopened_without_begin','prepare_hot_h1',
 'hot_details_unknown','hot_details_reopened_no_probe','form_ready_before_independent_h2',
 'await_original_ui_ticket','wait_real_explanation_expiry_without_rpc','before_back_original_ticket',
 'reopened_same_ticket_read_only','done_acknowledged_original',
)
class P8ReadTraceError(ValueError):pass

def need(ok,reason):
 if not ok:raise P8ReadTraceError(reason)

def counts(value):
 need(isinstance(value,dict) and set(value)=={'verification_actions','mutation_refs','intent_actions'},'three actual scalar maps required')
 out={}
 for kind,rows in value.items():
  need(isinstance(rows,dict),'scalar map required')
  for key,number in rows.items():
   need(isinstance(key,str) and type(number) is int and 0<=number<=2**63-1,'fixed names/nonnegative signedLong counters only')
   if kind=='verification_actions':need(key in ('BEGIN','QUERY','CANCEL','CONTEXT','ACTION_NOT_SET'),'unknown verification action')
   elif kind=='intent_actions':need(key in ('CREATE','DELETE','ACTION_NOT_SET'),'unknown pending mutation action')
   else:need(re.fullmatch(r'OPERATION_[A-Z0-9_]{1,120}',key) is not None,'operation symbol only; no profile/wire/URL keys')
  out[kind]={key:number for key,number in rows.items() if number}
 return out

def validate_p8_read_trace(checkpoints):
 need(type(checkpoints) is list and len(checkpoints)==len(CHECKPOINTS),'exact12 original checkpoint documents required')
 need(tuple(row.get('stage') for row in checkpoints)==CHECKPOINTS,'missing/extra/reordered checkpoint')
 first=counts(checkpoints[0]['scalar_counts']);previous_query=first['verification_actions'].get('QUERY',0)
 previous_context=first['verification_actions'].get('CONTEXT',0)
 before_begin_context=counts(checkpoints[6]['scalar_counts'])['verification_actions'].get('CONTEXT',0)
 original_context=counts(checkpoints[7]['scalar_counts'])['verification_actions'].get('CONTEXT',0)
 need(original_context>=before_begin_context+1,'original UI Begin requires CONTEXT after the form checkpoint')
 for index,row in enumerate(checkpoints):
  now=counts(row['scalar_counts'])
  begin=0 if index<7 else 1
  delete=1 if index==11 else 0
  v=now['verification_actions'];base=first['verification_actions'];i=now['intent_actions'];initial=first['intent_actions']
  need(v.get('BEGIN',0)==base.get('BEGIN',0)+begin,'cold/read/reopen issued extra or missing Begin')
  need(v.get('CANCEL',0)==base.get('CANCEL',0) and v.get('ACTION_NOT_SET',0)==base.get('ACTION_NOT_SET',0),'read issued Cancel or unknown action')
  query=v.get('QUERY',0);need(query>=previous_query,'query counter regressed');previous_query=query
  context=v.get('CONTEXT',0);need(context>=previous_context,'CONTEXT counter regressed');previous_context=context
  if index>=7:need(context==original_context,'post-Begin CONTEXT changed original source')
  need(now['mutation_refs']==first['mutation_refs'],'read attempted a typed mutationRef')
  need(i.get('CREATE',0)==initial.get('CREATE',0)+begin and i.get('DELETE',0)==initial.get('DELETE',0)+delete and
       i.get('ACTION_NOT_SET',0)==initial.get('ACTION_NOT_SET',0),'read/reopen wrote pending slot or ACKed before explicit Done')
 expiry=checkpoints[8];before=counts(expiry['expiry_before_counts']);after=counts(expiry['expiry_after_counts'])
 need(before==after,'expiry interval dispatched verification/write RPC')
 need(after==counts(expiry['scalar_counts']),'expiry interval and checkpoint scalar facts differ')
 for key in ('original_valid_until_unix_ms','wait_start_unix_ms','wait_end_unix_ms','wait_start_elapsed_realtime_ns','wait_end_elapsed_realtime_ns','wait_elapsed_realtime_ms'):
  need(type(expiry[key]) is int and expiry[key]>0,'original positive phone clock facts required')
 start,end,until=(expiry[k] for k in ('wait_start_unix_ms','wait_end_unix_ms','original_valid_until_unix_ms'))
 mono=(expiry['wait_end_elapsed_realtime_ns']-expiry['wait_start_elapsed_realtime_ns'])//1_000_000
 need(start<until<=end and until-start<=30_000 and mono==expiry['wait_elapsed_realtime_ms'] and abs((end-start)-mono)<=250,
      'original explanation deadline not crossed with stable phone clock')
 reopen=checkpoints[10]
 before=counts(reopen['before_back_counts']);after=counts(reopen['after_reopen_counts'])
 need(before==counts(checkpoints[9]['scalar_counts']) and after==counts(reopen['scalar_counts']),'beforeBack/reopen original counter facts differ')
 need(before['mutation_refs']==after['mutation_refs'] and before['intent_actions']==after['intent_actions'] and
      all(before['verification_actions'].get(k,0)==after['verification_actions'].get(k,0) for k in ('BEGIN','CANCEL','CONTEXT','ACTION_NOT_SET')) and
      after['verification_actions'].get('QUERY',0)>=before['verification_actions'].get('QUERY',0),'Back/reopen resent or wrote instead of querying')
 return {'P8_scalar_read_trace_checked':True,'original_checkpoint_count':len(checkpoints),'original_Verification_Begin_delta':1,
         'Context_counted_not_ignored':True,'original_Begin_Context_delta_from_form':original_context-before_begin_context,
         'post_Begin_Context_frozen':True,'original_pending_Create_delta':1,'explicit_Done_Delete_delta':1,'UI_native_ticket_SQLite_archive_or_whole_retention_checked':False,
         'whole_retention_passed':False}
