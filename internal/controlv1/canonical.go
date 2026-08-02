package controlv1

import (
	"encoding/json"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// CanonicalMutationPayload is the single Go implementation of the
// cross-language fingerprint contract documented by MutationRef. Maps are
// marshalled by encoding/json with lexical keys; protobuf source field names,
// enum symbols, scalar presence and list order remain stable across hosts.
// Go hosts and contract tests use this helper instead of maintaining a second
// fingerprint implementation beside the Core executor.
func CanonicalMutationPayload(message proto.Message) ([]byte, error) {
	return json.Marshal(canonicalTypedMutationMessage(message.ProtoReflect()))
}

func canonicalTypedMutationMessage(message protoreflect.Message) map[string]any {
	result := make(map[string]any)
	fields := message.Descriptor().Fields()
	for index := 0; index < fields.Len(); index++ {
		field := fields.Get(index)
		if field.IsList() {
			list := message.Get(field).List()
			if list.Len() == 0 {
				continue
			}
			values := make([]any, list.Len())
			for item := 0; item < list.Len(); item++ {
				values[item] = canonicalTypedMutationValue(field, list.Get(item))
			}
			result[string(field.Name())] = values
			continue
		}
		if !message.Has(field) {
			continue
		}
		result[string(field.Name())] = canonicalTypedMutationValue(field, message.Get(field))
	}
	return result
}

func canonicalTypedMutationValue(field protoreflect.FieldDescriptor, value protoreflect.Value) any {
	switch field.Kind() {
	case protoreflect.BoolKind:
		return value.Bool()
	case protoreflect.EnumKind:
		enumValue := field.Enum().Values().ByNumber(value.Enum())
		if enumValue == nil {
			return value.Enum()
		}
		return string(enumValue.Name())
	case protoreflect.Int32Kind,
		protoreflect.Sint32Kind,
		protoreflect.Sfixed32Kind,
		protoreflect.Int64Kind,
		protoreflect.Sint64Kind,
		protoreflect.Sfixed64Kind:
		return value.Int()
	case protoreflect.Uint32Kind,
		protoreflect.Fixed32Kind,
		protoreflect.Uint64Kind,
		protoreflect.Fixed64Kind:
		return value.Uint()
	case protoreflect.FloatKind, protoreflect.DoubleKind:
		return value.Float()
	case protoreflect.StringKind:
		return value.String()
	case protoreflect.BytesKind:
		return value.Bytes()
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return canonicalTypedMutationMessage(value.Message())
	default:
		return nil
	}
}

func containsUnknownFields(message protoreflect.Message) bool {
	if len(message.GetUnknown()) != 0 {
		return true
	}
	fields := message.Descriptor().Fields()
	for index := 0; index < fields.Len(); index++ {
		field := fields.Get(index)
		if field.Kind() != protoreflect.MessageKind && field.Kind() != protoreflect.GroupKind {
			continue
		}
		if field.IsMap() {
			valueDescriptor := field.MapValue()
			if valueDescriptor.Kind() != protoreflect.MessageKind &&
				valueDescriptor.Kind() != protoreflect.GroupKind {
				continue
			}
			containsUnknown := false
			message.Get(field).Map().Range(func(_ protoreflect.MapKey, value protoreflect.Value) bool {
				if containsUnknownFields(value.Message()) {
					containsUnknown = true
					return false
				}
				return true
			})
			if containsUnknown {
				return true
			}
			continue
		}
		if field.IsList() {
			list := message.Get(field).List()
			for item := 0; item < list.Len(); item++ {
				if containsUnknownFields(list.Get(item).Message()) {
					return true
				}
			}
			continue
		}
		if message.Has(field) && containsUnknownFields(message.Get(field).Message()) {
			return true
		}
	}
	return false
}
