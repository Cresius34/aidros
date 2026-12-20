package aidros

import "strings"

const toolDescParam = "description"

func withToolDesc(tools []Tool) ([]Tool, map[string]bool) {
	out := make([]Tool, len(tools))
	set := map[string]bool{}
	for i, t := range tools {
		out[i] = t
		p, ok := t.Function.Parameters.(map[string]any)
		if !ok {
			p = map[string]any{"type": "object"}
		}
		np := make(map[string]any, len(p)+1)
		for k, v := range p {
			np[k] = v
		}
		props := map[string]any{}
		if old, ok := p["properties"].(map[string]any); ok {
			for k, v := range old {
				props[k] = v
			}
		}
		if _, taken := props[toolDescParam]; taken {
			continue
		}
		props[toolDescParam] = map[string]any{
			"type": "string",
			"description": "Une phrase claire, en français, destinée à l'utilisateur : ce que tu fais avec cet appel et pourquoi. " +
				"Exemple : « Je cherche dans ses notes la date de son rendez-vous chez le dentiste. »",
		}
		np["properties"] = props
		req := []string{toolDescParam}
		switch r := p["required"].(type) {
		case []string:
			req = append(req, r...)
		case []any:
			for _, x := range r {
				if s, ok := x.(string); ok {
					req = append(req, s)
				}
			}
		}
		np["required"] = req
		out[i].Function.Parameters = np
		set[t.Function.Name] = true
	}
	return out, set
}

func takeToolDesc(set map[string]bool, name string, args map[string]any) string {
	if args == nil || !set[name] {
		return ""
	}
	d, _ := args[toolDescParam].(string)
	delete(args, toolDescParam)
	return strings.TrimSpace(d)
}
