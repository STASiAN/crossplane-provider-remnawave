package config

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	xpv2 "github.com/crossplane/crossplane/apis/v2/core/v2"
	"github.com/crossplane/upjet/v2/pkg/resource"
	"github.com/google/go-cmp/cmp"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/STASiAN/crossplane-provider-remnawave/apis/cluster/remnawave/v1alpha1"
)

const (
	cfgSalamanderNoPassword = `{"inbounds":[{"tag":"Hysteria","streamSettings":{"finalmask":{"udp":[{"type":"salamander"}]}}}]}`
	cfgSalamanderInline     = `{"inbounds":[{"tag":"Hysteria","streamSettings":{"finalmask":{"udp":[{"type":"salamander","settings":{"password":"inline"}}]}}}]}`
	cfgSalamanderEmpty      = `{"inbounds":[{"tag":"Hysteria","streamSettings":{"finalmask":{"udp":[{"type":"salamander","settings":{"password":""}}]}}}]}`
	cfgOtherMask            = `{"inbounds":[{"tag":"Hysteria","streamSettings":{"finalmask":{"udp":[{"type":"other"},{"type":"header-dns","settings":{}}]}}}]}`
	cfgNoMask               = `{"inbounds":[{"tag":"VLESS","streamSettings":{"network":"tcp","security":"tls"}}]}`
	cfgRealityNoKey         = `{"inbounds":[{"tag":"VLESS","streamSettings":{"security":"reality","realitySettings":{"shortIds":["ab"]}}}]}`
	cfgRealityInline        = `{"inbounds":[{"tag":"VLESS","streamSettings":{"security":"reality","realitySettings":{"privateKey":"inline","shortIds":["ab"]}}}]}`
	cfgRealityEmptyKey      = `{"inbounds":[{"tag":"VLESS","streamSettings":{"security":"reality","realitySettings":{"privateKey":"","shortIds":["ab"]}}}]}`
	cfgBoth                 = `{"inbounds":[{"tag":"Hysteria","streamSettings":{"finalmask":{"udp":[{"type":"salamander"}]}}},` +
		`{"tag":"VLESS","streamSettings":{"security":"reality","realitySettings":{"shortIds":["ab"]}}}]}`

	testKey      = "key"
	testPassword = "obfs"

	errSalamanderRef  = "salamanderPasswordSecretRef is set but resolved to an empty value"
	errRealityRef     = "realityPrivateKeySecretRef is set but resolved to an empty value"
	errSalamanderMask = "inbound 0 has a salamander mask without a password"
)

var secretRef = map[string]any{"name": "s", "namespace": "ns", "key": "k"}

// TestInjectConfigSecretsFailClosed covers what must never reach the panel:
// the injector returns an error and leaves the config as it was.
func TestInjectConfigSecretsFailClosed(t *testing.T) {
	cases := map[string]struct {
		json    map[string]any
		tf      map[string]any
		wantErr string
	}{
		"SalamanderRefResolvedEmpty": {
			json:    map[string]any{refSalamanderPassword: secretRef},
			tf:      map[string]any{attrConfig: cfgSalamanderNoPassword, attrSalamanderPassword: ""},
			wantErr: errSalamanderRef,
		},
		"SalamanderRefNotResolvedAtAll": {
			json:    map[string]any{refSalamanderPassword: secretRef},
			tf:      map[string]any{attrConfig: cfgSalamanderNoPassword},
			wantErr: errSalamanderRef,
		},
		"SalamanderInitProviderRefResolvedEmpty": {
			// spec.initProvider is not in jsonMap: the stored empty value gives the reference away.
			json:    map[string]any{},
			tf:      map[string]any{attrConfig: cfgSalamanderNoPassword, attrSalamanderPassword: ""},
			wantErr: errSalamanderRef,
		},
		"SalamanderRefResolvedEmptyInlinePasswordKept": {
			// The reference is what the user asked for: an inline password does not excuse it.
			json:    map[string]any{refSalamanderPassword: secretRef},
			tf:      map[string]any{attrConfig: cfgSalamanderInline, attrSalamanderPassword: ""},
			wantErr: errSalamanderRef,
		},
		"SalamanderMaskWithoutPasswordNoRef": {
			tf:      map[string]any{attrConfig: cfgSalamanderNoPassword},
			wantErr: errSalamanderMask,
		},
		"SalamanderMaskEmptyPasswordNoRef": {
			tf:      map[string]any{attrConfig: cfgSalamanderEmpty},
			wantErr: errSalamanderMask,
		},
		"SalamanderMaskWithoutPasswordOnlyRealityKey": {
			json:    map[string]any{refRealityPrivateKey: secretRef},
			tf:      map[string]any{attrConfig: cfgBoth, attrRealityPrivateKey: testKey},
			wantErr: errSalamanderMask,
		},
		"RealityRefResolvedEmpty": {
			json:    map[string]any{refRealityPrivateKey: secretRef},
			tf:      map[string]any{attrConfig: cfgRealityNoKey, attrRealityPrivateKey: ""},
			wantErr: errRealityRef,
		},
		"RealityRefNotResolvedAtAll": {
			json:    map[string]any{refRealityPrivateKey: secretRef},
			tf:      map[string]any{attrConfig: cfgRealityNoKey},
			wantErr: errRealityRef,
		},
		"RealityInitProviderRefResolvedEmpty": {
			tf:      map[string]any{attrConfig: cfgRealityNoKey, attrRealityPrivateKey: ""},
			wantErr: errRealityRef,
		},
		"RealityRefResolvedEmptyInlineKeyKept": {
			json:    map[string]any{refRealityPrivateKey: secretRef},
			tf:      map[string]any{attrConfig: cfgRealityInline, attrRealityPrivateKey: ""},
			wantErr: errRealityRef,
		},
		"RealityRefResolvedEmptySalamanderResolved": {
			json:    map[string]any{refRealityPrivateKey: secretRef, refSalamanderPassword: secretRef},
			tf:      map[string]any{attrConfig: cfgBoth, attrRealityPrivateKey: "", attrSalamanderPassword: testPassword},
			wantErr: errRealityRef,
		},
		"SalamanderRefResolvedEmptyRealityResolved": {
			json:    map[string]any{refRealityPrivateKey: secretRef, refSalamanderPassword: secretRef},
			tf:      map[string]any{attrConfig: cfgBoth, attrRealityPrivateKey: testKey, attrSalamanderPassword: ""},
			wantErr: errSalamanderRef,
		},
		"RefResolvedButConfigEmpty": {
			json:    map[string]any{refSalamanderPassword: secretRef},
			tf:      map[string]any{attrSalamanderPassword: testPassword},
			wantErr: "the config is empty",
		},
		"RefResolvedButConfigNotJSON": {
			json:    map[string]any{refSalamanderPassword: secretRef},
			tf:      map[string]any{attrConfig: "{", attrSalamanderPassword: testPassword},
			wantErr: "cannot decode config",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			before, hadConfig := tc.tf[attrConfig]
			err := injectConfigSecrets(tc.json, tc.tf)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.wantErr)
			}
			if after, ok := tc.tf[attrConfig]; ok != hadConfig || after != before {
				t.Errorf("config changed on an error: %v", after)
			}
			for _, attr := range []string{attrRealityPrivateKey, attrSalamanderPassword} {
				if _, ok := tc.tf[attr]; ok {
					t.Errorf("%s left in the Terraform parameters", attr)
				}
			}
		})
	}
}

// TestInjectConfigSecretsUntouched covers the configs the checks must not
// get in the way of: they are passed on byte for byte.
func TestInjectConfigSecretsUntouched(t *testing.T) {
	cases := map[string]string{
		"InlineSalamanderPassword": cfgSalamanderInline,
		"NonSalamanderMasks":       cfgOtherMask,
		"NoFinalmask":              cfgNoMask,
		"InlineRealityKey":         cfgRealityInline,
		"RealityWithoutKeyNoRef":   cfgRealityNoKey,
		"RealityWithEmptyKeyNoRef": cfgRealityEmptyKey,
		"NoInbounds":               `{"log":{"loglevel":"none"}}`,
		"KeyOrderAndSpacesAreKept": `{ "outbounds": [], "inbounds": [ { "tag": "b", "port": 1 } ] }`,
		"NotJSONIsLeftToThePanel":  `not json`,
		"EmptyIsLeftToThePanel":    ``,
		"UnexpectedShapes":         `{"inbounds":[1,"x",{"streamSettings":{"finalmask":{"udp":[1,{"type":7}]}}}]}`,
	}
	for name, config := range cases {
		t.Run(name, func(t *testing.T) {
			for _, jsonMap := range []map[string]any{nil, {}, {"name": "p"}} {
				tf := map[string]any{attrConfig: config, "name": "p"}
				if err := injectConfigSecrets(jsonMap, tf); err != nil {
					t.Fatal(err)
				}
				if diff := cmp.Diff(map[string]any{attrConfig: config, "name": "p"}, tf); diff != "" {
					t.Errorf("Terraform parameters (-want +got):\n%s", diff)
				}
			}
		})
	}
}

func TestInjectConfigSecretsInjected(t *testing.T) {
	const (
		wantSalamander = `{"inbounds":[{"streamSettings":{"finalmask":{"udp":[{"settings":{"password":"obfs"},"type":"salamander"}]}},"tag":"Hysteria"}]}`
		wantReality    = `{"inbounds":[{"streamSettings":{"realitySettings":{"privateKey":"key","shortIds":["ab"]},"security":"reality"},"tag":"VLESS"}]}`
	)
	cases := map[string]struct {
		json map[string]any
		tf   map[string]any
		want string
	}{
		"SalamanderPassword": {
			json: map[string]any{refSalamanderPassword: secretRef},
			tf:   map[string]any{attrConfig: cfgSalamanderNoPassword, attrSalamanderPassword: testPassword},
			want: wantSalamander,
		},
		"SalamanderPasswordOverEmptyInline": {
			json: map[string]any{refSalamanderPassword: secretRef},
			tf:   map[string]any{attrConfig: cfgSalamanderEmpty, attrSalamanderPassword: testPassword},
			want: wantSalamander,
		},
		"SalamanderPasswordFromInitProvider": {
			tf:   map[string]any{attrConfig: cfgSalamanderNoPassword, attrSalamanderPassword: testPassword},
			want: wantSalamander,
		},
		"RealityKey": {
			json: map[string]any{refRealityPrivateKey: secretRef},
			tf:   map[string]any{attrConfig: cfgRealityNoKey, attrRealityPrivateKey: testKey},
			want: wantReality,
		},
		"RealityKeyOverEmptyInline": {
			json: map[string]any{refRealityPrivateKey: secretRef},
			tf:   map[string]any{attrConfig: cfgRealityEmptyKey, attrRealityPrivateKey: testKey},
			want: wantReality,
		},
		"RealityKeyWithInlineSalamanderPassword": {
			json: map[string]any{refRealityPrivateKey: secretRef},
			tf: map[string]any{attrRealityPrivateKey: testKey, attrConfig: `{"inbounds":[` +
				`{"streamSettings":{"finalmask":{"udp":[{"type":"salamander","settings":{"password":"inline"}}]}}},` +
				`{"streamSettings":{"realitySettings":{}}}]}`},
			want: `{"inbounds":[{"streamSettings":{"finalmask":{"udp":[{"settings":{"password":"inline"},"type":"salamander"}]}}},` +
				`{"streamSettings":{"realitySettings":{"privateKey":"key"}}}]}`,
		},
		"Both": {
			json: map[string]any{refRealityPrivateKey: secretRef, refSalamanderPassword: secretRef},
			tf:   map[string]any{attrConfig: cfgBoth, attrRealityPrivateKey: testKey, attrSalamanderPassword: testPassword},
			want: `{"inbounds":[{"streamSettings":{"finalmask":{"udp":[{"settings":{"password":"obfs"},"type":"salamander"}]}},"tag":"Hysteria"},` +
				`{"streamSettings":{"realitySettings":{"privateKey":"key","shortIds":["ab"]},"security":"reality"},"tag":"VLESS"}]}`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if err := injectConfigSecrets(tc.json, tc.tf); err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(map[string]any{attrConfig: tc.want}, tc.tf); diff != "" {
				t.Errorf("Terraform parameters (-want +got):\n%s", diff)
			}
		})
	}
}

// secrets is the upjet SecretClient over a map of "namespace/name" to data.
type secrets map[string]map[string][]byte

func (s secrets) GetSecretData(_ context.Context, ref *xpv2.SecretReference) (map[string][]byte, error) {
	d, ok := s[ref.Namespace+"/"+ref.Name]
	if !ok {
		return nil, kerrors.NewNotFound(schema.GroupResource{Resource: "secrets"}, ref.Name)
	}
	return d, nil
}

func (s secrets) GetSecretValue(ctx context.Context, sel xpv2.SecretKeySelector) ([]byte, error) {
	d, err := s.GetSecretData(ctx, &sel.SecretReference)
	return d[sel.Key], err
}

// TestInjectAfterUpjetResolution runs the injector on what upjet really hands
// it: a missing Secret and a missing key are not errors for upjet, they are an
// empty value, and the injector is the one that must stop the reconcile.
func TestInjectAfterUpjetResolution(t *testing.T) {
	sel := &xpv2.SecretKeySelector{SecretReference: xpv2.SecretReference{Name: "salamander", Namespace: "ns"}, Key: "password"}
	forProvider := v1alpha1.ConfigProfileSpec{ForProvider: v1alpha1.ConfigProfileParameters{SalamanderPasswordSecretRef: sel}}
	initProvider := v1alpha1.ConfigProfileSpec{InitProvider: v1alpha1.ConfigProfileInitParameters{SalamanderPasswordSecretRef: sel}}
	cases := map[string]struct {
		spec    v1alpha1.ConfigProfileSpec
		secrets secrets
		wantErr string
	}{
		"SecretMissing":             {spec: forProvider, secrets: secrets{}, wantErr: errSalamanderRef},
		"KeyMissing":                {spec: forProvider, secrets: secrets{"ns/salamander": {"other": []byte("x")}}, wantErr: errSalamanderRef},
		"ValueEmpty":                {spec: forProvider, secrets: secrets{"ns/salamander": {"password": nil}}, wantErr: errSalamanderRef},
		"SecretMissingInitProvider": {spec: initProvider, secrets: secrets{}, wantErr: errSalamanderRef},
		"Resolved":                  {spec: forProvider, secrets: secrets{"ns/salamander": {"password": []byte(testPassword)}}},
		"ResolvedInitProvider":      {spec: initProvider, secrets: secrets{"ns/salamander": {"password": []byte(testPassword)}}},
		"NoReference":               {secrets: secrets{}, wantErr: errSalamanderMask},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cp := &v1alpha1.ConfigProfile{Spec: tc.spec}
			tf := map[string]any{attrConfig: cfgSalamanderNoPassword}
			if err := resource.GetSensitiveParameters(context.Background(), tc.secrets, cp, tf, cp.GetConnectionDetailsMapping()); err != nil {
				t.Fatalf("upjet failed to resolve the references: %v", err)
			}
			// upjet passes spec.forProvider only, and only what is set in it.
			jsonMap := map[string]any{}
			if tc.spec.ForProvider.SalamanderPasswordSecretRef != nil {
				jsonMap[refSalamanderPassword] = secretRef
			}
			err := injectConfigSecrets(jsonMap, tf)
			if tc.wantErr == "" {
				if err != nil || !strings.Contains(tf[attrConfig].(string), `"password":"obfs"`) {
					t.Fatalf("password not injected: %v, %v", err, tf[attrConfig])
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.wantErr)
			}
			if tf[attrConfig] != cfgSalamanderNoPassword {
				t.Errorf("config changed on an error: %v", tf[attrConfig])
			}
		})
	}
}

func TestInjectRealityPrivateKey(t *testing.T) {
	config := `{"inbounds":[{"tag":"Hysteria","streamSettings":{"security":"tls"}},` +
		`{"tag":"VLESS-xHTTP-SS","streamSettings":{"security":"reality","realitySettings":{"shortIds":["ab"]}}}]}`

	tf := map[string]any{attrConfig: config, attrRealityPrivateKey: "secret-key", "name": "p"}
	if err := injectConfigSecrets(nil, tf); err != nil {
		t.Fatal(err)
	}
	if _, ok := tf[attrRealityPrivateKey]; ok {
		t.Error("reality_private_key left in the Terraform parameters")
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(tf[attrConfig].(string)), &got); err != nil {
		t.Fatal(err)
	}
	ibs := got["inbounds"].([]any)
	rs := ibs[1].(map[string]any)["streamSettings"].(map[string]any)["realitySettings"].(map[string]any)
	if diff := cmp.Diff(map[string]any{"shortIds": []any{"ab"}, "privateKey": "secret-key"}, rs); diff != "" {
		t.Errorf("realitySettings (-want +got):\n%s", diff)
	}
	if _, ok := ibs[0].(map[string]any)["streamSettings"].(map[string]any)["realitySettings"]; ok {
		t.Error("realitySettings added to an inbound without Reality")
	}

	// No key: the config is left untouched.
	plain := map[string]any{attrConfig: config}
	if err := injectConfigSecrets(nil, plain); err != nil || plain[attrConfig] != config {
		t.Errorf("config changed without a key: %v, %v", err, plain[attrConfig])
	}

	// A key but no Reality inbound is a mistake in the manifest.
	noReality := map[string]any{attrConfig: `{"inbounds":[{"tag":"x","streamSettings":{}}]}`, attrRealityPrivateKey: "k"}
	if err := injectConfigSecrets(nil, noReality); err == nil {
		t.Error("no error for a key without a Reality inbound")
	}
}

func TestInjectSalamanderPassword(t *testing.T) {
	config := `{"inbounds":[{"tag":"Hysteria","streamSettings":{"network":"hysteria","finalmask":{"udp":[` +
		`{"type":"salamander"},{"type":"other","settings":{"a":"b"}}]}}},` +
		`{"tag":"VLESS-xHTTP-SS","streamSettings":{"security":"reality","realitySettings":{"shortIds":["ab"]}}}]}`

	tf := map[string]any{attrConfig: config, attrSalamanderPassword: "obfs", attrRealityPrivateKey: "secret-key"}
	if err := injectConfigSecrets(nil, tf); err != nil {
		t.Fatal(err)
	}
	if _, ok := tf[attrSalamanderPassword]; ok {
		t.Error("salamander_password left in the Terraform parameters")
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(tf[attrConfig].(string)), &got); err != nil {
		t.Fatal(err)
	}
	ibs := got["inbounds"].([]any)
	masks := ibs[0].(map[string]any)["streamSettings"].(map[string]any)["finalmask"].(map[string]any)["udp"]
	want := []any{
		map[string]any{"type": "salamander", "settings": map[string]any{"password": "obfs"}},
		map[string]any{"type": "other", "settings": map[string]any{"a": "b"}},
	}
	if diff := cmp.Diff(want, masks); diff != "" {
		t.Errorf("finalmask.udp (-want +got):\n%s", diff)
	}
	rs := ibs[1].(map[string]any)["streamSettings"].(map[string]any)["realitySettings"].(map[string]any)
	if rs["privateKey"] != "secret-key" {
		t.Errorf("privateKey = %v, want it set together with the password", rs["privateKey"])
	}

	// A password in the config is replaced by the referenced one.
	inline := map[string]any{
		attrConfig:             `{"inbounds":[{"streamSettings":{"finalmask":{"udp":[{"type":"salamander","settings":{"password":"old"}}]}}}]}`,
		attrSalamanderPassword: "new",
	}
	if err := injectConfigSecrets(nil, inline); err != nil {
		t.Fatal(err)
	}
	if want := `{"inbounds":[{"streamSettings":{"finalmask":{"udp":[{"settings":{"password":"new"},"type":"salamander"}]}}}]}`; inline[attrConfig] != want {
		t.Errorf("config = %v, want %v", inline[attrConfig], want)
	}

	// A password but no salamander mask is a mistake in the manifest.
	noMask := map[string]any{attrConfig: `{"inbounds":[{"tag":"x","streamSettings":{}}]}`, attrSalamanderPassword: "p"}
	if err := injectConfigSecrets(nil, noMask); err == nil {
		t.Error("no error for a password without a salamander mask")
	}
}
