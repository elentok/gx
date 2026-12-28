package stages

func init() {
	// pr-flow-opening: a finished PR text and no PR; the push waits for PushHoldFile.
	Scenarios["pr-flow-opening"] = withPostStart(opening(), finishPRText)
}
