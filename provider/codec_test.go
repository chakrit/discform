package provider

import (
	"testing"

	"github.com/zclconf/go-cty/cty"
	ctyjson "github.com/zclconf/go-cty/cty/json"

	"github.com/chakrit/discform/tfplugin6"
)

func TestEncodeDecodeSimpleObject(t *testing.T) {
	ty := cty.Object(map[string]cty.Type{
		"name":    cty.String,
		"count":   cty.Number,
		"enabled": cty.Bool,
	})
	in := cty.ObjectVal(map[string]cty.Value{
		"name":    cty.StringVal("hello"),
		"count":   cty.NumberIntVal(42),
		"enabled": cty.True,
	})
	dv, err := Encode(in, ty)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if len(dv.Msgpack) == 0 {
		t.Fatal("expected msgpack bytes")
	}
	out, err := Decode(dv, ty)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !in.RawEquals(out) {
		t.Fatalf("roundtrip mismatch:\n in=%#v\nout=%#v", in, out)
	}
}

func TestEncodeDecodeNullAttrs(t *testing.T) {
	ty := cty.Object(map[string]cty.Type{
		"a": cty.String,
		"b": cty.String,
	})
	in := cty.ObjectVal(map[string]cty.Value{
		"a": cty.StringVal("x"),
		"b": cty.NullVal(cty.String),
	})
	dv, err := Encode(in, ty)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	out, err := Decode(dv, ty)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !in.RawEquals(out) {
		t.Fatalf("roundtrip mismatch")
	}
}

func TestEncodeDecodeUnknown(t *testing.T) {
	ty := cty.Object(map[string]cty.Type{
		"id":   cty.String,
		"name": cty.String,
	})
	in := cty.ObjectVal(map[string]cty.Value{
		"id":   cty.UnknownVal(cty.String),
		"name": cty.StringVal("foo"),
	})
	dv, err := Encode(in, ty)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	out, err := Decode(dv, ty)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !in.RawEquals(out) {
		t.Fatalf("unknown roundtrip mismatch:\n in=%#v\nout=%#v", in, out)
	}
}

func TestEncodeDecodeNested(t *testing.T) {
	inner := cty.Object(map[string]cty.Type{
		"k": cty.String,
	})
	ty := cty.Object(map[string]cty.Type{
		"id":    cty.String,
		"inner": inner,
	})
	in := cty.ObjectVal(map[string]cty.Value{
		"id": cty.StringVal("abc"),
		"inner": cty.ObjectVal(map[string]cty.Value{
			"k": cty.StringVal("v"),
		}),
	})
	dv, err := Encode(in, ty)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	out, err := Decode(dv, ty)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !in.RawEquals(out) {
		t.Fatalf("nested roundtrip mismatch")
	}
}

func TestDecodeEmpty(t *testing.T) {
	ty := cty.Object(map[string]cty.Type{"a": cty.String})

	v, err := Decode(nil, ty)
	if err != nil {
		t.Fatalf("nil dv: %v", err)
	}
	if v != cty.NilVal {
		t.Fatalf("expected NilVal for nil dv, got %#v", v)
	}

	v, err = Decode(&tfplugin6.DynamicValue{}, ty)
	if err != nil {
		t.Fatalf("empty dv: %v", err)
	}
	if v != cty.NilVal {
		t.Fatalf("expected NilVal for empty dv, got %#v", v)
	}
}

func TestDecodeJSONFallback(t *testing.T) {
	ty := cty.Object(map[string]cty.Type{
		"name": cty.String,
		"n":    cty.Number,
	})
	in := cty.ObjectVal(map[string]cty.Value{
		"name": cty.StringVal("json"),
		"n":    cty.NumberIntVal(7),
	})
	js, err := ctyjson.Marshal(in, ty)
	if err != nil {
		t.Fatalf("json marshal: %v", err)
	}
	dv := &tfplugin6.DynamicValue{Json: js}
	out, err := Decode(dv, ty)
	if err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if !in.RawEquals(out) {
		t.Fatalf("json fallback mismatch:\n in=%#v\nout=%#v", in, out)
	}
}

func TestDecodeTypeMismatch(t *testing.T) {
	dv, err := Encode(cty.StringVal("not-a-number"), cty.String)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	if _, err := Decode(dv, cty.Number); err == nil {
		t.Fatal("expected error decoding string payload as number")
	}
}
