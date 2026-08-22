/// Go encoding/json string encoding, shared by immutable mutation identities.
String goControlV1JsonString(String value) {
  final encoded = StringBuffer('"');
  var index = 0;
  while (index < value.length) {
    final code = value.codeUnitAt(index);
    switch (code) {
      case 0x22:
        encoded.write(r'\"');
      case 0x5c:
        encoded.write(r'\\');
      case 0x08:
        encoded.write(r'\b');
      case 0x0c:
        encoded.write(r'\f');
      case 0x0a:
        encoded.write(r'\n');
      case 0x0d:
        encoded.write(r'\r');
      case 0x09:
        encoded.write(r'\t');
      case 0x3c:
        encoded.write(r'\u003c');
      case 0x3e:
        encoded.write(r'\u003e');
      case 0x26:
        encoded.write(r'\u0026');
      case 0x2028:
        encoded.write(r'\u2028');
      case 0x2029:
        encoded.write(r'\u2029');
      default:
        if (code < 0x20) {
          encoded.write('\\u00${code.toRadixString(16).padLeft(2, '0')}');
        } else if (code >= 0xd800 && code <= 0xdbff) {
          final low =
              index + 1 < value.length ? value.codeUnitAt(index + 1) : -1;
          if (low >= 0xdc00 && low <= 0xdfff) {
            encoded.writeCharCode(code);
            encoded.writeCharCode(low);
            index += 1;
          } else {
            encoded.writeCharCode(0xfffd);
          }
        } else if (code >= 0xdc00 && code <= 0xdfff) {
          encoded.writeCharCode(0xfffd);
        } else {
          encoded.writeCharCode(code);
        }
    }
    index += 1;
  }
  encoded.write('"');
  return encoded.toString();
}
