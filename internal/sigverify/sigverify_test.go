package sigverify

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"testing"
)

func TestVerifyAcceptsGenuineSignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	data := "router-lfexp release payload"
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(data)))
	if err := Verify(hex.EncodeToString(pub), data, sig); err != nil {
		t.Fatalf("Verify(genuine) = %v, want nil", err)
	}
}

func TestVerifyRejectsTamperedDataAndPlaceholderKey(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	data := "payload"
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(data)))
	if err := Verify(hex.EncodeToString(pub), data+"x", sig); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("Verify(tampered) = %v, want ErrBadSignature", err)
	}
	if err := Verify("PENDING_REPLACE_WITH_REAL_PUBKEY", data, sig); !errors.Is(err, ErrPubKeyMissing) {
		t.Fatalf("Verify(placeholder) = %v, want ErrPubKeyMissing", err)
	}
	if err := Verify(hex.EncodeToString(pub), data, "not-base64!!"); !errors.Is(err, ErrBadEncoding) {
		t.Fatalf("Verify(malformed sig) = %v, want ErrBadEncoding", err)
	}
}
