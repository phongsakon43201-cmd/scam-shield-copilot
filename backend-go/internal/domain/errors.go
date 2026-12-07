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

	// ErrCallerIDUnregistered indicates an inbound SIP Caller ID is not bound to any Guardian household.
	ErrCallerIDUnregistered = errors.New("caller id is not registered to any guardian household")

	// ErrFairUseQuotaExhausted indicates the Guardian household has exhausted its monthly FairUseQuota.
	ErrFairUseQuotaExhausted = errors.New("guardian household fair-use quota exhausted")

	// ErrCallAlreadyEnded indicates an operation was attempted on a ScreenedCall that already ended.
	ErrCallAlreadyEnded = errors.New("screened call has already ended")

	// ErrPDPA26ConsentRequired indicates explicit PDPA Section 26 consent was not granted.
	ErrPDPA26ConsentRequired = errors.New("explicit PDPA section 26 consent is required")

	// ErrVoiceSampleRequired indicates the 30-second voice sample audio payload is missing or invalid.
	ErrVoiceSampleRequired = errors.New("voice sample audio is required")

	// ErrVoiceSynthesisFailed indicates the AI voice synthesis service failed to generate the warning .mp3.
	ErrVoiceSynthesisFailed = errors.New("voice profile synthesis failed")

	// ErrInvalidStripeSignature indicates a missing or invalid Stripe webhook HMAC-SHA256 signature.
	ErrInvalidStripeSignature = errors.New("invalid stripe webhook signature")

	// ErrInvalidWebhookPayload indicates malformed JSON or missing required fields in a webhook payload.
	ErrInvalidWebhookPayload = errors.New("invalid webhook payload")

	// ErrOTPCooldown indicates an OTP was recently requested and the resend cooldown is still active.
	ErrOTPCooldown = errors.New("otp resend cooldown active")

	// ErrOTPInvalidOrExpired indicates the OTP code is incorrect, missing, or expired.
	ErrOTPInvalidOrExpired = errors.New("otp is invalid or expired")

	// ErrOTPMaxAttempts indicates the OTP challenge has been locked after reaching maximum failed attempts.
	ErrOTPMaxAttempts = errors.New("otp maximum verification attempts exceeded")

	// ErrInvalidBillingPlan indicates an unsupported billing checkout plan was requested.
	ErrInvalidBillingPlan = errors.New("invalid billing plan")
)
