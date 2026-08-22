"""Read-only native/business leaf for three preserved target-repair cases.

Inputs are actual archived observations selected by the whole verifier. This
module performs no I/O and never grants an overall retention or device PASS.
Synthetic unit fixtures exercise the checker, not a phone or native runtime.
"""
from __future__ import annotations

import base64
from datetime import datetime
import hashlib
import ipaddress
import json
import math
import re

from scripts.targetlab.verify_scoped_authority_fair20_report import Protocol, Rejected

MODES = ("temporary_ui", "persistent_ui", "temporary_api_expiry")
HASH = re.compile(r"[0-9a-f]{64}\Z")
SHA = re.compile(r"sha256:[0-9a-f]{64}\Z")


class TargetRepairNativeError(ValueError):
    pass


def need(value, label):
    if not value:
        raise TargetRepairNativeError(label)


def integer(value, label, minimum=0, maximum=(1 << 63)-1):
    need(type(value) is int and minimum <= value <= maximum, label)
    return value


def native_json(raw):
    need(isinstance(raw, str) and len(raw.encode()) <= 256*1024, "native_JSON_bound")
    def pairs(rows):
        out = {}
        for key, value in rows:
            need(key not in out, "native_JSON_duplicate")
            out[key] = value
        return out
    try:
        result = json.loads(raw, object_pairs_hook=pairs,
                            parse_constant=lambda _: (_ for _ in ()).throw(TargetRepairNativeError("native_JSON_nonfinite")))
    except (ValueError, TypeError, UnicodeError):
        raise TargetRepairNativeError("native_JSON_invalid") from None
    need(isinstance(result, dict), "native_JSON_object")
    return result


def decoded(protocol, name, value):
    need(isinstance(value, str) and len(value) <= 8*1024*1024, "protobuf_base64_bound")
    try:
        raw = base64.b64decode(value, validate=True)
        need(0 < len(raw) <= 4*1024*1024 and base64.b64encode(raw).decode()==value, "protobuf_bytes_canonical_bound")
        return protocol.decode(name, raw)
    except (Rejected, ValueError, TypeError, UnicodeError):
        raise TargetRepairNativeError("invalid_actual_protobuf:"+name) from None


def compact(protocol, name, value):
    """Normalize only protobuf defaults, with strict JSON scalar types first."""
    full = name if name.startswith("netpilot.") else "netpilot.v1."+name
    fields = {f['name']: f for f in protocol.messages[full].values()}
    need(isinstance(value, dict) and set(value) <= set(fields), "native_proto_fields:"+name)
    for key, item in value.items():
        f = fields[key]
        values = item if f['label'] == 3 else [item]
        if f['label'] == 3:
            need(isinstance(item, list), "native_proto_repeated")
        for entry in values:
            if f['type'] == 11:
                compact(protocol, f['target'], entry)
            elif f['type'] == 8:
                need(type(entry) is bool, "native_proto_boolean")
            elif f['type'] == 9:
                need(isinstance(entry, str), "native_proto_string")
            elif f['type'] == 12:
                need(isinstance(entry, bytes), "native_proto_bytes")
            elif f['type'] in (1, 2):
                need(type(entry) in (int, float) and math.isfinite(entry), "native_proto_finite")
            else:
                integer(entry, "native_proto_integer", -(1 << 63), (1 << 64)-1)
    return protocol.canonical_mutation(name, value)


def same(protocol, name, left, right, label):
    need(compact(protocol, name, left) == compact(protocol, name, right), label)


def unique(rows, predicate, label):
    found = [row for row in rows if predicate(row)]
    need(len(found) == 1, label)
    return found[0]


class Check:
    def __init__(self, protocol, mode, profile, target, fixture, outer, flow, intents, owner):
        need(type(protocol) is Protocol and protocol.fingerprint == 'sha256:'+Protocol.SCHEMA_SHA, "current_protocol_required")
        need(mode in MODES and isinstance(intents, (list, tuple)) and len(intents) == (0 if mode == 'temporary_api_expiry' else 3), "fixed_mode_original_intents")
        self.p, self.mode, self.profile, self.target = protocol, mode, profile, target
        self.fixture, self.outer, self.flow, self.intents, self.owner = fixture, outer, flow, intents, owner
        for intent in intents:
            compact(protocol,'TargetOperationIntent',intent)
            need(re.fullmatch(r'toi1_[0-9a-f]{32}',intent.get('intent_id','')) and
                 integer(intent.get('created_unix_ms'),'original_full_intent_created',1)>0, 'independent_full_typed_intent_identity')
        self.pub = fixture['public_probe']
        need(target == {'kind':'domain','value':'www.baidu.com','port':443,'protocol':'tcp','family':'any'} and
             self.pub['host'] == target['value'] and self.pub['path'] == '/favicon.ico', "existing_public_target_contract")
        address = ipaddress.ip_address(self.pub['address'])
        need(address.version == 4 and address.is_global and not address.is_multicast and HASH.fullmatch(self.pub['body_sha256']) and
             1 <= integer(self.pub['body_bytes'], 'known_content_size') <= 65536, "known_public_address_content")
        need(owner['profile_id'] == profile and owner['run_id'] == fixture['manifest']['run_id'] == outer['run_id'] and
             re.fullmatch('[0-9a-f]{16}', owner['run_id']) and owner['configuration_revision'] == outer['configuration_revision'] and
             SHA.fullmatch(owner['profile_content_sha256']) and HASH.fullmatch(owner['artifact_sha256']) and
             re.fullmatch(r'rm1:[0-9a-f]{32}:[1-9][0-9]*', owner['owner_epoch']), "independent_owner_fixture_binding")
        self.artifact = 'sha256:'+owner['artifact_sha256']
        need(outer['owner_epoch'] == owner['owner_epoch'] and outer['temporary_profile_id'] == profile and
             outer['applied_artifact_sha256'] == owner['artifact_sha256'] and
             'sha256:'+outer['profile_yaml_sha256'] == owner['profile_content_sha256'], "original_Start_native_materialization_binding")
        native = outer['initial_native_snapshot']
        need(native['installed'] is True and native['enforcement_mode'] == 'enforce' and
             native['owner_epoch'] == owner['owner_epoch'] and native['profile_id'] == profile and
             native['profile_content_sha256'] == owner['profile_content_sha256'] and
             native['policy_sha256'] == outer['policy_sha256'] and SHA.fullmatch(native['catalog_identity_sha256']), "actual_initial_native_publication")
        need(native.get('default_entry_absent') is True and native.get('default_plan') is None, 'no_legacy_default_plan_substituted_for_explicit_scope')
        self.catalog = native['catalog_identity_sha256']
        self.exchanges = []
        for key in ('exchanges', 'scoped_preparation_exchanges'):
            rows = flow.get(key, [])
            need(isinstance(rows, list) and len(rows) <= 20000, "retained_exchange_bound")
            for row in rows:
                q = decoded(protocol, 'RequestEnvelope', row['request_base64'])
                a = decoded(protocol, 'ResponseEnvelope', row['response_base64'])
                need(q.get('protocol_version') == a.get('protocol_version') == 1 and
                     q.get('schema_fingerprint') == a.get('schema_fingerprint') == protocol.fingerprint and
                     q.get('request_id') == a.get('request_id') and bool(q.get('request_id')) and
                     integer(a.get('completed_unix_ms'), 'actual_response_time', 1) > 0 and isinstance(q.get('execute'), dict), "actual_exchange_correlation")
                need('error' in a or isinstance(a.get('execute'),dict) and set(q['execute']) == set(a['execute']), 'actual_exchange_operation_correlation')
                self.exchanges.append((q, a))
        self.rows = flow['requests']
        need(isinstance(self.rows, list) and 1 <= len(self.rows) <= 32 and
             len({r['request_id'] for r in self.rows}) == len(self.rows), "independent_business_requests")
        self.seen_flows = set()
        self.records = []
        self.persistent = []
        for _, answer in self.exchanges:
            for key, destination in (('read_runtime_temporary_target_route', self.records), ('read_runtime_persistent_repairs', self.persistent)):
                page = answer.get('execute', {}).get(key)
                if page is not None:
                    need(page.get('profile_id') == profile and page.get('configuration_revision') == owner['configuration_revision'] and page.get('complete', True) is True, "actual_record_page_owner")
                    version = page.get('source_state_version', {})
                    need(version.get('lineage') == owner['source_state_version']['lineage'] and
                         integer(version.get('generation'), 'record_source_generation', 1, (1 << 64)-1) >= owner['source_state_version']['generation'], 'actual_record_Core_lineage_covers_Start')
                    destination.extend((r, answer['completed_unix_ms']) for r in page.get('records', []))

    def row(self, label):
        return unique(self.rows, lambda r:r['label'] == label, 'business_role:'+label)

    def response(self, name, text):
        return decoded(self.p, name, self.flow[text])

    def publication(self, pub):
        need(pub['owner_epoch'] == self.owner['owner_epoch'] and pub['artifact_sha256'] == self.artifact and
             integer(pub['native_epoch'], 'native_publication_epoch', 1, (1 << 64)-1) > 0 and
             bool(pub['rule_revision']) and bool(pub['proxy_revision']), "same_original_native_owner_artifact")

    def source(self, source):
        grant = source['grant']
        need(source['target'] == self.target and grant['profile_id'] == self.profile and
             grant['profile_content_sha256'] == self.owner['profile_content_sha256'] and
             grant['configuration_revision'] == self.owner['configuration_revision'] and
             source['original_adapter'] == self.fixture['proxy_name'] and source['rule_space'] == 'main' and
             'actual_rule_index' in source and source['actual_rule_index'] == 0 and bool(source['rule_fingerprint']), "scoped_record_actual_target_configuration")
        need(grant.get('record_id') and integer(grant.get('record_revision'),'source_grant_revision',1)>0 and
             SHA.fullmatch(grant.get('record_sha256','')), 'actual_scoped_grant_identity_for_SQL_crosscheck')
        self.publication(source['publication'])

    def business(self, row, winner=None, *, success=True, live=True, source=None, tls_failure=True):
        need(re.fullmatch(r'req-[0-9a-f]{32}', row['request_id']) and row['hostname'] == self.pub['host'] and
             row['port'] == 443 and row['protocol'] == 'tcp' and row['expected_body_sha256'] == self.pub['body_sha256'] and
             row['expected_body_bytes'] == self.pub['body_bytes'], "actual_business_target_content")
        start = integer(row['started_unix_ms'], 'request_started', 1)
        end = integer(row['ended_unix_ms'], 'request_ended', start)
        elapsed = row['elapsed_ms']
        need(type(elapsed) in (int,float) and math.isfinite(elapsed) and elapsed >= 0 and
             abs((end-start)-elapsed) <= 1000, "actual_request_clock_observation")
        need(row['success'] is success and (not tls_failure and not success or row.get('application_tcp_connected') is True), "actual_business_completion")
        if success:
            need(row['tls_identity_verified'] is True and row['tls_identity_status'] == 'verified' and
                 row['tls_trust'] == 'platform_default_trust_store_and_https_hostname' and HASH.fullmatch(row['tls_leaf_sha256']) and
                 row['http_request_state'] == 'sent' and row['http_status'] == row['observed_http_status'] == 200 and
                 row['observed_content_length'] == row['complete_response_bytes'] == row['observed_body_bytes'] == self.pub['body_bytes'] and
                 row['response_body_sha256'] == row['observed_body_sha256'] == self.pub['body_sha256'], "actual_TLS_and_complete_known_HTTP_body")
        elif tls_failure:
            need(row['failure_phase'] == 'tls_identity' and row.get('tls_identity_verified', False) is False and
                 row['http_request_state'] == 'not_started' and 'complete_response_bytes' not in row, "original_TLS_failure_not_content_success")
        if not live:
            return
        flow, m = row['native_flow'], row['native_flow']['metadata']
        need(flow['id'] and flow['id'] not in self.seen_flows, "independent_new_native_flow")
        self.seen_flows.add(flow['id'])
        began = datetime.fromisoformat(flow['start'].replace('Z', '+00:00'))
        need(began.utcoffset() is not None and start-250 <= began.timestamp()*1000 <= end+250 and
             flow['state'] in ('active','recently_closed') and flow['chains'] and (winner is None or flow['chains'][0] == winner), "actual_native_flow_time_path")
        need(1 <= integer(row['application_local_port'], 'local_socket_port') <= 65535 and
             int(m['sourcePort']) == row['application_local_port'] and m['host'] == self.pub['host'] and int(m['destinationPort']) == 443 and
             m['destinationIP'] == self.pub['address'] and m['routeOwnerEpoch'] == self.owner['owner_epoch'] and
             m['routeCatalogIdentitySha256'] == self.catalog and m['routeResolutionKind'] == 'concrete_rule' and
             m['routeResolutionMode'] == 'rule' and m['routeOriginalAdapter'] == self.fixture['proxy_name'] and
             m['routeRuleSpace'] == 'main' and m['routeRuleIndexKnown'] is True and m.get('routeRuleIndex',0) == 0,
             'actual_native_socket_rule_owner_join')
        if source is not None:
            pub = source['publication']
            need(m['routeRuleFingerprint'] == source['rule_fingerprint'] and int(m['routeAuthorityEpoch']) == pub['native_epoch'] and
                 m['routeAuthorityRuleRevision'] == pub['rule_revision'] and m['routeAuthorityProxyRevision'] == pub['proxy_revision'], "source_native_rule_publication_join")

    def verification(self, begin, answer, query, raw=None):
        contract = {'path':self.pub['path'],'status_code':200,'body_sha256':self.pub['body_sha256'],'body_limit':self.pub['body_bytes']}
        ticket = begin['ticket']; src = ticket['source']
        need(begin['profile_id'] == self.profile and begin['target'] == self.target and begin['http_contract'] == contract and
             begin.get('scoped_capture_reference') and begin.get('scoped_selected_candidate_reference') and
             not begin.get('candidate_tags') and not begin.get('use_rule_paths',False) and not begin.get('fixed_destination_ip','') and
             not ticket.get('route_snapshot_sha256','') and not ticket.get('route_snapshot_generation',0) and
             100 <= begin['timeout_ms'] <= 15000 and begin['deadline_unix_ms'] > 0, "original_scoped_diagnostic_Begin")
        need(src['owner_epoch'] == self.owner['owner_epoch'] and src['artifact_sha256'] == self.artifact and
             all(src.get(k) for k in ('capture_id','network_context_id','dns_context_id','android_network_generation','network_generation','dns_epoch')), "original_native_ticket_source")
        need(query == {'query':ticket} and answer['ticket'] == ticket and answer['profile_id'] == self.profile and
             answer['target'] == self.target and answer['fixed_destination_ip'] == self.pub['address'] and
             answer['disposition'] == 'completed' and answer['reason_code'] == 'checks_finished' and
             answer.get('native_calls_pending',False) is False and answer.get('dns_exchanges',0) == 0 and
             answer['manual_scope'] == 'manual_target_observed_native_context' and SHA.fullmatch(answer['comparison_identity_sha256']), "same_ticket_settled_native_comparison")
        start = integer(answer['started_unix_ns'], 'comparison_started', 1); end = integer(answer['ended_unix_ns'], 'comparison_ended', start)
        need(end//1000000 <= begin['deadline_unix_ms'] and end-start <= 15000000000, "original_comparison_deadline")
        rows = answer['results']; need(len(rows) == 2 and len({r['path'] for r in rows}) == 2, 'exact_two_native_paths')
        selected = unique(rows, lambda r:r['path'] == begin['scoped_selected_candidate_reference'], 'actual_selected_native_branch')
        original = unique(rows, lambda r:r is not selected, 'actual_original_native_branch')
        for r in rows:
            need(r['target'] == self.target and r.get('context_valid') is True and 0 <= r.get('elapsed_ms',0) <= (end-start)//1000000+1,
                 'native_path_target_context_elapsed')
            need(isinstance(r.get('actual_chain'),list) and 1 <= len(r['actual_chain']) <= 8 and
                 r['actual_chain'][-1] == r['actual_adapter'] and all(isinstance(v,str) and v for v in r['actual_chain']) and
                 all(not layer.get('failure') for layer in r['layers'] if layer['outcome'] in ('verified','returned_connection')), 'actual_native_adapter_chain_and_verified_layers')
        need([(x['name'],x['outcome']) for x in original['layers']] == [('adapter','returned_connection'),('tls','failed')] and
             original['actual_adapter'] == self.fixture['proxy_name'] and original['actual_chain'][0] == self.fixture['proxy_name'] and
             original.get('body_complete',False) is False, 'actual_original_adapter_then_TLS_failure')
        need([(x['name'],x['outcome']) for x in selected['layers']] == [('adapter','returned_connection'),('tls','verified'),('http','verified')] and
             selected['actual_adapter'] == 'DIRECT' and selected['actual_chain'][0] == 'DIRECT' and selected.get('body_complete') is True and
             selected['http_status'] == 200 and selected['body_bytes'] == self.pub['body_bytes'] and
             selected['body_sha256'] == self.pub['body_sha256'] and HASH.fullmatch(selected['certificate_sha256']), 'selected_TLS_known_content_not_bidirectional_only')
        encoded = json.dumps({'Target':self.target,'Method':'GET','Contract':{'id':'',**contract}},separators=(',',':'),ensure_ascii=False).encode()
        need(selected['http_contract_id'] == hashlib.sha256(encoded).hexdigest(), 'actual_GET_content_contract_identity')
        if raw is not None:
            same(self.p, 'VerifyRuntimeTargetResponse', answer, native_json(raw), 'actual_native_JSON_differs_from_typed_terminal')
        return begin, answer, original, selected

    def temp(self, record):
        scoped = record['scoped']; source = scoped['source']; self.source(source)
        need(scoped['record_id'] == record['record_id'] and scoped['identity_sha256'] == record['record_sha256'] and
             scoped['profile_id'] == self.profile and scoped['revision'] > 0 and record['record_revision'] >= scoped['revision'] and
             record['expires_at_unix_ms']-record['created_at_unix_ms'] == 300000 and
             scoped['created_at_unix_ms'] == record['created_at_unix_ms'] and scoped['expires_at_unix_ms'] == record['expires_at_unix_ms'], 'temporary_original_record_identity_lease')
        status = record['execution_status']
        need(status['record_id'] == record['record_id'] and status['record_revision'] == scoped['revision'] and
             status['record_identity_sha256'] == record['record_sha256'] and status['owner_epoch'] == self.owner['owner_epoch'] and
             status['installation_reference'] and status['observed_at_unix_ms'] > 0 and
             not status.get('snapshot_sha256') and not status.get('snapshot_generation') and not status.get('execution_identity_sha256'), 'actual_scoped_native_installation_identity')
        need((record['state'] == 1 and status['state'] == 3) or (record['state'] in (2,3,4) and status['state'] == 4), 'actual_native_holder_state')
        return source

    def used(self, record, row):
        source = self.temp(record); selected = source['selected_candidate']
        hits = [e for e in record.get('scoped_recent_uses',[]) if e.get('record_id') == record['record_id'] and
                e.get('record_revision') == record['scoped']['revision'] and e.get('record_sha256') == record['record_sha256'] and
                e.get('candidate_reference') == selected['candidate_reference'] and e.get('adapter_chain') == selected['adapter_chain'] and
                e.get('original_destination_ip') == e.get('destination_ip') == self.pub['address'] and not e.get('destination_is_fake_ip',False) and
                e.get('dial_outcome') == 'returned_connection' and e.get('upload_bytes',0) > 0 and e.get('download_bytes',0) >= self.pub['body_bytes'] and
                row['started_unix_ms']-250 <= e.get('started_at_unix_ms',0) <= row['ended_unix_ms']+250 and
                e['started_at_unix_ms'] <= e.get('settled_at_unix_ms',0) <= row['ended_unix_ms']+1000]
        need(bool(hits), 'actual_native_use_correlated_to_new_complete_HTTP')

    def record_rows(self, record_id):
        rows = [(r,t) for r,t in self.records if r['record_id'] == record_id]
        need(rows, 'actual_retained_record_reads_missing')
        for record,_ in rows: self.temp(record)
        need(any(r['state']==1 and r['execution_status']['state']==3 for r,_ in rows), 'original_record_independently_confirmed_active_before_cleanup')
        need(len({r['record_sha256'] for r,_ in rows}) == 1 and all(r['scoped'] == rows[0][0]['scoped'] for r,_ in rows), 'original_record_changed')
        return rows

    def restored(self, row, final, *, ordinary_success=False):
        source = self.temp(final)
        need(final['state'] in (2,3) and final['execution_status']['state'] == 4 and
             final['execution_status']['observed_at_unix_ms'] <= row['started_unix_ms'] and
             not any(e.get('started_at_unix_ms',0) >= row['started_unix_ms']-250 for e in final.get('scoped_recent_uses',[])), 'inactive_original_holder_not_used_by_new_ordinary_request')
        winner = row['native_flow']['chains'][0]
        need(winner in ('DIRECT', self.fixture['proxy_name']), 'ordinary_path_outside_original_allowed_candidates')
        self.business(row, winner, success=ordinary_success or winner == 'DIRECT', source=source)
        need(row['native_flow']['metadata']['routeMatchedAdapter'] == self.fixture['proxy_name'], 'revocation_restored_original_rule_selection')

    def run(self):
        if self.mode == 'temporary_api_expiry':
            return self.api()
        begin = self.intents[0]['verification']
        query = self.response('VerifyRuntimeTargetRequest','ui_scoped_verification_request_protobuf_base64')
        answer = self.response('VerifyRuntimeTargetResponse','ui_scoped_verification_response_protobuf_base64')
        verification = self.verification(begin, answer, query, self.flow['ui_native_comparison_json_raw'])
        history = unique(self.rows,lambda r:r['request_id'] == self.flow['history_request_id'],'actual_history_request')
        fresh = unique(self.rows,lambda r:r['request_id'] == self.flow['fresh_source_request_id'],'actual_fresh_source_request')
        need(history is not fresh and history['ended_unix_ms'] <= fresh['started_unix_ms'] and
             fresh['ended_unix_ms'] <= answer['started_unix_ns']//1000000+1000, 'independent_history_then_new_source_then_comparison')
        self.business(history,self.fixture['proxy_name'],success=False)
        self.business(fresh,self.fixture['proxy_name'],success=False)
        need([r['label'] for r in self.rows] == ['history-first-tls-failure','original-tls-failure',
             'persistent-UI-independent-future-complete-http' if self.mode == 'persistent_ui' else 'temporary-direct',
             'persistent-UI-after-Rules-revoke-original-path' if self.mode == 'persistent_ui' else 'automatic-after-revoke'], 'complete_physical_UI_business_sequence')
        if self.mode == 'persistent_ui':
            return self.persist(verification, fresh)
        apply, revoke = self.intents[1]['temporary_route_apply'], self.intents[2]['temporary_route_revoke']
        rid = revoke['command']['record_id']; records = self.record_rows(rid)
        source = records[0][0]['scoped']['source']
        same(self.p,'RuntimeTemporaryTargetScopedContext',apply['reviewed_scoped_context'],source,'actual_UI_review_matches_saved_scoped_source')
        need(source['selected_candidate']['candidate_reference'] == begin['scoped_selected_candidate_reference'] and
             source['selected_candidate']['direction'] == 'direct' and source['selected_candidate']['root_name'] == 'DIRECT' and
             source['verified_addresses'] == [{'address':self.pub['address'],'verification_identity_sha256':answer['comparison_identity_sha256']}], 'UI_comparison_backed_exact_address_scope')
        need(source['network_context_id']==begin['ticket']['source']['network_context_id'] and
             source['dns_context_id']==begin['ticket']['source']['dns_context_id'], 'comparison_and_saved_source_network_DNS_context')
        observed = source['observation']
        need(observed['dial_outcome'] == 'returned_connection' and observed['attempt_reference'] and
             fresh['started_unix_ms']-250 <= observed['started_at_unix_ms'] <= fresh['ended_unix_ms']+250 and
             observed['started_at_unix_ms'] <= observed['settled_at_unix_ms'] <= fresh['ended_unix_ms']+1000,
             'UI_saved_source_is_second_business_observation')
        future = self.row('temporary-direct'); self.business(future,'DIRECT',source=source)
        need(any(self._use_matches(r,future) for r,_ in records), 'actual_UI_new_HTTP_native_use')
        final, completed = records[-1]
        need(final['state'] == 2 and completed >= self.row('automatic-after-revoke')['ended_unix_ms'], 'final_UI_revoke_read_after_new_ordinary_request')
        self.restored(self.row('automatic-after-revoke'),final)
        return self.facts([final], answer['ticket'])

    def _use_matches(self, record, row):
        try:
            self.used(record,row); return True
        except TargetRepairNativeError:
            return False

    def facts(self, records, ticket=None):
        sources=[]
        for r in records:
            source=r.get('scoped',{}).get('source')
            if source is not None:
                sources.append({'record_id':r['record_id'],'grant':source['grant'],'publication':source['publication'],
                                'original_record_revision':r['scoped']['revision'],
                                'rule_fingerprint':source['rule_fingerprint'],'target':source['target']})
        return {'schema':'netpilot.target-repair-native-business-leaf.v1','mode':self.mode,'profile_id':self.profile,
                'target':self.target,'owner_epoch':self.owner['owner_epoch'],'artifact_sha256':self.owner['artifact_sha256'],
                'configuration_revision':self.owner['configuration_revision'],
                'verification_ticket':ticket,'records':[{'record_id':r['record_id'],'record_sha256':r['record_sha256'],
                    'original_record_revision':r['scoped']['revision'] if self.mode!='persistent_ui' else r['saved_record_revision'],
                    'record_revision':r['record_revision']} for r in records],
                'record_source_facts_for_independent_SQL_join':sources,
                'business_request_ids':[r['request_id'] for r in self.rows],'native_business_checked':True,
                'whole_retention_pass':False,'evidence_level':'original_archived_observations_not_independent_phone_execution'}

    def persist(self, verification, fresh):
        begin, answer, original, selected = verification
        apply, revoke = self.intents[1]['persistent_repair_apply'], self.intents[2]['persistent_repair_revoke']
        reviewed = apply['scoped']; evidence = reviewed['evidence']
        active = self.response('RuntimePersistentRepairRecord','ui_persistent_installed_record_protobuf_base64')
        used = self.response('RuntimePersistentRepairRecord','ui_persistent_future_use_record_protobuf_base64')
        final = self.response('RuntimePersistentRepairRecord','ui_persistent_revoked_record_protobuf_base64')
        for record in (active,used,final):
            need(any(r == record for r,_ in self.persistent), 'persistent_record_must_be_actual_retained_read')
            need(record['record_id'] == active['record_id'] and record['record_sha256'] == active['record_sha256'] and
                 record['saved_record_revision'] == active['saved_record_revision'] and record['scoped'] == active['scoped'] and
                 record['scoped']['reviewed'] == reviewed and record['execution_status']['owner_epoch'] == self.owner['owner_epoch'] and
                 record['execution_status']['record_id'] == record['record_id'] and record['execution_status']['record_revision'] == record['record_revision'] and
                 record['execution_status']['record_sha256'] == record['record_sha256'], 'original_persistent_record_and_owner')
        command = apply['command']
        need(command.get('acknowledge_expanded_scope') is False and command.get('acknowledge_priority') is False and
             command.get('acknowledge_persistent') is True and not apply.get('potential_priority_changes') and
             reviewed['profile_id'] == self.profile and reviewed['profile_content_sha256'] == self.owner['profile_content_sha256'] and reviewed['configuration_revision'] == self.owner['configuration_revision'] and
             reviewed.get('scope_expanded',False) is False and reviewed['new_connections_only'] is True and reviewed['business_completion'] == 'unconfirmed' and
             reviewed['scope'].get('domains') == [self.pub['host']] and reviewed['scope'].get('address_prefixes') == [self.pub['address']+'/32'] and
             not reviewed['scope'].get('domain_suffixes') and not reviewed['scope'].get('address_providers') and
             reviewed['recipe']['original_root']['name'] == self.fixture['proxy_name'] and reviewed['recipe']['selected_root']['name'] == 'DIRECT' and
             reviewed['recipe']['original_direction'] == 'proxy' and reviewed['recipe']['selected_direction'] == 'direct', 'independent_exact_persistent_review_permissions_scope')
        permissions = reviewed['permissions']
        need(not permissions.get('within_original_group',False) and permissions['allow_selected_other_root'] is True and
             permissions['proxy_to_direct'] is True and not permissions.get('direct_to_proxy',False), 'explicit_persistent_direction_permissions')
        need(evidence['target'] == self.target and evidence['destination_ip'] == self.pub['address'] and evidence['http_contract'] == begin['http_contract'] and
             evidence['comparison_reference'] == begin['ticket']['verification_id'] and evidence['selected_candidate_reference'] == begin['scoped_selected_candidate_reference'], 'persistent_original_diagnostic_evidence')
        need(reviewed['rule']['original_adapter'] == self.fixture['proxy_name'] and reviewed['rule']['rule_space'] == 'main' and
             reviewed['rule'].get('rule_index',0) == 0 and reviewed['rule']['rule_fingerprint'] == answer['rule_fingerprint'] == fresh['native_flow']['metadata']['routeRuleFingerprint'], 'persistent_actual_original_rule_anchor')
        for key, result in (('original',original),('selected',selected)):
            detached = {k:v for k,v in result.items() if k not in ('actual_adapter','actual_chain')}
            same(self.p,'RuntimeTargetVerificationResult',evidence[key],detached,'persistent_detached_result_matches_original_native')
        need(0 < evidence['verified_at_unix_ms'] < evidence['valid_until_unix_ms'] and
             evidence['valid_until_unix_ms']-evidence['verified_at_unix_ms'] <= 120000 and
             evidence['verified_at_unix_ms'] <= reviewed['created_at_unix_ms'] < reviewed['review_until_unix_ms'] <= evidence['valid_until_unix_ms'] and
             reviewed['review_until_unix_ms']-reviewed['created_at_unix_ms'] <= 30000, 'fixed_persistent_review_evidence_deadlines')
        future = self.row('persistent-UI-independent-future-complete-http'); self.business(future,'DIRECT')
        events = used.get('scoped_recent_uses',[])
        need(any(e.get('record_id') == active['record_id'] and e.get('record_sha256') == active['record_sha256'] and
                 e.get('saved_record_revision') == active['saved_record_revision'] and e.get('activation_revision') == used['record_revision'] and
                 e.get('collection_epoch') == used['execution_status']['collection_epoch'] and e.get('target') == self.target and
                 e.get('rule') == reviewed['rule'] and e.get('destination_ip') == self.pub['address'] and not e.get('destination_is_fake_ip',False) and
                 e.get('adapter_chain',[])[-1:] == ['DIRECT'] and e.get('outcome') == 'stream_complete' and e.get('upload_bytes',0)>0 and
                 e.get('download_bytes',0) >= self.pub['body_bytes'] and future['started_unix_ms']-250 <= e.get('started_at_unix_ms',0) <= future['ended_unix_ms']+250 and
                 e['started_at_unix_ms'] <= e.get('ended_at_unix_ms',0) <= future['ended_unix_ms']+1000 for e in events), 'persistent_actual_native_stream_complete_business')
        need(active['state'] == used['state'] == 1 and active['execution_status']['state'] == used['execution_status']['state'] == 'confirmed_active' and
             final['state'] == 4 and final['execution_status']['state'] == 'confirmed_inactive' and final['execution_status']['record_id'] == active['record_id'] and
             final['execution_status']['record_revision'] == final['record_revision'] and final['execution_status']['record_sha256'] == final['record_sha256'] and
             revoke['command']['record_id'] == active['record_id'] and revoke['command']['expected_record_sha256'] == active['record_sha256'] and revoke['scoped'] == reviewed,
             'original_UI_persistent_revoke_native_terminal')
        restored = self.row('persistent-UI-after-Rules-revoke-original-path')
        self.business(restored,self.fixture['proxy_name'],success=False)
        need(final['execution_status']['observed_at_unix_ms'] <= restored['started_unix_ms'] and
             not any(e.get('started_at_unix_ms',0) >= restored['started_unix_ms'] for e in final.get('scoped_recent_uses',[])), 'no_persistent_use_after_Rules_revoke')
        need(restored['native_flow']['metadata']['routeRuleFingerprint'] == reviewed['rule']['rule_fingerprint'] and
             restored['native_flow']['metadata']['routeMatchedAdapter'] == self.fixture['proxy_name'], 'persistent_revoke_restores_original_rule')
        return self.facts([final],begin['ticket'])

    def api(self):
        need([r['label'] for r in self.rows] == ['temporary-scoped-source','temporary-direct','automatic-after-revoke','exclusive-proxy-no-hidden-fallback',
             'automatic-after-failed-preference','temporary-before-expiry','automatic-after-expiry'], 'complete_API_business_sequence_not_comparison_slice')
        applies = {}; revokes = {}
        for q,a in self.exchanges:
            for op,destination in (('apply_runtime_temporary_target_route',applies),('revoke_runtime_temporary_target_route',revokes)):
                if op not in q['execute']: continue
                need('error' not in a, 'original_API_mutation_not_successful')
                response = a['execute'][op]; ref = q['mutation_ref']
                need(response['mutation']['ref'] == ref and response['mutation']['state'] == 3, 'same_original_API_mutation_terminal')
                need(q['execute'][op]['profile_id'] == response['profile_id'] == self.profile, 'original_API_mutation_profile')
                identity = ref['logical_id']
                if identity in destination:
                    need(destination[identity][0]['mutation_ref'] == ref and destination[identity][1] == response, 'duplicate_API_intent_changed_terminal')
                    same(self.p,'ExecuteRequest',destination[identity][0]['execute'],q['execute'],'duplicate_API_intent_changed_command')
                else: destination[identity] = (q,response)
        need(len(applies) == 3 and len(revokes) == 2, 'three_original_API_Apply_two_Revoke_not_six_new_commands')
        ids = [a['result']['record_id'] for _,a in applies.values()]
        need(len(set(ids)) == 3, 'distinct_original_API_records')
        finals = [self.record_rows(rid)[-1][0] for rid in ids]
        for q,response in applies.values():
            result=response['result']; final=unique(finals,lambda r:r['record_id']==result['record_id'],'Apply_result_original_record')
            need(result['profile_id']==self.profile and result['record_sha256']==final['record_sha256'] and
                 result['record_revision']==final['scoped']['revision'] and result['expires_at_unix_ms']==final['expires_at_unix_ms'] and
                 result['state']==1 and result['applies_to_new_connections'] is True and q['execute']['apply_runtime_temporary_target_route']['preview_id'],
                 'original_Apply_result_matches_actual_native_record')
        for q,response in revokes.values():
            result=response['result']; command=q['execute']['revoke_runtime_temporary_target_route']
            final=unique(finals,lambda r:r['record_id']==command['record_id'],'Revoke_original_record')
            need(result['profile_id']==self.profile and result['record_id']==final['record_id'] and result['record_sha256']==final['record_sha256']==command['expected_record_sha256'] and
                 result['record_revision']==final['record_revision'] and result['state']==2 and command['expected_record_revision'] < final['record_revision'],
                 'original_Revoke_result_matches_inactive_native_record')
        expired = unique(finals,lambda r:r['state'] == 3,'one_naturally_expired_original_record')
        need(sum(r['state'] == 2 for r in finals) == 2, 'two_original_API_revoked_records')
        self.business(self.row('temporary-scoped-source'),success=self.row('temporary-scoped-source')['success'],live=False,tls_failure=False)
        first = self.row('temporary-direct'); self.business(first,'DIRECT')
        before = self.row('temporary-before-expiry'); self.business(before,'DIRECT',source=expired['scoped']['source'])
        direct = unique(finals,lambda r:r['state']==2 and r['scoped']['source']['selected_candidate']['root_name']=='DIRECT','original_direct_API_record')
        need(self._use_matches(direct,first) and self._use_matches(expired,before), 'API_native_use_of_original_direct_and_expiring_records')
        self.restored(self.row('automatic-after-revoke'),direct,ordinary_success=True)
        exclusive = unique(finals,lambda r:r['scoped']['source']['selected_candidate']['root_name']==self.fixture['proxy_name'],'original_exclusive_proxy_record')
        self.business(self.row('exclusive-proxy-no-hidden-fallback'),success=False,live=False)
        self.exclusive(exclusive,self.row('exclusive-proxy-no-hidden-fallback'))
        self.restored(self.row('automatic-after-failed-preference'),exclusive,ordinary_success=True)
        timing = self.flow['expiry_timing']; need(timing['record_id']==expired['record_id'] and timing['record_sha256']==expired['record_sha256'] and
             timing['profile_id']==self.profile and timing['owner_epoch']==self.owner['owner_epoch'] and timing['expires_at_unix_ms']==expired['expires_at_unix_ms'],'actual_expiry_timing_original_owner')
        samples = [timing[k] for k in ('before_apply','after_apply','before_wait','after_wait','after_inactive')]
        for sample in samples:
            integer(sample['wall_unix_ms'],'expiry_wall_sample',1); integer(sample['elapsed_realtime_ns'],'expiry_actual_monotonic_sample',1)
        ns=[s['elapsed_realtime_ns'] for s in samples]
        need(ns==sorted(ns) and ns[-1]-ns[1]>=300000000000,'actual_conservative_300_second_monotonic_lower_bound')
        need(samples[0]['wall_unix_ms'] <= expired['created_at_unix_ms'] <= samples[1]['wall_unix_ms'] and
             samples[-1]['wall_unix_ms'] > expired['expires_at_unix_ms'] and samples[-1]['wall_unix_ms'] <= self.row('automatic-after-expiry')['started_unix_ms'], 'expiry_record_time_and_new_request_order')
        self.restored(self.row('automatic-after-expiry'),expired,ordinary_success=True)
        need(self.record_rows(expired['record_id'])[-1][1] >= self.row('automatic-after-expiry')['ended_unix_ms'],'expired_native_holder_read_after_new_request')
        # The direct comparison still needs its original retained Begin/query result.
        comparisons=[]
        for q,a in self.exchanges:
            request=q['execute'].get('verify_runtime_target')
            response=a.get('execute',{}).get('verify_runtime_target')
            if request and 'begin' in request and response and response.get('disposition')=='completed':
                comparisons.append((request['begin'],response))
        if not comparisons:
            begins=[q['execute']['verify_runtime_target']['begin'] for q,_ in self.exchanges if 'begin' in q['execute'].get('verify_runtime_target',{})]
            for begin in begins:
                for q,a in self.exchanges:
                    request=q['execute'].get('verify_runtime_target',{}); response=a.get('execute',{}).get('verify_runtime_target')
                    if request.get('query')==begin['ticket'] and response and response.get('disposition')=='completed': comparisons.append((begin,response))
        begin,answer=unique(comparisons,lambda pair:pair[0].get('http_contract',{}).get('body_sha256')==self.pub['body_sha256'],'original_API_scoped_comparison_terminal')
        self.verification(begin,answer,{'query':begin['ticket']})
        source=direct['scoped']['source']
        need(source['selected_candidate']['candidate_reference']==begin['scoped_selected_candidate_reference'] and
             source['verified_addresses']==[{'address':self.pub['address'],'verification_identity_sha256':answer['comparison_identity_sha256']}],
             'API_direct_record_is_backed_by_original_same_address_comparison')
        need(source['network_context_id']==begin['ticket']['source']['network_context_id'] and source['dns_context_id']==begin['ticket']['source']['dns_context_id'], 'API_comparison_and_saved_source_network_DNS_context')
        return self.facts(finals,begin['ticket'])

    def exclusive(self,record,row):
        begin=native_json(self.flow['exclusive_failure_selection_begin_json_raw']); end=native_json(self.flow['exclusive_failure_selection_end_json_raw'])
        source=record['scoped']['source']; pub=source['publication']
        for key in ('callbacks_in_flight','dropped_count','filtered_count'):
            integer(end[key],'exclusive_'+key)
        def epochs(value):
            found=[]
            if isinstance(value,dict):
                for key,item in value.items():
                    if key=='native_epoch': found.append(integer(item,'exact_unsigned_native_epoch',1,(1<<64)-1))
                    found.extend(epochs(item))
            elif isinstance(value,list):
                for item in value: found.extend(epochs(item))
            return found
        need(epochs(begin) and epochs(end) and all(v==pub['native_epoch'] for v in epochs(begin)+epochs(end)), 'all_original_exclusive_native_epochs_match')
        need(begin['capture_token']==end['capture_token'] and re.fullmatch('rsdc1:[0-9a-f]{32}',end['capture_token']) and
             end['closed'] is True and end['owner_epoch']==self.owner['owner_epoch'] and end['artifact_sha256']==self.artifact and
             end['close_reason']=='ended' and end['observer_released'] is True and end['timer_released'] is True and
             end['callbacks_in_flight']==end['dropped_count']==end['filtered_count']==0, 'actual_exclusive_capture_closed_without_loss')
        need(begin['begin_source']['native_epoch']==end['begin_source']['native_epoch']==pub['native_epoch'] and
             begin['begin_source']['rule_revision']==pub['rule_revision'] and begin['begin_source']['proxy_revision']==pub['proxy_revision'], 'exclusive_same_native_publication')
        rows=[e for e in end['rows'] if e.get('source_port')==row['application_local_port'] and e.get('destination_port')==443 and
              e.get('network')=='tcp' and e.get('rule_fingerprint')==source['rule_fingerprint'] and e.get('rule_index')==0 and
              e.get('source_matches_begin') is True and e.get('owner_same_at_observation') is True and
              e.get('source',{}).get('rule_revision')==pub['rule_revision'] and e.get('source',{}).get('proxy_revision')==pub['proxy_revision'] and
              row['started_unix_ms']-250 <= e.get('started_unix_ns',0)//1000000 <= row['ended_unix_ms']+250 and e.get('finished_unix_ns',0)>=e.get('started_unix_ns',0)]
        selection=unique(rows,lambda e:e['event_kind']=='selection_return','actual_one_exclusive_selection')
        attempt=unique(rows,lambda e:e['event_kind']=='scoped_attempt_return','actual_one_adapter_attempt_no_hidden_fallback')
        whole=unique(rows,lambda e:e['event_kind']=='scoped_whole_dial_return','actual_whole_adapter_failure')
        need(len(rows)==3 and selection['reason']=='scoped_single_primary_selected' and selection['selector_scoped'] is True and
             selection['metadata_scoped'] is True and selection['original_retained'] is False and selection['apply_stage']=='scoped_apply_applied' and
             selection['plan_reason']=='confirmed_temporary_scoped_native_branch' and
             attempt['candidate_direction_known'] is True and attempt['candidate_direct'] is False and attempt['adapter_invoked_known'] is True and
             attempt['adapter_invoked'] is True and attempt['guard_current_known'] is True and attempt['guard_current'] is True and
             attempt['adapter_error_known'] is True and attempt['returned_connection'] is False and whole['returned_connection'] is False and whole['attempt_count']==1 and
             whole['candidate_direction_known'] is True and whole['candidate_direct'] is False and
             attempt['outcome_stage']=='actor_adapter_error' and attempt['adapter_error_code'] in ('proxy_connect_rejected','connection_refused','connection_reset','end_of_stream','network_unreachable','other') and
             SHA.fullmatch(attempt['candidate_sha256']) and selection['candidate_sha256']==whole['candidate_sha256']==attempt['candidate_sha256'], 'actual_exclusive_adapter_error_not_TLS_only_or_hidden_DIRECT')
        need(not any(e.get('started_at_unix_ms',0)>=row['started_unix_ms']-250 for e in record.get('scoped_recent_uses',[])), 'failed_adapter_is_not_successful_native_transport_use')


def validate_target_repair_native(*,protocol,mode,profile_id,target,fixture,outer_report,flow_report,typed_intents,expected_native_owner):
    try:
        return Check(protocol,mode,profile_id,target,fixture,outer_report,flow_report,typed_intents,expected_native_owner).run()
    except TargetRepairNativeError:
        raise
    except (KeyError,TypeError,ValueError,IndexError,OverflowError,Rejected):
        raise TargetRepairNativeError('required_actual_native_business_evidence_invalid_or_missing') from None
