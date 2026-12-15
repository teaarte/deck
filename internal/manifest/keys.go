package manifest

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// keyWords are the English words of keys deck shows where they read as no word: fields of an input, values of an enum.
var keyWords = map[string]string{"api": "API", "url": "Address", "tpm": "Tokens a minute", "input_usd": "USD a million in",
	"output_usd": "USD a million out", "call_usd": "USD a call", "context": "Context, tokens", "role": "Work",
	"project": "Module", "unit": "Price unit", "tts": "Speech", "stt": "Speech to text",
	"scheme": "Color scheme", "env": "Environment", "starter": "Starter module",
	"title": "Title", "until": "Until"}

// KeyWord is the English word of a key a form or a picker shows: its own, else the key with a capital and spaces.
func KeyWord(key string) string {
	if w, ok := keyWords[key]; ok {
		return w
	}
	if key == "" {
		return ""
	}
	r, n := utf8.DecodeRuneInString(key)
	return string(unicode.ToUpper(r)) + strings.ReplaceAll(key[n:], "_", " ")
}

// KeyText is a key in a language by words: the word of the key itself, else of its English word.
func KeyText(ws map[string]string, key string) string {
	if t := Tr(ws, key); t != key {
		return t
	}
	return Tr(ws, KeyWord(key))
}
