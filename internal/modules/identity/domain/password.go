package domain

import (
	"bufio"
	_ "embed"
	"strings"
	"unicode/utf8"
)

// Password length limits, in Unicode characters (spec 0003 §5, NIST SP 800-63B).
const (
	MinPasswordLen = 10
	MaxPasswordLen = 128
)

// commonPasswordsTxt is the list of the 10,000 most common passwords of SecLists
// (Passwords/Common-Credentials/10k-most-common.txt), MIT License,
// Copyright (c) 2018 Daniel Miessler. See NOTICE.
//
//go:embed common-passwords.txt
var commonPasswordsTxt string

var commonPasswords = func() map[string]struct{} {
	m := make(map[string]struct{}, 10000)
	s := bufio.NewScanner(strings.NewReader(commonPasswordsTxt))
	for s.Scan() {
		if p := strings.TrimSpace(s.Text()); p != "" {
			m[strings.ToLower(p)] = struct{}{}
		}
	}
	return m
}()

// ValidatePassword applies the password policy for field (password or new_password):
// 10 to 128 characters, no composition rules, not a common password (ignoring case)
// and not the email.
func ValidatePassword(field, password, email string) error {
	n := utf8.RuneCountInString(password)
	switch {
	case n < MinPasswordLen:
		return fieldErr(field, CodePasswordTooShort)
	case n > MaxPasswordLen:
		return fieldErr(field, CodePasswordTooLong)
	}
	lower := strings.ToLower(password)
	if _, ok := commonPasswords[lower]; ok {
		return fieldErr(field, CodePasswordTooCommon)
	}
	if email != "" && lower == strings.ToLower(strings.TrimSpace(email)) {
		return fieldErr(field, CodePasswordEqualsEmail)
	}
	return nil
}
