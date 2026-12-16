package mockcapture

import (
	"reflect"
	"testing"
)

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
