"""Source XML contract only: not an Android manifest-merge or installed-APK proof."""
import copy
from pathlib import Path
import unittest
import xml.etree.ElementTree as ET

ROOT = Path(__file__).resolve().parents[2]
ANDROID = '{http://schemas.android.com/apk/res/android}'
PACKAGE = 'app.netpilot.android'
RECEIVER = PACKAGE + '.AndroidExactHostControlDebugReceiver'
SERVICE = PACKAGE + '.AndroidExactHostControlDebugJobService'
ACTION = PACKAGE + '.DEBUG_EXACT_HOST_CONTROL'


def need(ok, message):
    if not ok:
        raise AssertionError(message)


def qualified(value):
    if not value:
        return ''
    return PACKAGE + value if value.startswith('.') else PACKAGE + '.' + value if '.' not in value else value


def application(root):
    nodes = root.findall('application')
    need(len(nodes) == 1, 'one original manifest application required')
    return nodes[0]


def exact_component(app, tag, name):
    matches = [node for node in app.findall(tag) if qualified(node.get(ANDROID + 'name')) == name]
    need(len(matches) == 1, 'one exact debug component required: ' + name)
    return matches[0]


def validate_debug(debug, main):
    app = application(debug)
    need(app.get(ANDROID + 'process') is None and application(main).get(ANDROID + 'process') is None,
         'debug bridge must share the production default process')
    for tag, name, permission in (('receiver', RECEIVER, 'android.permission.DUMP'),
                                  ('service', SERVICE, 'android.permission.BIND_JOB_SERVICE')):
        node = exact_component(app, tag, name)
        need(node.get(ANDROID + 'permission') == permission and node.get(ANDROID + 'exported') == 'true' and
             node.get(ANDROID + 'process') is None and node.get(ANDROID + 'enabled') in (None, 'true'),
             'exact debug permission/export/default-process contract')
    receiver = exact_component(app, 'receiver', RECEIVER)
    filters = receiver.findall('intent-filter')
    need(len(filters) == 1 and len(filters[0]) == 1 and filters[0][0].tag == 'action' and
         filters[0][0].get(ANDROID + 'name') == ACTION, 'one exact debug action required')
    need(not exact_component(app, 'service', SERVICE).findall('intent-filter'), 'JobService is not an action ingress')


def validate_non_debug(root):
    for node in root.iter():
        if node.tag in ('activity', 'activity-alias', 'receiver', 'service', 'provider'):
            for field in ('name', 'targetActivity'):
                need(qualified(node.get(ANDROID + field)) not in (RECEIVER, SERVICE), 'debug bridge component leaked to nondebug')
        if node.tag == 'action':
            need(node.get(ANDROID + 'name') != ACTION, 'debug bridge action leaked to nondebug')


class ExactHostControlDebugManifestTest(unittest.TestCase):
    def setUp(self):
        base = ROOT / 'ui/flutter/android/app/src'
        self.debug = ET.parse(base / 'debug/AndroidManifest.xml').getroot()
        self.main = ET.parse(base / 'main/AndroidManifest.xml').getroot()

    def test_actual_debug_components_are_privileged_and_share_default_process(self):
        validate_debug(self.debug, self.main)

    def test_main_profile_and_optional_release_have_no_debug_entry(self):
        base = ROOT / 'ui/flutter/android/app/src'
        for variant in ('main', 'profile', 'release'):
            path = base / variant / 'AndroidManifest.xml'
            with self.subTest(variant=variant):
                if path.exists():
                    validate_non_debug(ET.parse(path).getroot())
                else:
                    self.assertEqual('release', variant)

    def test_unrelated_debug_DUMP_component_does_not_change_selected_contract(self):
        debug = copy.deepcopy(self.debug)
        ET.SubElement(application(debug), 'receiver', {ANDROID + 'name': '.UnrelatedDebugReceiver',
            ANDROID + 'exported': 'true', ANDROID + 'permission': 'android.permission.DUMP'})
        validate_debug(debug, self.main)

    def test_each_missing_or_weakened_component_is_rejected(self):
        for tag, name in (('receiver', RECEIVER), ('service', SERVICE)):
            for field, value in (('permission', 'android.permission.INTERNET'), ('exported', 'false'),
                                 ('process', ':unrelated'), ('enabled', 'false')):
                debug = copy.deepcopy(self.debug)
                exact_component(application(debug), tag, name).set(ANDROID + field, value)
                with self.subTest(component=name, field=field), self.assertRaises(AssertionError):
                    validate_debug(debug, self.main)
            debug = copy.deepcopy(self.debug); app = application(debug); app.remove(exact_component(app, tag, name))
            with self.subTest(component=name, missing=True), self.assertRaises(AssertionError):
                validate_debug(debug, self.main)

    def test_duplicate_component_extra_action_or_wrong_action_is_rejected(self):
        for mode in ('duplicate', 'extra-action', 'wrong-action'):
            debug = copy.deepcopy(self.debug); app = application(debug)
            receiver = exact_component(app, 'receiver', RECEIVER)
            if mode == 'duplicate':
                app.append(copy.deepcopy(receiver))
            elif mode == 'extra-action':
                ET.SubElement(receiver.find('intent-filter'), 'action', {ANDROID + 'name': 'unexpected.action'})
            else:
                receiver.find('intent-filter/action').set(ANDROID + 'name', 'unexpected.action')
            with self.subTest(mode=mode), self.assertRaises(AssertionError):
                validate_debug(debug, self.main)

    def test_non_debug_component_or_action_leak_is_rejected(self):
        for mode in ('receiver', 'service', 'action'):
            root = ET.fromstring('<manifest><application/></manifest>'); app = application(root)
            if mode == 'action':
                receiver = ET.SubElement(app, 'receiver', {ANDROID + 'name': '.OtherReceiver'})
                intent = ET.SubElement(receiver, 'intent-filter'); ET.SubElement(intent, 'action', {ANDROID + 'name': ACTION})
            else:
                ET.SubElement(app, mode, {ANDROID + 'name': RECEIVER if mode == 'receiver' else SERVICE})
            with self.subTest(mode=mode), self.assertRaises(AssertionError):
                validate_non_debug(root)


if __name__ == '__main__':
    unittest.main()
