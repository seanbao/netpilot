package appservice

import (
	"testing"
	"time"
)

func TestQUICChallengerWaitOnlyForCurrentIncumbent(t *testing.T) {
	w := quicResponseWindow{paths: map[string]quicPath{}}
	order := []string{"challenger", "incumbent"}
	wait := func() time.Duration { return w.challengerWait("incumbent", order, 5000, 5200) }
	if wait() != 0 {
		t.Fatal("cold contact shortened")
	}
	var p quicPath
	for i := range p.last {
		p.last[i] = quicRound{reply: 185, at: 4000 - int64(i)*700, until: 6000, progress: quicProgressForTest}
	}
	w.paths["incumbent"] = p
	if wait() != 470*time.Millisecond || w.challengerWait("other", order, 5000, 5200) != 0 {
		t.Fatal("incorrect scoped deadline", wait())
	}
	for _, mutate := range []func(*quicRound){
		func(r *quicRound) { r.at = 5001 }, func(r *quicRound) { r.until = 5200 },
		func(r *quicRound) { r.reply = 490 }, func(r *quicRound) { r.progress = nil },
		func(r *quicRound) { r.progress = func() (uint32, int64, bool) { return 140, 0, false } },
		func(r *quicRound) { r.progress = func() (uint32, int64, bool) { return 140, 4300, true } },
	} {
		test := p
		mutate(&test.last[2])
		w.paths["incumbent"] = test
		if wait() != 0 {
			t.Fatal("borrowed a stale or incomplete reply")
		}
	}
	w.paths["incumbent"] = p
	p.last[0].reply = 300
	w.paths["challenger"] = p
	if wait() != 0 {
		t.Fatal("ignored previously slow challenger")
	}
	tk := &RuntimeEnhancementTargetSelectionTicket{private: &runtimeScopedSelectionTicket{quicWait: 470 * time.Millisecond, quicTurn: &quicComparisonTurn{}}}
	tk.private.ranked.OrderedCandidateIdentities = order
	if tk.QUICChallengerWait(order[0], order[1]) != 470*time.Millisecond || tk.QUICChallengerWait(order[1], order[0]) != 0 || tk.QUICChallengerWait(order[0], "different") != 0 {
		t.Fatal("wrong ordered pair consumed wait")
	}
}
