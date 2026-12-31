package render

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWrap(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		width int
		want  []string
	}{
		{"fits", "short line", 20, []string{"short line"}},
		{"keeps spaces when it fits", "aa  bb  cc", 20, []string{"aa  bb  cc"}},
		{"keeps spaces when wrapping", "aa  bb  cc  dd  ee", 12,
			[]string{"aa  bb  cc", "dd  ee"}},
		{"words", "run make dev first, needs docker", 12,
			[]string{"run make dev", "first, needs", "docker"}},
		{"keeps blank lines", "a\n\nb\n", 10, []string{"a", "", "b"}},
		{"long word", "see https://example.com/a/very/long/path ok", 10,
			[]string{"see", "https://ex", "ample.com/", "a/very/lon", "g/path ok"}},
		{"indent", "    indented text here", 14,
			[]string{"    indented", "    text here"}},
		{"bullet", "- first item wraps here\n- second", 12,
			[]string{"- first item", "  wraps here", "- second"}},
		{"numbered", "10. start the db container", 14,
			[]string{"10. start the", "    db", "    container"}},
		{"tabs and CRLF", "a\tb\r\nc", 20, []string{"a    b", "c"}},
		{"wide runes", "日本語のテキスト", 6, []string{"日本語", "のテキ", "スト"}},
		{"zwj stays whole", "👩‍💻👩‍💻", 3, []string{"👩‍💻", "👩‍💻"}},
		{"emoji counts as two", "go 👩‍💻 now", 6, []string{"go 👩‍💻", "now"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Wrap(tt.text, tt.width)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Wrap(%q, %d)\n got %q\nwant %q", tt.text, tt.width, got, tt.want)
			}
			for _, l := range got {
				if Width(l) > tt.width {
					t.Errorf("line %q is wider than %d", l, tt.width)
				}
			}
		})
	}
}

func TestWrapLongWordIsLinear(t *testing.T) {
	start := time.Now()
	got := Wrap(strings.Repeat("b", 256<<10), 10)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("wrapping a 256 KiB word took %v", d)
	}
	if len(got) != 256<<10/10+1 || got[0] != "bbbbbbbbbb" || got[len(got)-1] != "bbbb" {
		t.Errorf("got %d lines, first %q, last %q", len(got), got[0], got[len(got)-1])
	}
}

func TestBox(t *testing.T) {
	got := Box([]Section{{Label: "~/src/api", Text: "run make dev first, needs docker"}}, Options{Width: 80})
	want := "" +
		"╭─ ~/src/api ──────────────────────╮\n" +
		"│ run make dev first, needs docker │\n" +
		"╰──────────────────────────────────╯\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestBoxWrapsToWidth(t *testing.T) {
	text := "run make dev first, it needs docker running and a .env copied from the template"
	got := Box([]Section{{Label: "~/src/api", Text: text}}, Options{Width: 30})
	want := "" +
		"╭─ ~/src/api ────────────────╮\n" +
		"│ run make dev first, it     │\n" +
		"│ needs docker running and a │\n" +
		"│ .env copied from the       │\n" +
		"│ template                   │\n" +
		"╰────────────────────────────╯\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	for _, l := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if w := Width(l); w > 30 {
			t.Errorf("line %q is %d columns, more than 30", l, w)
		}
	}
}

func TestBoxSections(t *testing.T) {
	got := Box([]Section{
		{Label: "~/src/api", Text: "one"},
		{Label: "~/src/api/.dirnote", Text: "two"},
	}, Options{Width: 80})
	want := "" +
		"╭─ ~/src/api ──────────╮\n" +
		"│ one                  │\n" +
		"├─ ~/src/api/.dirnote ─┤\n" +
		"│ two                  │\n" +
		"╰──────────────────────╯\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestBoxLongLabel(t *testing.T) {
	got := Box([]Section{{Label: "/a/very/long/path/to/some/project", Text: "x"}}, Options{Width: 20})
	want := "" +
		"╭─ …/some/project ─╮\n" +
		"│ x                │\n" +
		"╰──────────────────╯\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestBoxEmojiAligns(t *testing.T) {
	got := Box([]Section{{Label: "~/x", Text: "ship 👩‍💻 it"}}, Options{Width: 80})
	want := "" +
		"╭─ ~/x ──────╮\n" +
		"│ ship 👩‍💻 it │\n" +
		"╰────────────╯\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestBoxColor(t *testing.T) {
	got := Box([]Section{{Label: "~/x", Text: "note"}}, Options{Width: 80, Color: true})
	if !strings.Contains(got, "\x1b[2m~/x\x1b[22m") {
		t.Fatalf("label should be dimmed: %q", got)
	}
	plain := Box([]Section{{Label: "~/x", Text: "note"}}, Options{Width: 80})
	if strings.Contains(plain, "\x1b") {
		t.Fatalf("no escapes expected without Color: %q", plain)
	}
	// Escapes must not change the layout.
	strip := strings.NewReplacer(dimOn, "", dimOff, "")
	if strip.Replace(got) != plain {
		t.Fatalf("colored box differs from plain box:\n%s\n%s", got, plain)
	}
}

func TestPlain(t *testing.T) {
	got := Plain([]Section{{Label: "~/src/api", Text: "one\ntwo"}, {Label: "~/src", Text: "three"}})
	want := "~/src/api:\n  one\n  two\n~/src:\n  three\n"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWidth(t *testing.T) {
	for s, want := range map[string]int{
		"abc":     3,
		"日本":      4,
		"é":      1, // combining accent
		"👍":       2,
		"│ ─":     3,
		"✅":       2,
		"⚡":       2,
		"☕":       2,
		"⭐":       2,
		"🟢":       2,
		"✓":       1,
		"👍🏻":      2, // base emoji plus a skin tone
		"👩‍💻":     2, // ZWJ sequence, one cell pair
		"👨‍👩‍👧‍👦": 2,
		"🇺🇸":      2,
		"❤️":      2, // emoji presentation via variation selector
	} {
		if got := Width(s); got != want {
			t.Errorf("Width(%q) = %d, want %d", s, got, want)
		}
	}
}

func TestSanitize(t *testing.T) {
	tests := map[string]string{
		"plain text\n\twith tab":                 "plain text\n\twith tab",
		"\x1b[31mred\x1b[0m":                     "red",
		"title\x1b]0;pwned\x07 here":             "title here",
		"osc8 \x1b]8;;http://x\x1b\\link":        "osc8 link",
		"bell\a and backspace\b":                 "bell and backspace",
		"carriage\rreturn":                       "carriagereturn",
		"c1 \u009b31m csi":                       "c1 31m csi",
		"bidi ‮evil‬":                            "bidi evil",
		"emoji zwj 👩‍💻 stays":                    "emoji zwj 👩‍💻 stays",
		"bad utf8 \xff":                          "bad utf8 �",
		"trailing esc \x1b":                      "trailing esc ",
		"unterminated \x1b[12;34":                "unterminated ",
		"keypad \x1b= mode":                      "keypad  mode",
		"esc before utf8 \x1b\u00e9":             "esc before utf8 é",
		"esc before newline a\x1b\nb":            "esc before newline a\nb",
		"csi before newline a\x1b[\nb":           "csi before newline a\nb",
		"csi before tab a\x1b[\tb":               "csi before tab a\tb",
		"csi before utf8 \x1b[\u00e9x":           "csi before utf8 éx",
		"osc before newline a\x1b]0;x\nb":        "osc before newline a\nb",
		"dcs before newline a\x1bP\nb":           "dcs before newline a\nb",
		"dcs \x1bPq#0;2;0;0;0\x1b\\ after sixel": "dcs  after sixel",
		"line\u2028sep\u2029end":                 "line\nsep\nend",
	}
	for in, want := range tests {
		if got := Sanitize(in); got != want {
			t.Errorf("Sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSingleLine(t *testing.T) {
	got := SingleLine("proj\nevil\tname\r\u2028line\u2029sep")
	if got != "proj evil name  line sep" {
		t.Fatalf("SingleLine = %q", got)
	}
}

func TestBoxBreaksUnicodeLineSeparators(t *testing.T) {
	got := Box([]Section{{Label: "~/x\u2028y", Text: "one\u2028two\u2029three"}}, Options{Width: 80})
	want := Box([]Section{{Label: "~/x y", Text: "one\ntwo\nthree"}}, Options{Width: 80})
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if strings.ContainsAny(got, "\u2028\u2029") {
		t.Fatalf("separator leaked: %q", got)
	}
}

func TestBoxSanitizes(t *testing.T) {
	got := Box([]Section{{Label: "~/evil\x1b[2J\nrepo", Text: "\x1b]0;title\x07hi\x1b[5m"}}, Options{Width: 80})
	want := "" +
		"╭─ ~/evil repo ─╮\n" +
		"│ hi            │\n" +
		"╰───────────────╯\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}
