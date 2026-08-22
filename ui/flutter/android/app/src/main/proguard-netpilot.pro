# Protobuf Lite resolves the backing fields named in BUILD_MESSAGE_INFO by
# reflection. Keep their definitions and names in the minified control.v1 bridge.
-keepclassmembers class app.netpilot.contract.v1.** extends com.google.protobuf.GeneratedMessageLite {
    <fields>;
}
