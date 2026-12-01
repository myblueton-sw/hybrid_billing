package server

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func TestNormalizeFeedsAreTheConnectorKinds(t *testing.T) {
	for feed, kind := range map[string]connectors.Kind{normalize.ProviderFeed: connectors.ProviderOriginal, normalize.ProFormaFeed: connectors.ProForma, normalize.DistributorFeed: connectors.DistributorSales} {
		if feed != string(kind) {
			t.Errorf("%s differs from %s", feed, kind)
		}
	}
}

func TestTheChargeProducerKeepsACostTarget(t *testing.T) {
	f := setup(t, SeedSample).ready()
	run, err := f.s.chargeProducer.normal.Run(SampleWorkspace, "sample-normalized-charge")
	if err != nil || run.Model != normalize.CostModel || f.s.chargeProducer.target.Model != normalize.CostModel {
		t.Fatal(run.Model, err)
	}
}
