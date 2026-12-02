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
// are resolved.
func injectConfigSecrets(_ map[string]any, tfMap map[string]any) error {
	key, _ := tfMap[attrRealityPrivateKey].(string)
	password, _ := tfMap[attrSalamanderPassword].(string)
	delete(tfMap, attrRealityPrivateKey)
	delete(tfMap, attrSalamanderPassword)
	if key == "" && password == "" {
		return nil
	}
	s, _ := tfMap[attrConfig].(string)
	if s == "" {
		return errors.New("a secret reference is set but the config is empty")
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(s), &cfg); err != nil {
		return errors.Wrap(err, "cannot decode config")
	}
	inbounds, _ := cfg["inbounds"].([]any)
	if key != "" && setRealityPrivateKey(inbounds, key) == 0 {
		return errors.New("realityPrivateKeySecretRef is set but no inbound has realitySettings")
	}
	if password != "" && setSalamanderPassword(inbounds, password) == 0 {
		return errors.New("salamanderPasswordSecretRef is set but no inbound has a salamander mask in finalmask.udp")
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return errors.Wrap(err, "cannot encode config")
	}
	tfMap[attrConfig] = string(b)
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
		ibm, _ := ib.(map[string]any)
		ss, _ := ibm["streamSettings"].(map[string]any)
		fm, _ := ss["finalmask"].(map[string]any)
		masks, _ := fm["udp"].([]any)
		for _, m := range masks {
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
