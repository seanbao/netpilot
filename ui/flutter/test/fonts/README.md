# Product test fonts

`NetPilotTestSans-Regular.otf` is a subset of the Simplified Chinese face
of Noto Sans CJK Regular. It contains real Latin and Chinese glyphs used by the
product strings, instead of Flutter's square Ahem glyphs. The font remains under
the SIL Open Font License in `OFL.txt`; original copyright/license metadata is
retained and the modified font has been renamed.

Source: Debian `fonts-noto-cjk`'s `NotoSansCJK-Regular.ttc`, SHA-256
`b76b0433203017ca80401b2ee0dd69350349871c4b19d504c34dbdd80541690a`.
Upstream: <https://github.com/notofonts/noto-cjk>.

`support/product_test_fonts.dart` loads this checked-in asset under Material's
`Roboto` test alias. This is a deterministic layout fixture, not a claim of exact
Android system-font pixels. Material icons come from the application's existing
Flutter asset bundle. No production font, pubspec asset, system path, or network
download is added to test execution.

`codepoints.txt` freezes the character set (ASCII, product string characters and
punctuation). If new localized text needs more glyphs, extend that list and run:

```sh
python3 test/fonts/regenerate.py /path/to/NotoSansCJK-Regular.ttc
```

The current file was generated with fontTools 4.62.1. Tests use the checked-in
font and do not require Python or fontTools. Run tests from `ui/flutter` as usual.
Product golden changes must still be visually inspected before acceptance;
font-loaded widget rendering is separate from physical-device validation.

The frozen character set also covers the current activity, verification, and
recovery UI strings. Extend it when adding copy so missing glyphs cannot masquerade
as whitespace in visual review.
