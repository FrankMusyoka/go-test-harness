package testgen

import (
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Marshal serializes any OTLP request message to canonical OTLP/protobuf
// bytes. The output matches the bytes an OTel SDK would put on the wire
// when exporting via OTLP/gRPC or OTLP/HTTP+protobuf.
func Marshal(m proto.Message) ([]byte, error) { return proto.Marshal(m) }

// MarshalJSON serializes an OTLP request message to OTLP/JSON bytes
// (the format used by the OTLP/HTTP+JSON transport).
func MarshalJSON(m proto.Message) ([]byte, error) {
	return protojson.MarshalOptions{UseProtoNames: false, EmitUnpopulated: false}.Marshal(m)
}
