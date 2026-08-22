import sys
sys.dont_write_bytecode=True
import copy
import importlib.util
from pathlib import Path
import unittest

MODULE=Path(__file__).resolve().parents[1]/'android_preserved_p8_read_trace.py'
spec=importlib.util.spec_from_file_location('p8_trace',MODULE);P=importlib.util.module_from_spec(spec);spec.loader.exec_module(P)

def trace():
 rows=[]
 for index,name in enumerate(P.CHECKPOINTS):
  begins=0 if index<7 else 1;deletes=1 if index==11 else 0
  query=0 if index<7 else (2 if index<10 else 3+index-10)
  counts={'verification_actions':{'BEGIN':begins,'QUERY':query,'CONTEXT':0 if index<7 else 1},'mutation_refs':{'OPERATION_CONFIRM_ENHANCEMENT_GRANT':2},
          'intent_actions':{'CREATE':begins,'DELETE':deletes}}
  rows.append({'stage':name,'scalar_counts':counts})
 expiry=rows[8];expiry.update(expiry_before_counts=copy.deepcopy(expiry['scalar_counts']),expiry_after_counts=copy.deepcopy(expiry['scalar_counts']),
  original_valid_until_unix_ms=5000,wait_start_unix_ms=1000,wait_end_unix_ms=5001,
  wait_start_elapsed_realtime_ns=2_000_000_000,wait_end_elapsed_realtime_ns=6_001_000_000,wait_elapsed_realtime_ms=4001)
 rows[10].update(before_back_counts=copy.deepcopy(rows[9]['scalar_counts']),after_reopen_counts=copy.deepcopy(rows[10]['scalar_counts']))
 return rows

class Tests(unittest.TestCase):
 def test_valid_component_trace_allows_original_Query_growth_but_never_whole_pass(self):
  result=P.validate_p8_read_trace(trace());self.assertTrue(result['P8_scalar_read_trace_checked']);self.assertFalse(result['whole_retention_passed'])
  self.assertFalse(result['UI_native_ticket_SQLite_archive_or_whole_retention_checked'])
 def test_cold_form_Context_reads_are_counted_and_original_Begin_reads_a_new_Context(self):
  rows=trace()
  for index,row in enumerate(rows):
   row['scalar_counts']['verification_actions']['CONTEXT']=0 if index==0 else (2 if index<7 else 3)
  rows[8]['expiry_before_counts']=copy.deepcopy(rows[8]['scalar_counts']);rows[8]['expiry_after_counts']=copy.deepcopy(rows[8]['scalar_counts'])
  rows[10]['before_back_counts']=copy.deepcopy(rows[9]['scalar_counts']);rows[10]['after_reopen_counts']=copy.deepcopy(rows[10]['scalar_counts'])
  result=P.validate_p8_read_trace(rows);self.assertTrue(result['Context_counted_not_ignored']);self.assertEqual(result['original_Begin_Context_delta_from_form'],1)
 def test_original_Begin_cannot_reuse_only_a_cold_or_form_Context(self):
  rows=trace()
  for row in rows:row['scalar_counts']['verification_actions']['CONTEXT']=1
  with self.assertRaisesRegex(P.P8ReadTraceError,'CONTEXT'):P.validate_p8_read_trace(rows)
 def test_Context_cannot_regress_or_grow_during_expiry_Back_or_Done(self):
  for index in (8,9,10,11):
   rows=trace()
   for row in rows[index:]:row['scalar_counts']['verification_actions']['CONTEXT']=2
   with self.subTest(index=index),self.assertRaisesRegex(P.P8ReadTraceError,'CONTEXT'):P.validate_p8_read_trace(rows)
  rows=trace();rows[3]['scalar_counts']['verification_actions']['CONTEXT']=1
  with self.assertRaisesRegex(P.P8ReadTraceError,'CONTEXT'):P.validate_p8_read_trace(rows)
 def test_missing_extra_and_reordered_checkpoints_rejected(self):
  for rows in (trace()[:-1],trace()+[trace()[-1]],list(reversed(trace()))):
   with self.assertRaises(P.P8ReadTraceError):P.validate_p8_read_trace(rows)
 def test_cold_or_reopen_begin_and_typed_mutation_or_CAS_rejected(self):
  for index,section,key in ((1,'verification_actions','BEGIN'),(10,'verification_actions','BEGIN'),
                            (5,'mutation_refs','OPERATION_CLEAR_RUNTIME_TARGET'),(10,'intent_actions','CREATE'),(9,'intent_actions','DELETE')):
   rows=trace();rows[index]['scalar_counts'][section][key]=999
   with self.subTest(index=index,key=key),self.assertRaises(P.P8ReadTraceError):P.validate_p8_read_trace(rows)
 def test_stale_reopen_snapshot_is_not_relabelled_as_the_final_checkpoint(self):
  rows=trace();rows[10]['scalar_counts']['verification_actions']['QUERY']+=1
  with self.assertRaises(P.P8ReadTraceError):P.validate_p8_read_trace(rows)
 def test_early_ACK_or_cancel_and_counter_reset_rejected(self):
  for index,section,key,value in ((8,'intent_actions','DELETE',1),(9,'verification_actions','CANCEL',1),(11,'verification_actions','QUERY',0)):
   rows=trace();rows[index]['scalar_counts'][section][key]=value
   with self.assertRaises(P.P8ReadTraceError):P.validate_p8_read_trace(rows)
 def test_expiry_requires_real_deadline_crossing_and_same_verification_write_maps(self):
  for mode in ('query','beforedeadline','clockjump','alreadyexpired'):
   rows=trace();e=rows[8]
   if mode=='query':e['expiry_after_counts']['verification_actions']['QUERY']+=1
   elif mode=='beforedeadline':e['wait_end_unix_ms']=4000
   elif mode=='clockjump':e['wait_end_unix_ms']+=10000
   else:e['wait_start_unix_ms']=5000
   with self.subTest(mode=mode),self.assertRaises(P.P8ReadTraceError):P.validate_p8_read_trace(rows)
 def test_foreign_sensitive_counter_keys_bool_and_negative_values_rejected(self):
  for section,key,value in (('verification_actions','new_unknown',1),('mutation_refs','https://secret.invalid',1),
                             ('intent_actions','CREATE',True),('intent_actions','DELETE',-1)):
   rows=trace();rows[1]['scalar_counts'][section][key]=value
   with self.assertRaises(P.P8ReadTraceError):P.validate_p8_read_trace(rows)

if __name__=='__main__':unittest.main(verbosity=2)
