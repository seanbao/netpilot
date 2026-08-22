package appservice

import "testing"

func TestScopedSelectionTicketReadDiagnosticCopiesOriginalReadWithoutRefresh(t *testing.T) {
	f := newSelectionFixture(t)
	_, cold := f.prepare(t)
	if cold.HealthReadStage() != "view_missing" || cold.private.healthReadStage != "view_missing" {
		t.Fatal("original cold Read rejection did not reach the opaque ticket", cold.HealthReadStage())
	}
	f.sample(t, 0, "original-available", "transport_closed", 40)
	f.sample(t, 1, "alternate-available", "transport_closed", 42)
	_, hot := f.prepare(t)
	if hot.HealthReadStage() != "accepted" || cold.HealthReadStage() != "view_missing" {
		t.Fatal("detached read stage refreshed an earlier cold decision", hot.HealthReadStage(), cold.HealthReadStage())
	}
	var absent *RuntimeEnhancementTargetSelectionTicket
	if absent.HealthReadStage() != "" || (&RuntimeEnhancementTargetSelectionTicket{}).HealthReadStage() != "" {
		t.Fatal("diagnostic getter fabricated a decision without its original ticket")
	}
}
