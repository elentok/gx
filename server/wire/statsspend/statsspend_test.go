package statsspend

import (
	"encoding/json"
	"testing"
	"time"
)

func windowKeys(t *testing.T, w Window) map[string]json.RawMessage {
	t.Helper()
	b, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

var oldFlatGatewayKeys = []string{
	"gateway_used", "gateway_limit", "gateway_symbol", "gateway_period", "sample_at",
	"no_gateway_reading", "span_start", "span_end", "gx_total", "gateway_early", "has_share", "share",
}

func TestWindowGatewayIsOneNestedHead(t *testing.T) {
	at := time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC)
	w := Window{Gateway: &GatewayHead{
		Symbol: "$", Period: "weekly", Used: 30, Limit: 100, SampleAt: at,
		NoReading: true, SpanStart: at, SpanEnd: at, Total: 15, Early: true, HasShare: true, Share: 50,
	}}
	m := windowKeys(t, w)
	var head map[string]json.RawMessage
	if err := json.Unmarshal(m["gateway"], &head); err != nil {
		t.Fatalf("gateway is not an object: %s", m["gateway"])
	}
	for _, k := range []string{"symbol", "period", "used", "limit", "sample_at", "no_reading", "span_start", "span_end", "total", "early", "has_share", "share"} {
		if _, ok := head[k]; !ok {
			t.Errorf("gateway head has no %q key: %s", k, m["gateway"])
		}
	}
	for _, k := range oldFlatGatewayKeys {
		if _, ok := m[k]; ok {
			t.Errorf("window still has the flat key %q", k)
		}
	}
}

func TestWindowWithoutGatewayHasNoGatewayKey(t *testing.T) {
	m := windowKeys(t, Window{})
	if _, ok := m["gateway"]; ok {
		t.Error("non-gateway window has a gateway key")
	}
	for _, k := range oldFlatGatewayKeys {
		if _, ok := m[k]; ok {
			t.Errorf("non-gateway window has the flat key %q", k)
		}
	}
}
