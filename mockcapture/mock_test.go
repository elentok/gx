package mockcapture

import (
	"reflect"
	"testing"
)

func TestParse_StoredOpenFields(t *testing.T) {
	src := `<section data-mock-state="a" data-mock-width="390" data-mock-height="844" data-mock-scenario="basic"` +
		` data-mock-page="#/x?a=1&amp;b=2" data-mock-clicks="[&#34;nav &gt; a&#34;]" data-mock-build-clicks="[]"` +
		` data-mock-size-reason="why" data-mock-highlight="true" data-mock-branch="main" data-mock-commit="abc"` +
		` data-mock-time="2026-01-02T03:04:05Z"><iframe srcdoc='<p>x</p>'></iframe></section>` +
		`<section data-mock-state="b" data-mock-width="390"><p>x</p></section>`
	states, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []State{
		{Name: "a", Width: 390, Height: 844, Saved: true, Document: "<p>x</p>",
			Scenario: "basic", Page: "#/x?a=1&b=2", Clicks: []string{"nav > a"}, BuildClicks: []string{},
			SizeReason: "why", Highlight: true, Branch: "main", Commit: "abc", Time: "2026-01-02T03:04:05Z"},
		{Name: "b", Width: 390, Height: defaultHeight, Index: 1},
	}
	if !reflect.DeepEqual(states, want) {
		t.Errorf("states = %+v, want %+v", states, want)
	}
}

func TestParse_Variants(t *testing.T) {
	section := func(state, attrs, doc string) string {
		return `<section data-mock-state="` + state + `" data-mock-width="390" data-mock-height="800"` + attrs +
			`><iframe srcdoc='` + doc + `'></iframe></section>`
	}
	src := []byte(section("a", "", "a full") + section("a", ` data-mock-left-out="x y" hidden`, "a xy") +
		section("b", "", "b full") + section("b", ` data-mock-left-out="x y" hidden`, "b xy") +
		section("b", ` data-mock-left-out="x" hidden`, "b x"))
	for _, tc := range []struct {
		name    string
		leftOut []string
		want    []string
		wantErr string
	}{
		{name: "full by default", want: []string{"a full", "b full"}},
		{name: "a set in any order", leftOut: []string{"y", "x", "y"}, want: []string{"a xy", "b xy"}},
		{name: "a set not saved for a state", leftOut: []string{"x"}, wantErr: `state "a" has no variant without x`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			states, err := ParseVariant(src, tc.leftOut)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var docs []string
			for _, s := range states {
				docs = append(docs, s.Document)
			}
			if !reflect.DeepEqual(docs, tc.want) {
				t.Errorf("documents = %q, want %q", docs, tc.want)
			}
		})
	}
}

func TestSplitSaved(t *testing.T) {
	tests := []struct {
		name     string
		src      string
		wantRest string
		wantDocs []string
		wantErr  bool
	}{
		{"single-quoted", `<section data-mock-state="a"> <iframe srcdoc='<p>x</p>'></iframe> </section>`,
			`<section data-mock-state="a"></section>`, []string{"<p>x</p>"}, false},
		{"double-quoted", `<section data-mock-state="a"><iframe srcdoc="&lt;p>x&lt;/p>"></iframe></section>`,
			`<section data-mock-state="a"></section>`, []string{"<p>x</p>"}, false},
		{"non-section element", `<b><div data-mock-state="a"><iframe srcdoc='<i>'></iframe></div></b>`,
			`<b><div data-mock-state="a"></div></b>`, []string{"<i>"}, false},
		{"hand-written state stays", `<section data-mock-state="a"><p>hi</p></section>`,
			`<section data-mock-state="a"><p>hi</p></section>`, nil, false},
		{"unclosed state", `<section data-mock-state="a"><iframe srcdoc='x'></iframe>`, "", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rest, docs, err := SplitSaved([]byte(tt.src))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, want error %v", err, tt.wantErr)
			}
			if rest != tt.wantRest || !reflect.DeepEqual(docs, tt.wantDocs) {
				t.Errorf("got %q %q, want %q %q", rest, docs, tt.wantRest, tt.wantDocs)
			}
		})
	}
}
