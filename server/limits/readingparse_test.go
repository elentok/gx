package limits

import (
	"reflect"
	"testing"

	"github.com/elentok/gx/server/wire"
)

type readingCase struct {
	name  string
	input string
	want  wire.LimitsReport
	fails bool
}

func runReadingCases(t *testing.T, parse func([]byte) (wire.LimitsReport, error), cases []readingCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parse([]byte(c.input))
			if (err != nil) != c.fails {
				t.Fatalf("err = %v, want failure %v", err, c.fails)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("report = %+v / %+v, want %+v / %+v", got.FiveHour, got.SevenDay, c.want.FiveHour, c.want.SevenDay)
			}
		})
	}
}

func readingWindow(percent float64, resetsAt int64) *wire.LimitWindow {
	return &wire.LimitWindow{UsedPercentage: percent, ResetsAt: resetsAt}
}

func TestParseClaudeUsage(t *testing.T) {
	const (
		session = `{"kind":"session","group":"session","percent":41,"resets_at":"2026-12-01T20:20:00.301312+00:00","severity":"normal","is_active":true}`
		weekly  = `{"kind":"weekly_all","group":"weekly","percent":5,"resets_at":"2026-12-05T12:00:00.301357+00:00"}`
	)
	assistant := func(usageReport string) string {
		return `{"type":"assistant","message":{},"usage_report":` + usageReport + "}\n"
	}
	limits := func(limits string) string {
		return assistant(`{"session":{},"rate_limits":{"limits":` + limits + `,"extra_usage":null}}`)
	}
	rows := func(rows string) string { return limits("[" + rows + "]") }
	five := readingWindow(41, 1796156400)
	seven := readingWindow(5, 1796472000)
	both := wire.LimitsReport{FiveHour: five, SevenDay: seven}

	runReadingCases(t, parseClaudeUsage, []readingCase{
		{name: "session and weekly_all give both windows", input: rows(session + "," + weekly), want: both},
		{
			name: "other lines are ignored",
			input: `{"type":"system","subtype":"init"}` + "\n" + rows(session+","+weekly) +
				`{"type":"result","result":"ok"}` + "\n",
			want: both,
		},
		{name: "a line that is not JSON is skipped", input: "warning: nope\n\n" + rows(session+","+weekly), want: both},
		{name: "empty limits is a success with no window", input: rows("")},
		{name: "weekly only", input: rows(weekly), want: wire.LimitsReport{SevenDay: seven}},
		{
			name:  "weekly survives a blank session reset time",
			input: rows(`{"kind":"session","percent":0,"resets_at":""},` + weekly),
			want:  wire.LimitsReport{SevenDay: seven},
		},
		{
			name:  "session survives an invalid weekly percentage",
			input: rows(session + `,{"kind":"weekly_all","percent":101,"resets_at":"2026-12-05T12:00:00+00:00"}`),
			want:  wire.LimitsReport{FiveHour: five},
		},
		{
			name:  "two invalid windows fail the reading",
			input: rows(`{"kind":"session","percent":0,"resets_at":""},{"kind":"weekly_all","percent":5,"resets_at":""}`),
			fails: true,
		},
		{
			name: "scoped rows, unknown kinds and extra usage change nothing",
			input: assistant(`{"session":"odd","rate_limits":{"limits":[` + session +
				`,{"kind":"weekly_scoped","percent":0,"scope":{"model":{"display_name":"Fable"}}},{"kind":"monthly","percent":"lots","resets_at":null},` +
				weekly + `],"extra_usage":{"is_enabled":true,"utilization":250}}}`),
			want: both,
		},
		{
			name:  "two rows of a known kind do not crash",
			input: rows(session + "," + session),
			want:  wire.LimitsReport{FiveHour: five},
		},
		{name: "no usage_report", input: `{"type":"assistant","message":{}}` + "\n" + `{"type":"result"}`, fails: true},
		{name: "empty output", input: "", fails: true},
		{name: "null rate_limits", input: assistant(`{"rate_limits":null}`), fails: true},
		{name: "null limits", input: limits("null"), fails: true},
		{name: "usage_report is a string", input: assistant(`"nope"`), fails: true},
		{name: "limits is an object", input: limits("{}"), fails: true},
		{name: "string percent", input: rows(`{"kind":"session","percent":"41","resets_at":"2026-12-01T20:20:00+00:00"}`), fails: true},
		{name: "missing percent", input: rows(`{"kind":"session","resets_at":"2026-12-01T20:20:00+00:00"}`), fails: true},
		{name: "percent of 101", input: rows(`{"kind":"weekly_all","percent":101,"resets_at":"2026-12-01T20:20:00+00:00"}`), fails: true},
		{name: "null resets_at", input: rows(`{"kind":"session","percent":41,"resets_at":null}`), fails: true},
		{name: "resets_at that is not a time", input: rows(`{"kind":"session","percent":41,"resets_at":"10:20pm"}`), fails: true},
	})
}

func TestParseCodexRateLimits(t *testing.T) {
	const (
		fiveRaw  = `{"usedPercent":12,"windowDurationMins":300,"resetsAt":1796160000}`
		sevenRaw = `{"usedPercent":73,"windowDurationMins":10080,"resetsAt":1796460105}`
	)
	reply := func(primary, secondary string) string {
		return `{"id":2,"result":{"rateLimits":{"limitId":"codex","planType":"plus","primary":` + primary +
			`,"secondary":` + secondary + `},"rateLimitsByLimitId":{"codex":{}}}}`
	}
	five := readingWindow(12, 1796160000)
	seven := readingWindow(73, 1796460105)
	both := wire.LimitsReport{FiveHour: five, SevenDay: seven}

	runReadingCases(t, parseCodexRateLimits, []readingCase{
		{name: "5-hour primary, weekly secondary", input: reply(fiveRaw, sevenRaw), want: both},
		{name: "swapped", input: reply(sevenRaw, fiveRaw), want: both},
		{name: "weekly alone in primary", input: reply(sevenRaw, "null"), want: wire.LimitsReport{SevenDay: seven}},
		{name: "5-hour alone in secondary", input: reply("null", fiveRaw), want: wire.LimitsReport{FiveHour: five}},
		{name: "null duration is ignored", input: reply(`{"usedPercent":1,"windowDurationMins":null,"resetsAt":1}`, "null")},
		{name: "other durations are ignored", input: reply(`{"usedPercent":1,"windowDurationMins":2880,"resetsAt":1}`, `{"usedPercent":null,"windowDurationMins":600,"resetsAt":null}`)},
		{name: "both windows null", input: reply("null", "null")},
		{name: "logged out error", input: `{"id":2,"error":{"code":-32600,"message":"not logged in"}}`, fails: true},
		{name: "fetch failed error", input: `{"id":2,"error":{"code":-32603,"message":"fetch failed"}}`, fails: true},
		{name: "neither result nor error", input: `{"id":2}`, fails: true},
		{name: "null rateLimits", input: `{"id":2,"result":{"rateLimits":null}}`, fails: true},
		{name: "not JSON", input: "nope", fails: true},
		{name: "string usedPercent", input: reply(`{"usedPercent":"73","windowDurationMins":10080,"resetsAt":1796460105}`, "null"), fails: true},
		{name: "missing usedPercent", input: reply(`{"windowDurationMins":300,"resetsAt":1796460105}`, "null"), fails: true},
		{name: "percent of 101", input: reply(`{"usedPercent":101,"windowDurationMins":300,"resetsAt":1796460105}`, "null"), fails: true},
		{name: "null resetsAt", input: reply(`{"usedPercent":1,"windowDurationMins":300,"resetsAt":null}`, "null"), fails: true},
	})
}
