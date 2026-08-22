from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
VERIFIER = ROOT / "scripts/assert_android_service_start_queue.py"
PACKAGE_NAME = "app.netpilot.android"
SERVICE_COMPONENT = f"{PACKAGE_NAME}/.NetpilotVpnService"
FULL_SERVICE_COMPONENT = (
    f"{PACKAGE_NAME}/{PACKAGE_NAME}.NetpilotVpnService"
)
DISPATCH_ACTION = (
    f"{PACKAGE_NAME}.action.DISPATCH_DURABLE_NATIVE_EFFECT"
)
RECOVERY_ACTION = (
    f"{PACKAGE_NAME}.action.RECOVER_DURABLE_NATIVE_AUTHORITY"
)


def delivered_start(
    index: int,
    start_id: int,
    *,
    dxc: int = 1,
    action: str = DISPATCH_ACTION,
    component: str = SERVICE_COMPONENT,
) -> str:
    return "\n".join(
        (
            f"    #{index} id={start_id} dur=-1s dxc={dxc}",
            "      intent=Intent { "
            f"act={action} xflg=0x4 cmp={component} "
            "(has extras) mCallingUid=10440 }",
        )
    )


def service_block(
    *,
    component: str = SERVICE_COMPONENT,
    start_command_result: str | int = 1,
    starts: tuple[str, ...] = (),
    include_delivered_header: bool = False,
) -> str:
    lines = [
        f"  * ServiceRecord{{abc123 u0 {component} c:{PACKAGE_NAME}}}",
        f"    intent={{cmp={component}}}",
        f"    packageName={PACKAGE_NAME}",
        "    startRequested=true delayedStop=false stopIfKilled=true "
        "callStart=true lastStartId=9",
        f" startCommandResult={start_command_result}",
    ]
    if include_delivered_header or starts:
        lines.append("    Delivered Starts:")
        lines.extend(starts)
    lines.extend(
        (
            "    Bindings:",
            "    * IntentBindRecord{123 CREATE}:",
            f"      intent={{cmp={component}}}",
        )
    )
    return "\n".join(lines)


def snapshot(
    *,
    component: str = SERVICE_COMPONENT,
    start_command_result: str | int = 1,
    starts: tuple[str, ...] = (),
    include_delivered_header: bool = False,
    duplicate_target: bool = False,
) -> str:
    unrelated = "\n".join(
        (
            "  * ServiceRecord{work123 u0 "
            f"{PACKAGE_NAME}/androidx.work.impl.background.systemjob.SystemJobService "
            "c:android}",
            f"    packageName={PACKAGE_NAME}",
            "    startCommandResult=2",
        )
    )
    target = service_block(
        component=component,
        start_command_result=start_command_result,
        starts=starts,
        include_delivered_header=include_delivered_header,
    )
    blocks = [
        "ACTIVITY MANAGER SERVICES (dumpsys activity services)",
        "  User 0 active services:",
        unrelated,
        target,
    ]
    if duplicate_target:
        blocks.append(target.replace("abc123", "def456", 1))
    blocks.append("  Connection bindings to services:")
    return "\n".join(blocks) + "\n"


class AndroidServiceStartQueueVerifierTest(unittest.TestCase):
    def run_verifier(
        self,
        body: str,
        *arguments: str,
    ) -> subprocess.CompletedProcess[str]:
        with tempfile.TemporaryDirectory() as temporary:
            source = Path(temporary) / "services.txt"
            source.write_text(body, encoding="utf-8")
            return subprocess.run(
                [
                    sys.executable,
                    str(VERIFIER),
                    "--input",
                    str(source),
                    *arguments,
                ],
                cwd=ROOT,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )

    def test_default_accepts_start_sticky_with_no_delivered_section(self) -> None:
        completed = self.run_verifier(snapshot())

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            "\n".join(
                (
                    "schema=netpilot.android-service-start-queue.v1",
                    "service_start_queue_contract=passed",
                    "service_start_queue_read_only=true",
                    f"service_start_queue_component={SERVICE_COMPONENT}",
                    "service_start_queue_policy=empty_sticky",
                    "service_start_queue_explicit_require_empty=false",
                    "service_start_queue_explicit_require_empty_not_sticky=false",
                    "service_start_queue_start_command_result=1",
                    "service_start_queue_start_mode=sticky",
                    "service_start_queue_delivered_start_count=0",
                    "service_start_queue_delivered_start_ids=none",
                    "service_start_queue_dxc_values=none",
                    "service_start_queue_action_kinds=none",
                    "service_start_queue_intent_actions=none",
                    "",
                )
            ),
            completed.stdout,
        )

    def test_explicit_empty_accepts_an_empty_delivered_section(self) -> None:
        completed = self.run_verifier(
            snapshot(include_delivered_header=True),
            "--require-empty",
        )

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertIn(
            "service_start_queue_explicit_require_empty=true",
            completed.stdout,
        )
        self.assertIn(
            "service_start_queue_delivered_start_count=0",
            completed.stdout,
        )

    def test_isolated_fallback_accepts_not_sticky_with_an_empty_queue(self) -> None:
        completed = self.run_verifier(
            snapshot(
                start_command_result=2,
                include_delivered_header=True,
            ),
            "--require-empty-not-sticky",
        )

        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertIn(
            "service_start_queue_policy=empty_not_sticky_isolated_fallback",
            completed.stdout,
        )
        self.assertIn(
            "service_start_queue_explicit_require_empty_not_sticky=true",
            completed.stdout,
        )
        self.assertIn(
            "service_start_queue_start_command_result=2",
            completed.stdout,
        )
        self.assertIn(
            "service_start_queue_start_mode=not_sticky",
            completed.stdout,
        )
        self.assertIn(
            "service_start_queue_delivered_start_count=0",
            completed.stdout,
        )

    def test_api29_infers_exact_modes_from_complete_legacy_service_state(self) -> None:
        explicit = " startCommandResult=1\n"
        base = snapshot().replace(explicit, "")
        sticky = base.replace("stopIfKilled=true", "stopIfKilled=false")
        sticky_result = self.run_verifier(
            sticky,
            "--api-level",
            "29",
            "--require-empty",
        )
        self.assertEqual(0, sticky_result.returncode, sticky_result.stderr)
        self.assertIn("service_start_queue_start_mode=sticky", sticky_result.stdout)

        not_sticky_result = self.run_verifier(
            base,
            "--api-level",
            "29",
            "--require-empty-not-sticky",
        )
        self.assertEqual(0, not_sticky_result.returncode, not_sticky_result.stderr)
        self.assertIn(
            "service_start_queue_start_mode=not_sticky",
            not_sticky_result.stdout,
        )

        for name, body in (
            ("newer-api", base),
            ("incomplete", base.replace(" callStart=true", "")),
        ):
            with self.subTest(name=name):
                arguments = ("--require-empty-not-sticky",)
                if name == "incomplete":
                    arguments = ("--api-level", "29", *arguments)
                rejected = self.run_verifier(body, *arguments)
                self.assertEqual(1, rejected.returncode)
                self.assertIn("service_start_queue_contract=failed", rejected.stderr)

    def test_isolated_fallback_rejects_sticky_or_a_delivered_start(self) -> None:
        for name, body in (
            ("sticky", snapshot(start_command_result=1)),
            (
                "delivered",
                snapshot(
                    start_command_result=2,
                    starts=(delivered_start(0, 1),),
                ),
            ),
        ):
            with self.subTest(name=name):
                completed = self.run_verifier(
                    body,
                    "--require-empty-not-sticky",
                )
                self.assertEqual(1, completed.returncode)
                self.assertIn(
                    "service_start_queue_contract=failed",
                    completed.stderr,
                )

    def test_legacy_mode_accepts_one_dispatch_or_recovery_start(self) -> None:
        for name, action in (
            ("dispatch", DISPATCH_ACTION),
            ("recovery", RECOVERY_ACTION),
        ):
            with self.subTest(name=name):
                completed = self.run_verifier(
                    snapshot(
                        start_command_result=3,
                        starts=(
                            delivered_start(
                                0,
                                17,
                                dxc=2,
                                action=action,
                                component=FULL_SERVICE_COMPONENT,
                            ),
                        ),
                    ),
                    "--require-one-redelivery",
                )

                self.assertEqual(0, completed.returncode, completed.stderr)
                self.assertIn(
                    "service_start_queue_policy=legacy_exactly_one_redelivery",
                    completed.stdout,
                )
                self.assertIn(
                    "service_start_queue_start_command_result=3",
                    completed.stdout,
                )
                self.assertIn(
                    "service_start_queue_start_mode=redeliver_intent",
                    completed.stdout,
                )
                self.assertIn(
                    "service_start_queue_delivered_start_ids=17",
                    completed.stdout,
                )
                self.assertIn(
                    "service_start_queue_dxc_values=2",
                    completed.stdout,
                )
                expected_kind = (
                    "durable_dispatch"
                    if action == DISPATCH_ACTION
                    else "durable_recovery"
                )
                self.assertIn(
                    f"service_start_queue_action_kinds={expected_kind}",
                    completed.stdout,
                )
                self.assertIn(
                    f"service_start_queue_start_0_intent_action={action}",
                    completed.stdout,
                )
                self.assertIn(
                    "service_start_queue_start_0_intent_component="
                    f"{SERVICE_COMPONENT}",
                    completed.stdout,
                )

    def test_default_rejects_any_delivered_start_and_non_sticky_result(self) -> None:
        cases = {
            "one_start": snapshot(
                starts=(delivered_start(0, 1),),
            ),
            "three_start_regression": snapshot(
                start_command_result=3,
                starts=(
                    delivered_start(0, 1, dxc=2),
                    delivered_start(1, 2, dxc=2),
                    delivered_start(2, 3),
                ),
            ),
            "redeliver_result_empty": snapshot(start_command_result=3),
        }
        for name, body in cases.items():
            with self.subTest(name=name):
                completed = self.run_verifier(body)
                self.assertEqual(1, completed.returncode)
                self.assertIn(
                    "service_start_queue_contract=failed",
                    completed.stderr,
                )

        self.assertIn(
            "empty Delivered Starts queue",
            self.run_verifier(cases["one_start"]).stderr,
        )
        self.assertIn(
            "startCommandResult=1",
            self.run_verifier(cases["redeliver_result_empty"]).stderr,
        )

    def test_legacy_mode_rejects_wrong_cardinality_or_return_mode(self) -> None:
        cases = {
            "empty": snapshot(start_command_result=3),
            "two": snapshot(
                start_command_result=3,
                starts=(
                    delivered_start(0, 1),
                    delivered_start(1, 2),
                ),
            ),
            "not_redeliver": snapshot(
                start_command_result=1,
                starts=(delivered_start(0, 1),),
            ),
        }
        for name, body in cases.items():
            with self.subTest(name=name):
                completed = self.run_verifier(
                    body,
                    "--require-one-redelivery",
                )
                self.assertEqual(1, completed.returncode)
                self.assertIn(
                    "service_start_queue_contract=failed",
                    completed.stderr,
                )

    def test_rejects_duplicate_ids_before_queue_policy(self) -> None:
        completed = self.run_verifier(
            snapshot(
                start_command_result=3,
                starts=(
                    delivered_start(0, 7),
                    delivered_start(1, 7),
                ),
            ),
            "--require-one-redelivery",
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("duplicate IDs", completed.stderr)

    def test_rejects_wrong_service_or_intent_component(self) -> None:
        wrong_service = self.run_verifier(
            snapshot(component=f"{PACKAGE_NAME}/.OtherService")
        )
        wrong_intent = self.run_verifier(
            snapshot(
                start_command_result=3,
                starts=(
                    delivered_start(
                        0,
                        1,
                        component=f"{PACKAGE_NAME}/.OtherService",
                    ),
                ),
            ),
            "--require-one-redelivery",
        )
        duplicate_service = self.run_verifier(snapshot(duplicate_target=True))

        self.assertEqual(1, wrong_service.returncode)
        self.assertIn("expected exactly one", wrong_service.stderr)
        self.assertEqual(1, wrong_intent.returncode)
        self.assertIn("wrong component", wrong_intent.stderr)
        self.assertEqual(1, duplicate_service.returncode)
        self.assertIn("found 2", duplicate_service.stderr)

    def test_rejects_non_durable_action(self) -> None:
        completed = self.run_verifier(
            snapshot(
                start_command_result=3,
                starts=(
                    delivered_start(
                        0,
                        1,
                        action=f"{PACKAGE_NAME}.action.NOT_DURABLE",
                    ),
                ),
            ),
            "--require-one-redelivery",
        )

        self.assertEqual(1, completed.returncode)
        self.assertIn("non-durable action", completed.stderr)

    def test_rejects_unparseable_required_fields(self) -> None:
        valid_entry = delivered_start(0, 1)
        cases = {
            "start_result": snapshot(start_command_result="invalid"),
            "unknown_start_result": snapshot(start_command_result=9),
            "start_id": snapshot(
                start_command_result=3,
                starts=(valid_entry.replace("id=1", "id=invalid"),),
            ),
            "dxc": snapshot(
                start_command_result=3,
                starts=(valid_entry.replace("dxc=1", "dxc=invalid"),),
            ),
            "intent": snapshot(
                start_command_result=3,
                starts=(valid_entry.splitlines()[0],),
            ),
            "action": snapshot(
                start_command_result=3,
                starts=(valid_entry.replace(f"act={DISPATCH_ACTION} ", ""),),
            ),
            "component": snapshot(
                start_command_result=3,
                starts=(valid_entry.replace(f"cmp={SERVICE_COMPONENT} ", ""),),
            ),
        }
        for name, body in cases.items():
            with self.subTest(name=name):
                completed = self.run_verifier(
                    body,
                    "--require-one-redelivery",
                )
                self.assertEqual(1, completed.returncode)
                self.assertIn(
                    "service_start_queue_contract=failed",
                    completed.stderr,
                )

    def test_rejects_duplicate_or_malformed_sections_and_indexes(self) -> None:
        duplicate_section = snapshot(include_delivered_header=True).replace(
            "    Delivered Starts:\n    Bindings:",
            "    Delivered Starts:\n    Delivered Starts:\n    Bindings:",
        )
        malformed_section = snapshot().replace(
            "    Bindings:",
            "    Delivered Start:\n    Bindings:",
            1,
        )
        nonzero_first_index = snapshot(
            start_command_result=3,
            starts=(delivered_start(1, 7),),
        )
        for name, body in (
            ("duplicate_section", duplicate_section),
            ("malformed_section", malformed_section),
            ("nonzero_first_index", nonzero_first_index),
        ):
            with self.subTest(name=name):
                completed = self.run_verifier(
                    body,
                    "--require-one-redelivery",
                )
                self.assertEqual(1, completed.returncode)
                self.assertIn(
                    "service_start_queue_contract=failed",
                    completed.stderr,
                )

    def test_policy_flags_are_mutually_exclusive(self) -> None:
        for arguments in (
            ("--require-empty", "--require-one-redelivery"),
            ("--require-empty", "--require-empty-not-sticky"),
            ("--require-empty-not-sticky", "--require-one-redelivery"),
        ):
            with self.subTest(arguments=arguments):
                completed = self.run_verifier(snapshot(), *arguments)

                self.assertEqual(2, completed.returncode)
                self.assertIn("not allowed with argument", completed.stderr)


if __name__ == "__main__":
    unittest.main()
