package handler

import (
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	maxGroupNameLen = 100
	maxEmailLen     = 254
)

var (
	groupNameRegex   = regexp.MustCompile(`^[\p{L}\p{N} ._()\-]+$`)
	letterDigitRegex = regexp.MustCompile(`[\p{L}\p{N}]`)
	emailRegex       = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	groupIDRegex     = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	userIDRegex      = regexp.MustCompile(`^[0-9a-f]{24}$`)
)

func validateGroupName(name string) error {
	if name == "" {
		return errors.New("Group name is required")
	}
	if utf8.RuneCountInString(name) > maxGroupNameLen {
		return errors.New("Group name must not exceed 100 characters")
	}
	if !groupNameRegex.MatchString(name) || !letterDigitRegex.MatchString(name) {
		return errors.New("Group name may only contain letters, digits, spaces and . _ - ( ), with at least one letter or digit")
	}
	return nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateEmail(email string) error {
	if email == "" {
		return errors.New("Email address is required")
	}
	if len(email) > maxEmailLen || !emailRegex.MatchString(email) {
		return errors.New("Please enter a valid email address")
	}
	return nil
}
