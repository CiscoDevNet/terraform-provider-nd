// SPDX-License-Identifier: MPL-2.0
package provider

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	nd "github.com/netascode/go-nd"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
	"github.com/youmark/pkcs8"
)

func TestWebServerUploadContract(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	leaf := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert}))
	derPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	payload, err := uploadPayload(leaf, derPEM, "abc")
	require.NoError(t, err)
	var got struct {
		Password    string
		Certificate []uploadFile
	}
	require.NoError(t, json.Unmarshal([]byte(payload), &got))
	require.Equal(t, "abc.pem", got.Certificate[0].Name)
	require.Equal(t, leaf, string(got.Certificate[0].Cert))
	require.Equal(t, "abc.key", got.Certificate[1].Name)
	b, _ := pem.Decode(got.Certificate[1].Key)
	require.Equal(t, "ENCRYPTED PRIVATE KEY", b.Type)
	decoded, err := pkcs8.ParsePKCS8PrivateKey(b.Bytes, []byte(got.Password))
	require.NoError(t, err)
	require.True(t, key.Equal(decoded))
	_, err = uploadPayload(leaf, "not a key", "abc")
	require.Error(t, err)
	_, err = leafFingerprint(leaf + leaf)
	require.Error(t, err)
}
func TestWebServerMultiStatus(t *testing.T) {
	for _, bad := range []string{`{}`, `{"certificateMetadata":[]}`, `{"certificateMetadata":[{"certificateName":"a.pem","status":"success"},{"certificateName":"a.key","status":"failed"}]}`} {
		require.False(t, successfulUpload(gjson.Parse(bad), "a"))
	}
	require.True(t, successfulUpload(gjson.Parse(`{"certificateMetadata":[{"certificateName":"a.pem","status":"success"}]}`), "a"))
}
func TestWebServerVerifiedLeaf(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { require.Equal(t, "/version.json", r.URL.Path) }))
	defer s.Close()
	c, err := nd.NewClient(s.URL, "/api/v1", "user", "pass", "local", false)
	require.NoError(t, err)
	r := webServerCertificate{client: &c}
	_, err = r.served(context.Background())
	require.Error(t, err)
	c.HttpClient = s.Client()
	fp, err := r.served(context.Background())
	require.NoError(t, err)
	want, err := leafFingerprint(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})))
	require.NoError(t, err)
	require.Equal(t, want, fp)
	c.Insecure = true
	require.Error(t, r.secure())
}
