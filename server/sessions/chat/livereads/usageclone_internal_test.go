package livereads

import (
	"reflect"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/costwire"
)

func TestSessionUsageCloneSharesNothing(t *testing.T) {
	t.Run("every field set", func(t *testing.T) {
		usage := &wire.SessionUsage{}
		fill(t, reflect.ValueOf(usage).Elem(), "SessionUsage")
		clone := cloneUsage(usage)
		if !reflect.DeepEqual(usage, clone) {
			t.Fatalf("clone differs: %+v, want %+v", clone, usage)
		}
		assertNoSharedMemory(t, reflect.ValueOf(usage), reflect.ValueOf(clone), "SessionUsage")
	})

	// Nil means unreported, so a clone must not turn it into a zero.
	for name, usage := range map[string]*wire.SessionUsage{
		"nil pointers":      {},
		"nil cost pointers": {Cost: &costwire.Breakdown{}},
	} {
		t.Run(name, func(t *testing.T) {
			if clone := cloneUsage(usage); !reflect.DeepEqual(usage, clone) {
				t.Fatalf("clone differs: %+v cost %+v, want %+v cost %+v", clone, clone.Cost, usage, usage.Cost)
			}
		})
	}
}

// fill sets v and everything under it to non-zero values.
func fill(t *testing.T, v reflect.Value, path string) {
	t.Helper()
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(1)
	case reflect.String:
		v.SetString("x")
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(t, v.Elem(), path)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(t, v.Index(0), path+"[0]")
	case reflect.Array:
		for i := range v.Len() {
			fill(t, v.Index(i), path+"[i]")
		}
	case reflect.Map:
		key, value := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fill(t, key, path+" key")
		fill(t, value, path+" value")
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(key, value)
	case reflect.Struct:
		for i := range v.NumField() {
			field := v.Type().Field(i)
			if !field.IsExported() {
				t.Fatalf("%s.%s is unexported: the test cannot fill it", path, field.Name)
			}
			fill(t, v.Field(i), path+"."+field.Name)
		}
	default:
		t.Fatalf("%s has kind %s: the test cannot fill or compare it", path, v.Kind())
	}
}

// assertNoSharedMemory walks two equal values and fails on any pointer, slice
// backing array or map that both hold.
func assertNoSharedMemory(t *testing.T, a, b reflect.Value, path string) {
	t.Helper()
	switch a.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map:
		if !a.IsNil() && a.Pointer() == b.Pointer() {
			t.Errorf("%s is shared with the clone", path)
			return
		}
	}
	switch a.Kind() {
	case reflect.Pointer:
		if !a.IsNil() {
			assertNoSharedMemory(t, a.Elem(), b.Elem(), path)
		}
	case reflect.Slice, reflect.Array:
		for i := range a.Len() {
			assertNoSharedMemory(t, a.Index(i), b.Index(i), path+"[i]")
		}
	case reflect.Map:
		for _, key := range a.MapKeys() {
			assertNoSharedMemory(t, a.MapIndex(key), b.MapIndex(key), path+"[key]")
		}
	case reflect.Struct:
		for i := range a.NumField() {
			assertNoSharedMemory(t, a.Field(i), b.Field(i), path+"."+a.Type().Field(i).Name)
		}
	}
}
