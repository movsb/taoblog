package scoped_css

import "testing"

func TestAddScope(t *testing.T) {
	testCases := []struct {
		scope  string
		before string
		after  string
	}{
		{
			scope:  `article`,
			before: `.a{color:red}.b,.c{color:blue}.d{color:green}`,
			after:  `article .a{color:red;}article .b,article .c{color:blue;}article .d{color:green;}`,
		},
		{
			scope:  `article`,
			before: `@media screen{.a,.b{color:red}@supports(display:grid){.c{display:grid}}.d{color:blue}}.e{color:black}`,
			after:  `@media screen{article .a,article .b{color:red;}@supports(display:grid){article .c{display:grid;}}article .d{color:blue;}}article .e{color:black;}`,
		},
		{
			scope:  `article`,
			before: `@font-face{font-family:test;src:url(test.woff2)}.a{font-family:test}@keyframes fade{from,50%{opacity:0}to{opacity:1}}.b{animation:fade 1s}`,
			after:  `@font-face{font-family:test;src:url(test.woff2);}article .a{font-family:test;}@keyframes fade{from,50%{opacity:0;}to{opacity:1;}}article .b{animation:fade 1s;}`,
		},
		{
			scope:  `article`,
			before: `@media screen{@-webkit-keyframes fade{0%,50%{opacity:0}100%{opacity:1}}.a{opacity:1}}`,
			after:  `@media screen{@-webkit-keyframes fade{0%,50%{opacity:0;}100%{opacity:1;}}article .a{opacity:1;}}`,
		},
		{
			scope:  `article`,
			before: `:is(.a,.b),[data-x="a,b"]:not(.c,.d){color:red}`,
			after:  `article :is(.a,.b),article [data-x="a,b"]:not(.c,.d){color:red;}`,
		},
		{
			scope:  `:is(article.post-2370 .entry .content, #preview-container)`,
			before: `#vrv1 path, #vrv1 rect {stroke:currentColor}`,
			after:  `:is(article.post-2370 .entry .content, #preview-container) #vrv1 path,:is(article.post-2370 .entry .content, #preview-container) #vrv1 rect{stroke:currentColor;}`,
		},
		{
			scope: `article`,
			before: `
table, tr td, .a, #b, :c, ::d {
	min-width: 100px;
}
`,
			after: `article table,article tr td,article .a,article #b,article :c,article ::d{min-width:100px;}`,
		},
		{
			scope: `article`,
			before: `
@keyframes blinker {
    0% { opacity: 1; }
}`,
			after: `@keyframes blinker{0%{opacity:1;}}`,
		},
	}
	for i, tc := range testCases {
		output, err := addScope(tc.before, tc.scope)
		if err != nil {
			t.Errorf(`Error %d: %v`, i, err)
			continue
		}
		if output != tc.after {
			t.Errorf("Not Equal: %d:\n%s\n%s", i, output, tc.after)
		}
	}
}
