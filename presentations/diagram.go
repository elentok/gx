package presentations

import (
	_ "embed"
	"errors"
	"fmt"
	"time"

	"github.com/dop251/goja"
)

// peleScript is a copy of pele/dist/pele.global.js, of the version the web uses.
//
//go:embed pele.global.js
var peleScript string

const drawLimit = 30 * time.Second

// diagramChecker draws the diagrams of a presentation with script, which
// defines pele.render.
type diagramChecker struct {
	script string
	limit  time.Duration
}

// check refuses the first diagram Pele cannot draw. A diagram the checker itself
// fails on only gets a warning, so that a fault of gx never blocks a save.
func (d diagramChecker) check(p *Presentation) (warnings []string, err error) {
	drawer := drawer{diagramChecker: d}
	for where, c := range p.components() {
		if c.Type != "diagram" {
			continue
		}
		refusal, fault := drawer.draw(c.Source)
		if refusal != "" {
			return nil, fmt.Errorf("%s: the diagram cannot be drawn: %s", where, refusal)
		}
		if fault != nil {
			warnings = append(warnings, fmt.Sprintf("%s: the diagram was not checked: %v", where, fault))
		}
	}
	return warnings, nil
}

// drawer keeps the compiled script and its runtime from one diagram to the next.
type drawer struct {
	diagramChecker
	program *goja.Program
	vm      *goja.Runtime
}

// draw returns Pele's message for a diagram it cannot draw, or the fault of the
// checker. A runtime that was interrupted or panicked is not used again.
func (d *drawer) draw(source string) (refusal string, fault error) {
	if d.program == nil {
		program, err := goja.Compile("pele", d.script, false)
		if err != nil {
			return "", err
		}
		d.program = program
	}
	vm, loaded := d.vm, d.vm != nil
	if !loaded {
		vm = goja.New()
	}
	d.vm = nil
	timer := time.AfterFunc(d.limit, func() { vm.Interrupt("too slow") })
	defer func() {
		if r := recover(); r != nil {
			refusal, fault = "", fmt.Errorf("panic: %v", r)
		} else if timer.Stop() {
			d.vm = vm
		}
		if _, ok := errors.AsType[*goja.InterruptedError](fault); ok {
			fault = fmt.Errorf("the draw took more than %s", d.limit)
		}
	}()

	if !loaded {
		// The bundle is built for a browser.
		for _, name := range []string{"window", "self"} {
			if err := vm.Set(name, vm.GlobalObject()); err != nil {
				return "", err
			}
		}
		if _, err := vm.RunProgram(d.program); err != nil {
			return "", err
		}
	}
	var render goja.Callable
	if pele, ok := vm.Get("pele").(*goja.Object); ok {
		render, _ = goja.AssertFunction(pele.Get("render"))
	}
	if render == nil {
		return "", errors.New("the script has no pele.render")
	}
	// The options of the web view, webui/src/files/renderMermaid.ts.
	options := map[string]any{"responsive": false, "autoDirection": false}
	_, err := render(goja.Undefined(), vm.ToValue(source), vm.ToValue(options))
	if thrown, ok := errors.AsType[*goja.Exception](err); ok {
		if e, ok := thrown.Value().(*goja.Object); ok && property(e, "name") == "PeleError" {
			return property(e, "message"), nil
		}
	}
	return "", err
}

func property(o *goja.Object, name string) string {
	if v := o.Get(name); v != nil {
		return v.String()
	}
	return ""
}
