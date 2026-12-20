package webapp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"net/http"
	"testing"
)

type rejectCredentialTransport struct{ t *testing.T }

func (r rejectCredentialTransport) RoundTrip(*http.Request) (*http.Response, error) {
	r.t.Fatal("invalid stored key reached upstream")
	return nil, nil
}
func TestGatewayRejectsWrongKeyType(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	book := newServerBook(t.TempDir(), "https://example.invalid")
	book.transport = rejectCredentialTransport{t}
	if _, status := book.credential(context.Background(), &webServer{Info: serverInfo{Origin: "https://example.invalid"}, Key: der, Device: "fixture"}); status != 401 {
		t.Fatal("invalid stored key not rejected", status)
	}
}
