package app_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"scam-shield-copilot/backend-go/internal/infra/middleware"
)

func TestOTPVerifySetsSecureCookieBehindHTTPSProxy(t *testing.T) {
	env := newAuthQuotaBillingEnv("https://liff.scamshield.th")
	phone := "0812345678"

	requestOTP := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/request", bytes.NewBufferString(`{"phone":"`+phone+`"}`))
	requestOTP.Header.Set("Content-Type", "application/json")
	requestResponse, err := env.app.Test(requestOTP, -1)
	if err != nil {
		t.Fatalf("request OTP failed: %v", err)
	}
	requestResponse.Body.Close()
	if requestResponse.StatusCode != http.StatusOK {
		t.Fatalf("expected OTP request 200, got %d", requestResponse.StatusCode)
	}

	verifyOTP := httptest.NewRequest(http.MethodPost, "/v1/auth/otp/verify", bytes.NewBufferString(
		`{"phone":"`+phone+`","otp":"`+env.otpSender.codeFor("+66812345678")+`"}`,
	))
	verifyOTP.Header.Set("Content-Type", "application/json")
	verifyOTP.Header.Set("X-Forwarded-Proto", "https")
	verifyResponse, err := env.app.Test(verifyOTP, -1)
	if err != nil {
		t.Fatalf("verify OTP failed: %v", err)
	}
	defer verifyResponse.Body.Close()
	if verifyResponse.StatusCode != http.StatusOK {
		t.Fatalf("expected OTP verification 200, got %d", verifyResponse.StatusCode)
	}

	var authCookie *http.Cookie
	for _, cookie := range verifyResponse.Cookies() {
		if cookie.Name == middleware.CookieTokenName {
			authCookie = cookie
			break
		}
	}
	if authCookie == nil {
		t.Fatalf("expected %s cookie to be set", middleware.CookieTokenName)
	}
	if !authCookie.Secure || !authCookie.HttpOnly || authCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected Secure, HttpOnly, SameSite=Lax cookie, got %+v (header: %s)", authCookie, strings.Join(verifyResponse.Header.Values("Set-Cookie"), "; "))
	}
}
