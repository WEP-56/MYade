package myademcp

import (
	"encoding/json"
	"errors"
	"myade/internal/intelligentui"
)

func uiTools() []any {
	return []any{
		object{"_meta": object{"anthropic/alwaysLoad": true, "antigravity/alwaysLoad": true}, "name": "render_ui", "description": "Create native interactive UI in the current MYade chat when useful. " + intelligentui.Basic,
			"inputSchema": object{"type": "object", "required": []string{"spec"}, "additionalProperties": false,
				"properties": object{
					"update_id": object{"type": "string", "description": "Optional ID returned by render_ui in this turn."},
					"spec": object{"type": "object", "required": []string{"root"}, "additionalProperties": false,
						"properties": object{"title": object{"type": "string"}, "root": object{"type": "object", "description": "A catalog node: type, component properties, children for layout."}}},
				}},
		},
		object{"_meta": object{"anthropic/alwaysLoad": true, "antigravity/alwaysLoad": true}, "name": "get_ui_catalog", "description": "Only when needed: retrieve concise UI component definitions or advanced local state syntax. Common UI does not require this call.",
			"inputSchema": object{"type": "object", "additionalProperties": false, "properties": object{"section": object{"type": "string", "enum": []string{"layout", "data", "interaction", "all"}, "description": "Optional catalog section; default all."}}}},
	}
}
func uiCatalog(raw []byte) (string, error) {
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	var args map[string]string
	if len(raw) > 256 || json.Unmarshal(raw, &args) != nil || args == nil || len(args) > 1 {
		return "", errors.New("invalid catalog request")
	}
	for k := range args {
		if k != "section" {
			return "", errors.New("unknown catalog option")
		}
	}
	switch args["section"] {
	case "", "all":
		return intelligentui.Advanced, nil
	case "layout":
		return "column/card/row use children:[node,...] (row 1-3). card optionally title. heading/text/badge use text; metric uses label,text or bind; divider no fields. tone neutral/accent/success/warning/danger; when:{bind:'fieldId',equals:value} conditionally shows a node.", nil
	case "data":
		return "table:{type:'table',headers:['Name','Value'],rows:[['A','10']]}; <=6 columns/30 rows. bar/line:{type:'bar',labels:['A','B'],series:[{name:'Time',values:[12,8]}]}; <=24 points/4 series. metric:{type:'metric',label:'Total',text:'12'}. No remote data loading.", nil
	case "interaction":
		return "input/checkbox/select/slider: unique id,label,value; checkbox bool; input string; select options:[string...] and matching string value; slider min,max and number value. text/metric bind:'fieldId' shows live value; optional text prefix. calc:{op:'mul',args:[{ref:'hours'},{number:30}]} calculates locally (slider refs only); ops add/sub/mul/div/min/max/pow/percent/round(number,decimals)/abs. when:{bind:'fieldId',equals:value}; button:{label,action:'submit'|'reset'}; submit stages form values in composer for user review, reset restores defaults. No arbitrary code or actions.", nil
	default:
		return "", errors.New("unknown catalog section")
	}
}
