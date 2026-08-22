"""Regenerate the checked-in test font from a local Noto Sans CJK TTC.

Usage: python3 test/fonts/regenerate.py /path/to/NotoSansCJK-Regular.ttc
Requires fontTools. Normal Flutter tests do not run this script.
"""
from pathlib import Path
import sys

from fontTools import subset
from fontTools.ttLib import TTFont

directory = Path(__file__).resolve().parent
font = TTFont(sys.argv[1], fontNumber=2)  # Simplified Chinese face
options = subset.Options()
options.name_IDs = ["*"]
options.name_legacy = True
options.name_languages = ["*"]
options.recalc_timestamp = False
subsetter = subset.Subsetter(options=options)
subsetter.populate(unicodes=[int(value[2:], 16) for value in
                            (directory / "codepoints.txt").read_text().strip().split(",")])
subsetter.subset(font)
names = {1: "NetPilot Test Sans", 3: "NetPilot Test Sans Regular",
         4: "NetPilot Test Sans Regular", 6: "NetPilotTestSans-Regular",
         16: "NetPilot Test Sans", 17: "Regular"}
for record in font["name"].names:
    if record.nameID in names:
        record.string = names[record.nameID].encode(record.getEncoding())
if "CFF " in font:
    cff = font["CFF "].cff
    cff.topDictIndex[0].FamilyName = "NetPilot Test Sans"
    cff.topDictIndex[0].FullName = "NetPilot Test Sans Regular"
    cff.fontNames = ["NetPilotTestSans-Regular"]
font.save(directory / "NetPilotTestSans-Regular.otf")
