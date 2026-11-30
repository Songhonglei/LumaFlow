package business

import (
	"encoding/json"
	"fmt"
)

// ValidateResourceParameters keeps resource defaults portable across the form,
// persistence layer and adapters. Credentials belong in credential references.
func ValidateResourceParameters(parameters map[string]any) error {
	if len(parameters) > 24 {
		return fmt.Errorf("最多配置 24 个默认参数")
	}
	for key, value := range parameters {
		if !identifier.MatchString(key) {
			return fmt.Errorf("参数名 %q 须以小写字母开头，仅可使用小写字母、数字和下划线", key)
		}
		switch v := value.(type) {
		case string:
			if len([]rune(v)) > 1000 {
				return fmt.Errorf("参数 %q 最多 1000 字", key)
			}
		case float64, bool:
		default:
			return fmt.Errorf("参数 %q 仅支持文本、数字或开关", key)
		}
	}
	return nil
}

func ResourceOverrides(defaults, overrides map[string]any) map[string]any {
	kept := make(map[string]any)
	for key, value := range overrides {
		defaultValue, exists := defaults[key]
		if exists && resourceParameterType(defaultValue) == resourceParameterType(value) {
			kept[key] = value
		}
	}
	return kept
}

func resourceParameterType(value any) string {
	switch value.(type) {
	case string:
		return "text"
	case float64:
		return "number"
	case bool:
		return "boolean"
	}
	return ""
}

func ResourceParameterSnapshot(defaults, overrides map[string]any) map[string]any {
	params := make(map[string]any, len(defaults))
	for key, value := range defaults {
		params[key] = value
	}
	for key, value := range ResourceOverrides(defaults, overrides) {
		params[key] = value
	}
	return params
}

func ResourceParameterContext(params map[string]any) string {
	if len(params) == 0 {
		return ""
	}
	raw, _ := json.Marshal(params)
	return "\n\n## 业务默认参数\n\n" + string(raw)
}
