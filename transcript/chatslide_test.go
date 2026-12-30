package transcript

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/elentok/gx/transcript/slidecontext"
)

func TestReadChat_TakesSlideBlocksOutOfAPersonMessage(t *testing.T) {
	second := slidecontext.Slide{Presentation: "gx:deck", Number: 2, ID: "s2"}
	third := slidecontext.Slide{Presentation: "gx:deck", Number: 3, ID: "s3", Title: "Kinds"}
	line := func(typ, text string) string {
		quoted, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		return `{"type":"` + typ + `","uuid":"u","message":{"content":[{"type":"text","text":` + string(quoted) + `}]}}`
	}
	two := slidecontext.Append("first", second) + "\n\n" + slidecontext.Append("then", third)
	quote := "You sent:\n" + slidecontext.Append("", third)
	imagesOnly := imageUserLine("p", `<gx-presentation-context>\nSlide number: 2\n</gx-presentation-context>`, 1)

	msgs := readLines(t, "",
		line("user", two),
		imagesOnly,
		line("assistant", quote),
		line("user", "<command-name>/gx-x</command-name>\n<command-args>"+slidecontext.Append("go", third)+"</command-args>"),
		line("user", "<pasted_content>\n"+slidecontext.Append("long", third)+"\n</pasted_content>"),
	)

	type got struct {
		Kind, Text string
		Slides     []slidecontext.Slide
	}
	var gots []got
	for _, m := range msgs {
		gots = append(gots, got{m.Kind, m.Text, m.Slides})
	}
	want := []got{
		{ChatKindPrompt, "first\n\nthen", []slidecontext.Slide{second, third}},
		{ChatKindPrompt, "", []slidecontext.Slide{{Number: 2}}},
		{ChatKindText, quote, nil},
		{ChatKindCommand, "/gx-x go", []slidecontext.Slide{third}},
		{ChatKindPrompt, "long", []slidecontext.Slide{third}},
	}
	if !reflect.DeepEqual(gots, want) {
		t.Errorf("messages = %+v\nwant %+v", gots, want)
	}
}
