package config

import (
	"encoding/json"
	"testing"

	"github.com/google/go-cmp/cmp"
)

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
