package catalog

func init() {
	// --shape picks the notice; see spec.AppNoticesScenario.
	Scenarios["app-notices"] = scenario{AppNoticesShaped: true}
	Scenarios["judge"] = scenario{JudgeShaped: true}
}
