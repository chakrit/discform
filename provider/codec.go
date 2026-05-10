package provider

import (
	"fmt"

	"github.com/zclconf/go-cty/cty"
	ctyjson "github.com/zclconf/go-cty/cty/json"
	"github.com/zclconf/go-cty/cty/msgpack"

	"github.com/chakrit/discform/tfplugin6"
)

func Encode(val cty.Value, ty cty.Type) (*tfplugin6.DynamicValue, error) {
	buf, err := msgpack.Marshal(val, ty)
	if err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}
	return &tfplugin6.DynamicValue{Msgpack: buf}, nil
}

func Decode(dv *tfplugin6.DynamicValue, ty cty.Type) (cty.Value, error) {
	if dv == nil || (len(dv.Msgpack) == 0 && len(dv.Json) == 0) {
		return cty.NilVal, nil
	}
	if len(dv.Msgpack) > 0 {
		v, err := msgpack.Unmarshal(dv.Msgpack, ty)
		if err != nil {
			return cty.NilVal, fmt.Errorf("decode msgpack: %w", err)
		}
		return v, nil
	}
	v, err := ctyjson.Unmarshal(dv.Json, ty)
	if err != nil {
		return cty.NilVal, fmt.Errorf("decode json: %w", err)
	}
	return v, nil
}
