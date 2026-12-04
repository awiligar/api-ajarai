package http

import "strings"

type I18n struct {
	ID string `json:"id"`
	EN string `json:"en"`
}

func (value I18n) valid() bool {
	return strings.TrimSpace(value.ID) != "" && strings.TrimSpace(value.EN) != ""
}

func validI18nItems(values []I18n) bool {
	for _, value := range values {
		if !value.valid() {
			return false
		}
	}
	return true
}
