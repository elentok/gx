package slidecontext

import (
	"reflect"
	"testing"
)

var third = Slide{Presentation: "gx:deck", Number: 3, ID: "s3", Title: "Kinds"}

const thirdBlock = `<gx-presentation-context>
The Person is looking at this slide.
Presentation: gx:deck
Slide number: 3
Slide id: s3
Slide title: Kinds
</gx-presentation-context>`

func TestAppend_Block(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		slide Slide
		want  string
	}{
		{"text and title", "add a point", third, "add a point\n\n" + thirdBlock},
		{"empty text", "", third, thirdBlock},
		{"no title", "", Slide{Presentation: "gx:deck", Number: 1, ID: "a"},
			"<gx-presentation-context>\nThe Person is looking at this slide.\nPresentation: gx:deck\nSlide number: 1\nSlide id: a\n</gx-presentation-context>"},
		{"multi-line title", "", Slide{Presentation: "gx:deck", Number: 1, ID: "a", Title: "Two\r\nlines\n"},
			"<gx-presentation-context>\nThe Person is looking at this slide.\nPresentation: gx:deck\nSlide number: 1\nSlide id: a\nSlide title: Two lines\n</gx-presentation-context>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Append(tt.text, tt.slide); got != tt.want {
				t.Errorf("Append = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestStrip(t *testing.T) {
	second := Slide{Presentation: "gx:deck", Number: 2, ID: "s2"}
	open := "<gx-presentation-context>\nThe Person"
	tests := []struct {
		name   string
		in     string
		text   string
		slides []Slide
	}{
		{"round trip", Append("add a point", third), "add a point", []Slide{third}},
		{"block alone", Append("", third), "", []Slide{third}},
		{"two blocks", Append("first", second) + "\n" + Append("then", third), "first\n\nthen", []Slide{second, third}},
		{"incomplete", "words\n\n" + open, "words\n\n" + open, nil},
		{"incomplete before complete", open + "\n\n" + thirdBlock, open, []Slide{third}},
		{"no block", "  plain\n\n\ntext ", "  plain\n\n\ntext ", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, slides := Strip(tt.in)
			if text != tt.text || !reflect.DeepEqual(slides, tt.slides) {
				t.Errorf("Strip = %q %+v, want %q %+v", text, slides, tt.text, tt.slides)
			}
		})
	}
}
