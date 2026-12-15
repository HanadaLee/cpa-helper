package app

import (
	"testing"
)

func TestQuotaMultiplierAppliesAfterFastPricing(t *testing.T) {
	provider, model, tier := "openai", "gpt-quota-multiplier", "fast"
	multiplier := 3.0
	prices := pricesByKey([]ModelPrice{{
		Provider:           provider,
		Model:              model,
		InputUSDPerMillion: 2,
		FastEnabled:        true,
		FastMultiplier:     2,
		QuotaMultiplier:    &multiplier,
	}})
	record := UsageRecord{
		Provider:           &provider,
		Model:              &model,
		RequestServiceTier: &tier,
		InputTokens:        1_000_000,
		TotalTokens:        1_000_000,
	}

	base, billed, gotMultiplier, unpriced := calculateRecordPricing(record, prices)
	if unpriced || base != 4 || billed != 12 || gotMultiplier != multiplier {
		t.Fatalf("pricing = base %v billed %v multiplier %v unpriced %v, want 4/12/3/false", base, billed, gotMultiplier, unpriced)
	}
	if got, unpriced := calculateRecordCost(record, prices); unpriced || got != 12 {
		t.Fatalf("billed cost = %v unpriced=%v, want 12/false", got, unpriced)
	}
}

func TestQuotaMultiplierZeroIsPricedFreeAndKeeperUsesBaseCost(t *testing.T) {
	provider, model := "openai", "gpt-free-quota"
	zero := 0.0
	prices := pricesByKey([]ModelPrice{{
		Provider:           provider,
		Model:              model,
		InputUSDPerMillion: 5,
		QuotaMultiplier:    &zero,
	}})
	record := UsageRecord{
		Provider:    &provider,
		Model:       &model,
		InputTokens: 1_000_000,
		TotalTokens: 1_000_000,
	}
	base, billed, gotMultiplier, unpriced := calculateRecordPricing(record, prices)
	if unpriced || base != 5 || billed != 0 || gotMultiplier != 0 {
		t.Fatalf("zero multiplier pricing = base %v billed %v multiplier %v unpriced %v, want 5/0/0/false", base, billed, gotMultiplier, unpriced)
	}

	record.CostStored = true
	record.BaseCostStored = true
	record.CostUSD = 0
	record.BaseCostUSD = 5
	if got, unpriced := keeperRecordCost(record, nil); unpriced || got != 5 {
		t.Fatalf("keeper cost = %v unpriced=%v, want 5/false", got, unpriced)
	}
}
