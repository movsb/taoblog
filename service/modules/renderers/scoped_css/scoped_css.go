package scoped_css

import (
	"io"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
	"golang.org/x/net/html"
)

func New(scope string) *ScopedCSS {
	return &ScopedCSS{
		scope: scope,
	}
}

type ScopedCSS struct {
	scope string
}

func (p *ScopedCSS) TransformHtml(doc *goquery.Document) error {
	var err error
	doc.Find(`style`).Each(func(i int, s *goquery.Selection) {
		if er := p.addScope(s); er != nil {
			err = er
		}
	})
	return err
}

func (p *ScopedCSS) addScope(s *goquery.Selection) error {
	if first := s.Nodes[0].FirstChild; first != nil && first.Type == html.TextNode {
		raw := first.Data
		scoped, err := addScope(raw, p.scope)
		if err != nil {
			return err
		}
		first.Data = scoped
	}
	return nil
}

// 可以参考：https://github.com/tdewolff/parse/blob/master/css/parse_test.go
func addScope(raw string, scope string) (string, error) {
	p := css.NewParser(parse.NewInputString(raw), false)
	output := ""
	var atRules []bool // Whether each enclosing at-rule is inside @keyframes.
	selectorDepth := 0
	for {
		grammar, _, data := p.Next()
		data = parse.Copy(data)
		if grammar == css.ErrorGrammar {
			if err := p.Err(); err != io.EOF {
				return ``, err
			}
			break
		}
		if grammar == css.BeginAtRuleGrammar {
			name := strings.ToLower(string(data))
			keyframes := name == "@keyframes" || strings.HasSuffix(name, "-keyframes")
			if len(atRules) > 0 {
				keyframes = keyframes || atRules[len(atRules)-1]
			}
			atRules = append(atRules, keyframes)
		} else if grammar == css.EndAtRuleGrammar && len(atRules) > 0 {
			atRules = atRules[:len(atRules)-1]
		}
		if grammar == css.AtRuleGrammar || grammar == css.BeginAtRuleGrammar || grammar == css.QualifiedRuleGrammar || grammar == css.BeginRulesetGrammar || grammar == css.DeclarationGrammar || grammar == css.CustomPropertyGrammar {
			if grammar == css.DeclarationGrammar || grammar == css.CustomPropertyGrammar {
				data = append(data, ":"...)
			}
			if grammar == css.QualifiedRuleGrammar || grammar == css.BeginRulesetGrammar {
				keyframes := len(atRules) > 0 && atRules[len(atRules)-1]
				// Each top-level selector needs a prefix, regardless of the
				// preceding rule. Commas inside functions such as :is() are
				// also reported as QualifiedRuleGrammar by this parser.
				if !keyframes && selectorDepth == 0 {
					data = append(data, scope...)
					data = append(data, ' ')
				}
				for _, value := range p.Values() {
					switch value.TokenType {
					case css.FunctionToken, css.LeftParenthesisToken, css.LeftBracketToken:
						selectorDepth++
					case css.RightParenthesisToken, css.RightBracketToken:
						selectorDepth--
					}
				}
			}
			for _, val := range p.Values() {
				data = append(data, val.Data...)
			}
			if grammar == css.BeginAtRuleGrammar || grammar == css.BeginRulesetGrammar {
				data = append(data, "{"...)
			} else if grammar == css.AtRuleGrammar || grammar == css.DeclarationGrammar || grammar == css.CustomPropertyGrammar {
				data = append(data, ";"...)
			} else if grammar == css.QualifiedRuleGrammar {
				data = append(data, ","...)
			}
		}
		output += string(data)
	}
	return output, nil
}
