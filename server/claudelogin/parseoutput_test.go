package claudelogin

import "testing"

func TestParseTestOutput(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		out    string
		want   testResult
		wantOK bool
	}{
		{"success", `{"type":"result","is_error":false}`, testResult{ok: true}, true},
		{"empty", ``, testResult{}, false},
		{"cut off before the result", `{"type":"assistant","message":{}}` + "\n" + `{"type":"result","is_err`, testResult{}, false},
		{"not json", "claude: command failed\n", testResult{}, false},
		{"not json then success", "noise\n" + `{"type":"result","is_error":false}`, testResult{ok: true}, true},
		{"api_retry lines say nothing", `{"type":"system","subtype":"api_retry","error":"authentication_failed"}` + "\n" + `{"type":"result","is_error":false}`, testResult{ok: true}, true},
		{"401 on the result", `{"type":"result","is_error":true,"api_error_status":401}`, testResult{loginError: true, status: 401}, true},
		{"authentication_failed on the reply", `{"type":"assistant","error":"authentication_failed"}` + "\n" + `{"type":"result","is_error":true}`, testResult{loginError: true}, true},
		{"401 on the reply", `{"type":"assistant","error":"unknown","api_error_status":401}` + "\n" + `{"type":"result","is_error":true}`, testResult{loginError: true, status: 401}, true},
		{"refresh refused code on the result", `{"type":"result","is_error":true,"api_error":"oauth_refresh_store_refused"}`, testResult{loginError: true}, true},
		{"refresh refused camel code on the reply", `{"type":"assistant","error":"unknown","apiError":"oauth_refresh_store_refused"}` + "\n" + `{"type":"result","is_error":true}`, testResult{loginError: true}, true},
		// The tracker, as for its other callers, takes a reply as failed only by its
		// error name; the old parser also read a code or status from a nameless one.
		{"nameless reply with a status is ignored", `{"type":"assistant","api_error_status":401}` + "\n" + `{"type":"result","is_error":true}`, testResult{}, true},
		{"edge block is no login error", `{"type":"assistant","error":"authentication_failed","api_error":"network_edge_blocked"}` + "\n" + `{"type":"result","is_error":true,"api_error_status":403}`, testResult{status: 403}, true},
		{"other error", `{"type":"result","is_error":true,"api_error_status":500}`, testResult{status: 500}, true},
		{"error without detail", `{"type":"result","is_error":true}`, testResult{}, true},
		{"result status wins over the reply's", `{"type":"assistant","error":"x","api_error_status":500}` + "\n" + `{"type":"result","is_error":true,"api_error_status":401}`, testResult{loginError: true, status: 401}, true},
		{"object error is no name", `{"type":"assistant","error":{"x":1}}` + "\n" + `{"type":"result","is_error":true}`, testResult{}, true},
		{"later reply without error", `{"type":"assistant","error":"authentication_failed"}` + "\n" + `{"type":"assistant","message":{}}` + "\n" + `{"type":"result","is_error":true}`, testResult{}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := parseTestOutput([]byte(tc.out))
			if got != tc.want || ok != tc.wantOK {
				t.Fatalf("parseTestOutput = %+v, %v; want %+v, %v", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
