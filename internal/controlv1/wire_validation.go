package controlv1

import (
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// hasConflictingOneofWire rejects an ambiguity that proto.Unmarshal cannot
// preserve for later validation: when a sender places more than one member of
// the same oneof on the wire, the protobuf merge rules silently retain only
// the last member. Control commands must instead have one unambiguous shape so
// validation happens before any operation can reach the service layer.
func hasConflictingOneofWire(input []byte, descriptor protoreflect.MessageDescriptor) bool {
	seen := make(map[protoreflect.FullName]protoreflect.FieldNumber)
	for len(input) > 0 {
		number, wireType, tagBytes := protowire.ConsumeTag(input)
		if tagBytes < 0 {
			return false
		}
		fieldInput := input[tagBytes:]
		valueBytes := protowire.ConsumeFieldValue(number, wireType, fieldInput)
		if valueBytes < 0 {
			return false
		}

		field := descriptor.Fields().ByNumber(number)
		if field != nil {
			if oneof := field.ContainingOneof(); oneof != nil && !oneof.IsSynthetic() {
				if _, duplicate := seen[oneof.FullName()]; duplicate {
					return true
				}
				seen[oneof.FullName()] = number
			}
			if (field.Kind() == protoreflect.MessageKind || field.Kind() == protoreflect.GroupKind) &&
				wireType == protowire.BytesType {
				nested, nestedBytes := protowire.ConsumeBytes(fieldInput)
				if nestedBytes >= 0 && hasConflictingOneofWire(nested, field.Message()) {
					return true
				}
			}
		}
		input = fieldInput[valueBytes:]
	}
	return false
}
