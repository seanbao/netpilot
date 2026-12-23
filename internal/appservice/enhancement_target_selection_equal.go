package appservice

import "slices"

// These comparisons replace only structural reflection over detached facts.
// They confer no authority and must not replace a fresh Facts/Metadata read or
// any live source, lease, member, generation or ticket fence.
func sameScopedSelectionQuery(a, b RuntimeEnhancementTargetQuery) bool {
	return a.AutomaticGroupSHA256 == b.AutomaticGroupSHA256 && a.CandidateWindow == b.CandidateWindow && a.SpeedDestination == b.SpeedDestination && a.Target == b.Target && a.RuleProviderSemanticSHA256 == b.RuleProviderSemanticSHA256 && a.DNSContextID == b.DNSContextID && a.RuleSpace == b.RuleSpace &&
		a.RuleFingerprint == b.RuleFingerprint && a.OriginalAdapter == b.OriginalAdapter &&
		a.BindingOrdinal == b.BindingOrdinal && a.OriginalCandidateIdentity == b.OriginalCandidateIdentity &&
		(a.Candidates == nil) == (b.Candidates == nil) && slices.Equal(a.Candidates, b.Candidates)
}

func sameScopedSelectionChainMetadata(a, b RuntimeEnhancementTargetNativeChainMetadata) bool {
	return (a.AdapterChain == nil) == (b.AdapterChain == nil) && slices.Equal(a.AdapterChain, b.AdapterChain) &&
		(a.Generations == nil) == (b.Generations == nil) && slices.Equal(a.Generations, b.Generations)
}

func sameSelectionFacts(a, b *RuntimeEnhancementTargetSelectionFacts) bool {
	return a == b || a != nil && b != nil && *a == *b
}
