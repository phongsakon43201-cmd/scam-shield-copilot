# 14-Day Staging Pilot Checklist

## Before inviting households

- [ ] Confirm all three Render services are healthy and use their HTTPS `onrender.com` URLs.
- [ ] Open the LIFF site and verify `/v1/*` requests reach the API through the static-site rewrite.
- [ ] Request and verify an OTP on iOS Safari and in the LINE WebView. Confirm `_bn_token` is `Secure`, `HttpOnly`, and `SameSite=Lax`, and that the signed-in session works after navigation.
- [ ] Configure a Stripe Test webhook for the API's `/v1/webhooks/stripe` endpoint. Send a test event and confirm it is accepted once and duplicate delivery is safe.
- [ ] Set `STRIPE_SECRET_KEY` to a Stripe test key and confirm `/v1/billing/dev-checkout` returns 404.
- [ ] Confirm staging secrets are set in Render only and are absent from tracked files and logs.

## Days 1–14

- [ ] Onboard 10–20 test households with consent and a support contact.
- [ ] Each day, review service health, API errors, OTP delivery and completion, cookie/session failures, Stripe webhook failures, and household feedback.
- [ ] Record incidents and follow up with affected households; do not put secrets or sensitive call content in the pilot log.
- [ ] Check that test billing and usage behavior remain understandable to households.

## Exit criteria

- [ ] All 14 days completed with a daily monitoring record.
- [ ] At least 10 households completed onboarding; summarize retention, key failures, and feedback.
- [ ] No unresolved critical security, authentication, or payment issue remains.
- [ ] Decide whether to stop, extend testing, or prepare a production launch, and document the evidence behind that decision.
