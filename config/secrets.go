package config

import "reflect"

// SecretValues returns the non-empty value of every string field of cfg tagged
// secret:"true", for a caller that must keep them out of text it writes.
func SecretValues(cfg Config) []string {
	var out []string
	collectSecrets(reflect.ValueOf(cfg), &out)
	return out
}

func collectSecrets(v reflect.Value, out *[]string) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			collectSecrets(v.Elem(), out)
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			collectSecrets(v.Index(i), out)
		}
	case reflect.Map:
		for it := v.MapRange(); it.Next(); {
			collectSecrets(it.Value(), out)
		}
	case reflect.Struct:
		for f, field := range v.Fields() {
			if f.Tag.Get("secret") != "true" {
				collectSecrets(field, out)
			} else if field.Kind() == reflect.String && field.Len() > 0 {
				*out = append(*out, field.String())
			}
		}
	}
}
