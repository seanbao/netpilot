import 'package:flutter/material.dart';
import 'package:netpilot/home/home_controller.dart';

/// Matches the production HomeScreen's controller lifetime in route tests.
class TestControllerOwner extends StatefulWidget {
  const TestControllerOwner({super.key, this.controller, required this.child});
  final HomeController? controller;
  final Widget child;

  @override
  State<TestControllerOwner> createState() => _TestControllerOwnerState();
}

class _TestControllerOwnerState extends State<TestControllerOwner> {
  @override
  void dispose() {
    widget.controller?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => widget.child;
}
