package bot

import (
	"encoding/json"
	"reflect"
	"strings"
	"sync"
)

type liveField struct {
	index int
	name  string
}

var liveFields sync.Map // reflect.Type -> []liveField

func fieldsOf(t reflect.Type) []liveField {
	if f, ok := liveFields.Load(t); ok {
		return f.([]liveField)
	}
	var out []liveField
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			out = append(out, liveField{i, name})
		}
	}
	liveFields.Store(t, out)
	return out
}

// decodeLive fills the policy's state straight from the engine's view.
func decodeLive(view map[string]any, s *state) {
	for _, key := range []string{"pending_action", "pending_spell", "adventure"} {
		if v := view[key]; v != nil { // small, and read through loose JSON types
			raw, _ := json.Marshal(map[string]any{key: v})
			_ = json.Unmarshal(raw, s)
		}
	}
	v := reflect.ValueOf(s).Elem()
	for _, f := range fieldsOf(v.Type()) {
		if f.name != "pending_action" && f.name != "pending_spell" && f.name != "adventure" {
			setLive(v.Field(f.index), view[f.name])
		}
	}
}

func setLive(dst reflect.Value, src any) {
	if src == nil {
		return
	}
	if m, ok := src.(map[string]any); ok {
		if dst.Kind() == reflect.Pointer {
			if m == nil {
				return
			}
			dst.Set(reflect.New(dst.Type().Elem()))
			dst = dst.Elem()
		}
		if dst.Kind() == reflect.Struct {
			for _, f := range fieldsOf(dst.Type()) {
				if x, ok := m[f.name]; ok && x != nil {
					setLive(dst.Field(f.index), x)
				}
			}
			return
		}
	}
	v := reflect.ValueOf(src)
	if v.Type().AssignableTo(dst.Type()) {
		dst.Set(v)
		return
	}
	switch dst.Kind() {
	case reflect.Int, reflect.Uint64, reflect.String, reflect.Bool:
		if v.CanConvert(dst.Type()) {
			dst.Set(v.Convert(dst.Type()))
			return
		}
	case reflect.Array, reflect.Slice:
		if v.Kind() == reflect.Slice || v.Kind() == reflect.Array {
			if dst.Kind() == reflect.Slice {
				if v.Kind() == reflect.Slice && v.IsNil() {
					return
				}
				dst.Set(reflect.MakeSlice(dst.Type(), v.Len(), v.Len()))
			}
			for i := range min(v.Len(), dst.Len()) {
				setLive(dst.Index(i), v.Index(i).Interface())
			}
			return
		}
	}
	raw, err := json.Marshal(src)
	if err == nil {
		_ = json.Unmarshal(raw, dst.Addr().Interface())
	}
}
