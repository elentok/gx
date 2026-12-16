package tsnames

import (
	"slices"
	"testing"
)

func TestNames_ReadsTitlesAndHelpers(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []string
	}{
		{"string and template titles", "describe('group', () => {\n  it(\"a b\", () => {})\n  test(`tpl`, () => {})\n})\n",
			[]string{"test group", "test a b", "test tpl"}},
		{"each table and modifiers", "test.each([[1]])('row', () => {})\nit.skip('skipped', () => {})\ntest.only('only', () => {})\n",
			[]string{"test row", "test skipped", "test only"}},
		{"title in a comment", "// it('commented', () => {})\n/* test('block', () => {}) */\n", nil},
		{"title in a string literal", "const s = \"it('quoted', () => {})\"\n", nil},
		{"regexp test call", "const ok = /x/.test('abc')\nre.test('abc')\n", nil},
		{"top-level helpers", "function a() {}\nclass B {}\nconst c = () => {}\nexport async function d() {}\n",
			[]string{"helper function a() {}", "helper class B {}", "helper const c = () => {}", "helper export async function d() {}"}},
		{"nested declaration", "describe('g', () => {\n  function inner() {}\n  const x = () => {}\n})\n",
			[]string{"test g"}},
		{"regexp literal with a quote", "const re = /[\"']/\nit('after', () => {})\n",
			[]string{"test after"}},
		{"template substitution", "it(`a ${b + `c`} d`, () => {})\nit('next', () => {})\n",
			[]string{"test a ${b + `c`} d", "test next"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Names(tc.src); !slices.Equal(got, tc.want) {
				t.Fatalf("Names() = %q, want %q", got, tc.want)
			}
		})
	}
}
