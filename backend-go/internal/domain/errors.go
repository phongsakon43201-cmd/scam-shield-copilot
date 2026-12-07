package domain

import "errors"

var (
	// ErrUnauthorized indicates missing, invalid, or expired Guardian authentication credentials.
	ErrUnauthorized = errors.New("unauthorized guardian credentials")

	// ErrForbiddenHousehold indicates an anti-IDOR violation attempting to access another Guardian household.
	ErrForbiddenHousehold = errors.New("forbidden cross-household access")

	// ErrInvalidPhoneNumber indicates a phone number that cannot be normalized to valid E.164 format.
	ErrInvalidPhoneNumber = errors.New("invalid phone number format")

	// ErrHouseholdPhoneLimitReached indicates the Guardian household already has the maximum allowed ProtectedSenior phone numbers (2).
	ErrHouseholdPhoneLimitReached = errors.New("guardian household reached maximum of 2 protected senior phone numbers")

	// ErrPhoneAlreadyBound indicates the E.164 phone number is already uniquely bound (1:1) to a household.
	ErrPhoneAlreadyBound = errors.New("phone number is already bound to a guardian household")

	// ErrNotFound indicates the requested domain entity does not exist.
	ErrNotFound = errors.New("resource not found")
)
