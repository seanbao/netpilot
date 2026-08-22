"""Keep the physical retained-upgrade assertion aligned with the Core migration."""
from pathlib import Path
import re
import unittest


ROOT = Path(__file__).resolve().parents[2]


class AndroidUpgradeSchemaContractTest(unittest.TestCase):
    def test_physical_upgrade_expects_the_actual_current_core_schema(self):
        core = (ROOT / 'internal/appservice/core_state_sqlite.go').read_text()
        physical = (ROOT / 'ui/flutter/android/app/src/androidTest/kotlin/app/netpilot/android/AndroidUpgradeRetentionInstrumentedTest.kt').read_text()
        current = re.findall(r'^\s*coreStateSQLiteStorageSchema\s*=\s*(\d+)\s*$', core, re.MULTILINE)
        expected = re.findall(r'^\s*const val EXPECTED_CORE_STORAGE_SCHEMA = (\d+)\s*$', physical, re.MULTILINE)
        self.assertEqual(len(current), 1, 'Core schema declaration must be unambiguous')
        self.assertEqual(expected, current, 'Physical upgrade test has a stale schema expectation')
        self.assertIn('assertEquals(EXPECTED_CORE_STORAGE_SCHEMA, it.getInt(0))', physical)


if __name__ == '__main__':
    unittest.main()
