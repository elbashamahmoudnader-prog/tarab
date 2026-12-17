package main

func sndStep(d int) {
	locked(func() { eng.LevelStep("snd", d) })
	ui(func() { refreshAll() })
}

func rhyStep(d int) {
	locked(func() { eng.LevelStep("rhy", d) })
	ui(func() { refreshAll() })
}

func balReset() {
	locked(func() { eng.BalanceReset() })
	ui(func() { refreshAll() })
}
