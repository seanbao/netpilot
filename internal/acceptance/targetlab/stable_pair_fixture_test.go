package targetlab

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestStablePairIdentityAndMaterialValidation(t *testing.T) {
	pair, err := StablePairID("7301047301050001", "E3", 20)
	if err != nil || len(pair) != 16 {
		t.Fatal("valid pair identity", err)
	}
	for _, input := range []struct {
		global, scenario string
		block            int
	}{
		{"", "E1", 1}, {"730104730105000G", "E1", 1}, {"7301047301050001", "E4", 1},
		{"7301047301050001", "E1", 0}, {"7301047301050001", "E1", 21},
	} {
		if _, err := StablePairID(input.global, input.scenario, input.block); err == nil {
			t.Fatal("invalid pair accepted")
		}
	}
	plan, err := NewStablePairPlan(pair)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := plan.validate()
	if err != nil || len(cert.Certificate) != 2 {
		t.Fatal("verified exact leaf and CA", err)
	}
	encoded, err := json.Marshal(plan)
	if err != nil || bytes.Contains(encoded, []byte("PRIVATE KEY")) || bytes.Contains(encoded, []byte("PrivateKeyPEM")) {
		t.Fatal("private material exported")
	}
	hash, err := plan.PublicSHA256()
	copy := *plan
	second, secondErr := copy.PublicSHA256()
	if err != nil || secondErr != nil || hash != second {
		t.Fatal("same plan public hash differs")
	}
	mutations := []struct {
		name   string
		change func(*StablePairPlan)
	}{
		{"version", func(p *StablePairPlan) { p.Version++ }},
		{"pair", func(p *StablePairPlan) { p.PairID = "7301047301050002" }},
		{"address", func(p *StablePairPlan) { p.Address = "127.0.0.1" }},
		{"port", func(p *StablePairPlan) { p.Proxy++ }},
		{"CA hash", func(p *StablePairPlan) { p.CASHA256 = p.LeafSHA256 }},
		{"leaf hash", func(p *StablePairPlan) { p.LeafSHA256 = p.CASHA256 }},
		{"key", func(p *StablePairPlan) { p.PrivateKeyPEM = "" }},
		{"missing CA", func(p *StablePairPlan) { p.CAPEM = "" }},
		{"extra CA", func(p *StablePairPlan) { p.CAPEM += p.CAPEM }},
		{"extra leaf", func(p *StablePairPlan) { p.CertificatePEM += p.CertificatePEM }},
	}
	for _, test := range mutations {
		t.Run(test.name, func(t *testing.T) {
			p := *plan
			test.change(&p)
			if _, err := p.validate(); err == nil {
				t.Fatal("changed plan accepted")
			}
		})
	}
	var decoded StablePairPlan
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, err := decoded.validate(); err == nil {
		t.Fatal("public plan recreated private material")
	}
}
