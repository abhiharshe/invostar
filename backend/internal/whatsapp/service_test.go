package whatsapp

import (
	"strings"
	"testing"
)

func TestPhoneValidation(t *testing.T) {
	svc := NewService("test_secret")

	// Valid numbers
	validCases := []string{
		"+15551234567",
		"+447911123456",
		"+919876543210",
		"15551234567", // Auto-prepends '+'
	}

	for _, phone := range validCases {
		res, err := svc.ValidateE164(phone)
		if err != nil {
			t.Fatalf("expected phone %s to be valid, got err: %v", phone, err)
		}
		if !strings.HasPrefix(res, "+") {
			t.Fatalf("expected normalized phone to start with +, got %s", res)
		}
	}

	// Invalid numbers
	invalidCases := []string{
		"not-a-number",
		"+1",
		"123",
		"+012345678", // starts with 0
		"+1555abcdefg",
	}

	for _, phone := range invalidCases {
		_, err := svc.ValidateE164(phone)
		if err == nil {
			t.Fatalf("expected phone %s to be rejected as invalid", phone)
		}
	}
}

func TestWebhookVerification(t *testing.T) {
	svc := NewService("my_test_token")

	challenge, ok := svc.VerifyWebhook("subscribe", "my_test_token", "test_challenge_12345")
	if !ok || challenge != "test_challenge_12345" {
		t.Fatalf("expected challenge to be verified, got ok=%v, challenge=%s", ok, challenge)
	}

	_, badMode := svc.VerifyWebhook("unsubscribe", "my_test_token", "challenge")
	if badMode {
		t.Fatalf("expected wrong mode to fail verification")
	}

	_, badToken := svc.VerifyWebhook("subscribe", "wrong_token", "challenge")
	if badToken {
		t.Fatalf("expected wrong token to fail verification")
	}
}

func TestTemplateFormatting(t *testing.T) {
	svc := NewService("test_secret")

	// Test pos_digital_receipt template
	params := []string{"Alice", "Downtown Store", "POS-100", "$54.00", "2"}
	formatted, err := svc.FormatTemplate("pos_digital_receipt", params)
	if err != nil {
		t.Fatalf("unexpected error formatting template: %v", err)
	}

	if !strings.Contains(formatted, "Hello Alice") {
		t.Fatalf("expected customer name Alice in formatted text")
	}
	if !strings.Contains(formatted, "receipt #POS-100 for $54.00") {
		t.Fatalf("expected receipt details in formatted text")
	}

	// Test missing parameters
	_, errMissing := svc.FormatTemplate("pos_digital_receipt", []string{"Alice"})
	if errMissing == nil {
		t.Fatalf("expected error when parameters are missing")
	}

	// Test non-existent template
	_, errNotFound := svc.FormatTemplate("invalid_template", params)
	if errNotFound == nil {
		t.Fatalf("expected error for unknown template")
	}
}

