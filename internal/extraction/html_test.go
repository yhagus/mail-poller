package extraction_test

import (
	"strconv"
	"testing"

	"github.com/yhagus/mail-poller/internal/extraction"
)

func TestTextOfHTML(t *testing.T) {
	t.Parallel()
	for html, want := range map[string]string{
		"":                                 "",
		"just  text\n here ":               "just text here",
		"<b>48</b><i>29</i>13":             "482913",
		"<b>your</b> <i>code</i>":          "your code",
		"<P>one</P>\n <P>two</P>three":     "one\n\ntwo\n\nthree",
		"<div><div>one</div></div><hr>two": "one\n\ntwo",
		"one<br>two<br><br>three<br/>":     "one\ntwo\n\nthree",
		"<ul><li>one<li>two</ul>":          "one\n\ntwo",
		"<table><tr><th>a</th> <th>b</th></tr>\n<tr><td>c<td>d</table>": "a\tb\n\nc\td",
		"a&amp;b &lt;c&gt; &eacute;&nbsp;&nbsp;d":                       "a&b <c> é d",
		"4&#8203;8&zwnj;2&shy;9":                                        "4829",
		"a<!-- b --><style>c</style><script>'<b>d</b>'</script><template>e</template><noscript>f</noscript>g": "ag",
		"<head><title>a</title><meta name=b></head><body>c":                                                   "c",

		`a<div style="color:red; DISPLAY : None !important">b<div>c</div>d</div>e`: "ae",
		`<span hidden>a</span>b<span style="visibility:hidden">c</span>`:           "b",
		`<br hidden>a<img style="display:none">b`:                                  "ab",
		`<p style="display:none;display:block">a</p>`:                              "a",
		`<p style="font-size:0"><span style="font-size:14px">a</span></p>`:         "a",
		"<div hidden>a": "",

		"a < b <3 </> c <": "a < b <3 c <",
		"a<b":              "a", // Cut off inside a tag.
	} {
		if got := (extraction.Message{HTML: &html}).TextFromHTML(); got == nil || *got != want {
			t.Errorf("text of %q = %s, want %q", html, quoted(got), want)
		}
	}
}

func quoted(text *string) string {
	if text == nil {
		return "nil"
	}
	return strconv.Quote(*text)
}
