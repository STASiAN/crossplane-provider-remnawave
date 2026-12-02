package config

import (
	"encoding/json"

	ujconfig "github.com/crossplane/upjet/v2/pkg/config"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/pkg/errors"
)

const (
	attrConfig             = "config"
	attrRealityPrivateKey  = "reality_private_key"
	attrSalamanderPassword = "salamander_password"

	refRealityPrivateKey  = "realityPrivateKeySecretRef"
	refSalamanderPassword = "salamanderPasswordSecretRef"

	maskSalamander = "salamander"
)

// configureConfigProfile adds realityPrivateKeySecretRef and
// salamanderPasswordSecretRef to ConfigProfile, so the Reality private key and
// the salamander password can live in their own Secrets while the rest of the
// Xray config stays reviewable. They are not Terraform attributes: they are
// injected into the config on the way to Terraform.
func configureConfigProfile(p *ujconfig.Provider) {
	p.AddResourceConfigurator("remnawave_config_profile", func(r *ujconfig.Resource) {
		r.TerraformResource.Schema[attrRealityPrivateKey] = &schema.Schema{
			Type:        schema.TypeString,
			Optional:    true,
			Sensitive:   true,
			Description: "Reality private key, set as realitySettings.privateKey of every inbound that has realitySettings.",
		}
		r.TerraformResource.Schema[attrSalamanderPassword] = &schema.Schema{
			Type:        schema.TypeString,
			Optional:    true,
			Sensitive:   true,
			Description: "Salamander password, set as settings.password of every salamander mask in streamSettings.finalmask.udp.",
		}
		r.TerraformConfigurationInjector = injectConfigSecrets
	})
}

// injectConfigSecrets moves the resolved reality_private_key and
// salamander_password into the config. It runs after the secret references
// are resolved, and fails closed: upjet resolves a reference to a Secret or a
// key that does not exist to an empty value without an error, and a config
// sent without the secret takes the node down. An error here fails the
// reconcile before anything reaches the panel.
func injectConfigSecrets(jsonMap map[string]any, tfMap map[string]any) error {
	key, password, err := takeSecrets(jsonMap, tfMap)
	if err != nil {
		return err
	}
	injecting := key != "" || password != ""
	s, _ := tfMap[attrConfig].(string)
	cfg, err := decodeConfig(s)
	if err != nil {
		if injecting {
			return err
		}
		// Nothing to inject: the config stays opaque, as without the references.
		return nil
	}
	inbounds, _ := cfg["inbounds"].([]any)
	if err := setSecrets(inbounds, key, password); err != nil {
		return err
	}
	if err := checkSalamanderPasswords(inbounds); err != nil {
		return err
	}
	if !injecting {
		return nil
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return errors.Wrap(err, "cannot encode config")
	}
	tfMap[attrConfig] = string(b)
	return nil
}

// takeSecrets takes both secrets out of the Terraform parameters, so that
// neither is left there when the other one fails.
func takeSecrets(jsonMap, tfMap map[string]any) (key, password string, err error) {
	key, keyErr := takeSecret(jsonMap, tfMap, refRealityPrivateKey, attrRealityPrivateKey)
	password, err = takeSecret(jsonMap, tfMap, refSalamanderPassword, attrSalamanderPassword)
	if keyErr != nil {
		err = keyErr
	}
	return key, password, err
}

// setSecrets sets the secrets that are there. A secret with no place in the
// config to go to is a mistake in the manifest.
func setSecrets(inbounds []any, key, password string) error {
	if key != "" && setRealityPrivateKey(inbounds, key) == 0 {
		return errors.New("realityPrivateKeySecretRef is set but no inbound has realitySettings")
	}
	if password != "" && setSalamanderPassword(inbounds, password) == 0 {
		return errors.New("salamanderPasswordSecretRef is set but no inbound has a salamander mask in finalmask.udp")
	}
	return nil
}

// takeSecret removes the resolved value of a secret reference from the
// Terraform parameters and returns it. A reference that is set but resolved to
// nothing is an error. The reference is set if it is in spec.forProvider
// (jsonMap) or if upjet stored a value for it, which it does for
// spec.initProvider too and even when the Secret is missing.
func takeSecret(jsonMap, tfMap map[string]any, ref, attr string) (string, error) {
	v, resolved := tfMap[attr]
	delete(tfMap, attr)
	if s, _ := v.(string); s != "" {
		return s, nil
	}
	if resolved || jsonMap[ref] != nil {
		return "", errors.Errorf("%s is set but resolved to an empty value: the Secret or its key is missing or empty, nothing is sent to the panel", ref)
	}
	return "", nil
}

func decodeConfig(s string) (map[string]any, error) {
	if s == "" {
		return nil, errors.New("a secret reference is set but the config is empty")
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(s), &cfg); err != nil {
		return nil, errors.Wrap(err, "cannot decode config")
	}
	return cfg, nil
}

// udpMasks returns streamSettings.finalmask.udp of an inbound.
func udpMasks(inbound any) []any {
	ibm, _ := inbound.(map[string]any)
	ss, _ := ibm["streamSettings"].(map[string]any)
	fm, _ := ss["finalmask"].(map[string]any)
	masks, _ := fm["udp"].([]any)
	return masks
}

// checkSalamanderPasswords rejects a salamander mask without a password,
// whatever the reason it has none: Xray does not start with such a mask.
func checkSalamanderPasswords(inbounds []any) error {
	for i, ib := range inbounds {
		for _, m := range udpMasks(ib) {
			mm, _ := m.(map[string]any)
			if mm["type"] != maskSalamander {
				continue
			}
			st, _ := mm["settings"].(map[string]any)
			if p, _ := st["password"].(string); p == "" {
				return errors.Errorf("inbound %d has a salamander mask without a password: set it in the config or with salamanderPasswordSecretRef", i)
			}
		}
	}
	return nil
}

// setRealityPrivateKey returns the number of inbounds it set the key on.
func setRealityPrivateKey(inbounds []any, key string) int {
	n := 0
	for _, ib := range inbounds {
		ibm, _ := ib.(map[string]any)
		ss, _ := ibm["streamSettings"].(map[string]any)
		rs, ok := ss["realitySettings"].(map[string]any)
		if !ok {
			continue
		}
		rs["privateKey"] = key
		n++
	}
	return n
}

// setSalamanderPassword returns the number of masks it set the password on.
func setSalamanderPassword(inbounds []any, password string) int {
	n := 0
	for _, ib := range inbounds {
		for _, m := range udpMasks(ib) {
			mm, _ := m.(map[string]any)
			if mm["type"] != maskSalamander {
				continue
			}
			st, ok := mm["settings"].(map[string]any)
			if !ok {
				st = map[string]any{}
				mm["settings"] = st
			}
			st["password"] = password
			n++
		}
	}
	return n
}
