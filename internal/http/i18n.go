package http

import "strings"

type I18n struct {
	Indonesian string `json:"id-ID"`
	English    string `json:"en-US"`
}

func (value I18n) valid() bool {
	return strings.TrimSpace(value.Indonesian) != "" && strings.TrimSpace(value.English) != ""
}

func validI18nItems(values []I18n) bool {
	for _, value := range values {
		if !value.valid() {
			return false
		}
	}
	return true
}

func validI18n(value map[string]string) bool {
	return value != nil &&
		strings.TrimSpace(value["id-ID"]) != "" &&
		strings.TrimSpace(value["en-US"]) != ""
}
