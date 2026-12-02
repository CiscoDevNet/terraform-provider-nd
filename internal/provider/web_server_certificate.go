// SPDX-License-Identifier: MPL-2.0
package provider

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	nd "github.com/netascode/go-nd"
	"github.com/youmark/pkcs8"
	"terraform-provider-nd/internal/registry"
)

func init() {
	registry.RegisterResource("infra", func() resource.Resource { return &webServerCertificate{} })
}

type webServerCertificate struct{ client *nd.Client }
type certModel struct {
	Certificate types.String `tfsdk:"certificate_pem"`
	Key         types.String `tfsdk:"private_key_pem_wo"`
}

func (*webServerCertificate) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_web_server_certificate"
}
func (*webServerCertificate) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{Description: "Manages the active Nexus Dashboard webServer system certificate. Destroy relinquishes management without removing the serving certificate.", Attributes: map[string]schema.Attribute{
		"certificate_pem":    schema.StringAttribute{Required: true, Description: "One PEM-encoded server leaf certificate. Install issuer trust on the dashboard separately."},
		"private_key_pem_wo": schema.StringAttribute{Required: true, Sensitive: true, WriteOnly: true, Description: "Matching unencrypted PEM private key. Read from configuration only, never saved to plan or state."},
	}}
}
func (r *webServerCertificate) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*NDClient)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider client", "Expected a Nexus Dashboard client.")
		return
	}
	r.client = c.ApiClient
}
func (r *webServerCertificate) secure() error {
	u, err := url.Parse(r.client.Url)
	if err != nil || u.Scheme != "https" || u.Host == "" || r.client.Insecure {
		return errors.New("certificate management requires a trusted HTTPS endpoint and insecure=false")
	}
	return nil
}

func leafFingerprint(cert string) (string, error) {
	block, rest := pem.Decode([]byte(cert))
	if block == nil || block.Type != "CERTIFICATE" || strings.TrimSpace(string(rest)) != "" {
		return "", errors.New("expected one PEM leaf certificate")
	}
	sum := sha256.Sum256(block.Bytes)
	return hex.EncodeToString(sum[:]), nil
}
func (r *webServerCertificate) served(ctx context.Context) (string, error) {
	// Fresh connection for every probe: a pooled connection can report the old leaf after activation.
	client := &http.Client{Transport: r.client.HttpClient.Transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.client.Url+"/version.json", nil)
	if err != nil {
		return "", err
	}
	req.Close = true
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.TLS == nil || len(res.TLS.PeerCertificates) == 0 || len(res.TLS.VerifiedChains) == 0 || res.StatusCode != http.StatusOK {
		return "", errors.New("could not verify dashboard HTTPS endpoint")
	}
	sum := sha256.Sum256(res.TLS.PeerCertificates[0].Raw)
	return hex.EncodeToString(sum[:]), nil
}

type uploadFile struct {
	Name string `json:"certificateName"`
	Kind string `json:"certificateType"`
	Cert []byte `json:"certificate,omitempty"`
	Key  []byte `json:"key,omitempty"`
}

func uploadPayload(cert, key, name string) (string, error) {
	pair, err := tls.X509KeyPair([]byte(cert), []byte(key))
	if err != nil {
		return "", errors.New("expected a valid certificate and matching private key")
	}
	pass := make([]byte, 32)
	if _, err = rand.Read(pass); err != nil {
		return "", err
	}
	password := base64.RawURLEncoding.EncodeToString(pass)
	encrypted, err := pkcs8.MarshalPrivateKey(pair.PrivateKey, []byte(password), nil)
	if err != nil {
		return "", errors.New("could not encrypt supplied private key")
	}
	payload, err := json.Marshal(struct {
		Password string       `json:"password"`
		Files    []uploadFile `json:"certificate"`
	}{password, []uploadFile{{Name: name + ".pem", Kind: "system", Cert: []byte(cert)}, {Name: name + ".key", Kind: "system", Key: pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: encrypted})}}})
	return string(payload), err
}

const certPath = "/infra/security/certificates"

func successfulUpload(res nd.Res, name string) bool {
	rows := res.Get("certificateMetadata")
	if !rows.IsArray() {
		return false
	}
	seen := false
	for _, row := range rows.Array() {
		if row.Get("status").String() != "success" {
			return false
		}
		if row.Get("certificateName").String() == name+".pem" {
			seen = true
		}
	}
	return seen
}
func (r *webServerCertificate) reconcile(ctx context.Context, cert, key string) error {
	if err := r.secure(); err != nil {
		return err
	}
	fingerprint, err := leafFingerprint(cert)
	if err != nil {
		return err
	}
	block, _ := pem.Decode([]byte(cert))
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return errors.New("invalid X.509 leaf certificate")
	}
	endpoint, _ := url.Parse(r.client.Url)
	if err := leaf.VerifyHostname(endpoint.Hostname()); err != nil {
		return errors.New("certificate does not cover the configured dashboard hostname or IP")
	}
	now := time.Now()
	if leaf.IsCA || now.Before(leaf.NotBefore) || now.After(leaf.NotAfter) {
		return errors.New("expected a currently valid end-entity certificate")
	}
	if len(leaf.ExtKeyUsage) > 0 {
		valid := false
		for _, usage := range leaf.ExtKeyUsage {
			if usage == x509.ExtKeyUsageAny || usage == x509.ExtKeyUsageServerAuth {
				valid = true
			}
		}
		if !valid {
			return errors.New("certificate does not permit TLS server authentication")
		}
	}
	name := "tf-" + fingerprint
	payload, err := uploadPayload(cert, key, name)
	if err != nil {
		return err
	}
	serving, err := r.served(ctx)
	if err != nil {
		return err
	}
	if serving == fingerprint {
		return nil
	}
	// Use a private client: never follow a redirect with the upload body and never log payloads.
	c, err := nd.NewClient(r.client.Url, r.client.BasePath, r.client.Usr, r.client.Pwd, r.client.Domain, false, nd.MaxRetries(0), nd.RequestTimeout(r.client.HttpClient.Timeout))
	if err != nil {
		return err
	}
	c.HttpClient.Transport = r.client.HttpClient.Transport
	c.HttpClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	withContext := func(req *nd.Req) { req.HttpReq = req.HttpReq.WithContext(ctx) }
	list, err := c.Get(certPath, nd.NoLogPayload, withContext)
	if err != nil {
		return err
	}
	rows := list.Get("certificateMetadata")
	if !rows.IsArray() {
		return errors.New("invalid certificate inventory response")
	}
	exists := false
	for _, v := range rows.Array() {
		if v.Get("certificateName").String() == name+".pem" && v.Get("certificateType").String() == "system" {
			exists = true
			break
		}
	}
	if !exists {
		res, err := c.Post(certPath, payload, nd.NoLogPayload, withContext)
		if err != nil {
			return err
		}
		if !successfulUpload(res, name) {
			return errors.New("dashboard rejected one or more certificate upload items")
		}
	}
	_, attachErr := c.Put("/infra/security/features/webServer/certificates/"+name+".pem", "", nd.NoLogPayload, withContext)
	wait, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for {
		if got, e := r.served(wait); e == nil && got == fingerprint {
			return nil
		}
		select {
		case <-wait.Done():
			if attachErr != nil {
				return fmt.Errorf("certificate attachment not confirmed: %w", attachErr)
			}
			return errors.New("dashboard did not serve the requested certificate before timeout")
		case <-time.After(2 * time.Second):
		}
	}
}
func (r *webServerCertificate) apply(ctx context.Context, plan tfsdk.Plan, config tfsdk.Config, state *tfsdk.State, d *diag.Diagnostics) {
	var model certModel
	var key types.String
	d.Append(plan.Get(ctx, &model)...)
	d.Append(config.GetAttribute(ctx, path.Root("private_key_pem_wo"), &key)...)
	if d.HasError() {
		return
	}
	if err := r.reconcile(ctx, model.Certificate.ValueString(), key.ValueString()); err != nil {
		d.AddError("Cannot configure dashboard web server certificate", err.Error())
		return
	}
	model.Key = types.StringNull()
	d.Append(state.Set(ctx, model)...)
}
func (r *webServerCertificate) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	r.apply(ctx, req.Plan, req.Config, &resp.State, &resp.Diagnostics)
}
func (r *webServerCertificate) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	r.apply(ctx, req.Plan, req.Config, &resp.State, &resp.Diagnostics)
}
func (r *webServerCertificate) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var m certModel
	resp.Diagnostics.Append(req.State.Get(ctx, &m)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.secure(); err != nil {
		resp.Diagnostics.AddError("Cannot verify dashboard certificate", err.Error())
		return
	}
	expected, err := leafFingerprint(m.Certificate.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid certificate state", err.Error())
		return
	}
	got, err := r.served(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Cannot verify dashboard certificate", err.Error())
		return
	}
	if got != expected {
		resp.State.RemoveResource(ctx)
	}
}
func (*webServerCertificate) Delete(context.Context, resource.DeleteRequest, *resource.DeleteResponse) {
} // Never detach the serving certificate on destroy.
